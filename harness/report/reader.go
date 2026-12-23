/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Entry is one zip entry.
type Entry struct {
	Name string
	Data []byte
}

// The header values zip.Writer emits for an entry the harness writes: deflate
// or store without zip64, a data descriptor, and a modified time of
// 1980-01-01T00:00:00Z.
const (
	versionNeeded  = 20
	flagDescriptor = 0x8
	dosTime        = 0
	dosDate        = 1<<5 | 1
)

// stamp is the extended-timestamp extra field zip.Writer adds for that
// modified time: tag 0x5455, size 5, mtime flag, Unix time 315532800.
var stamp = []byte{0x55, 0x54, 5, 0, 1, 0x00, 0xa6, 0xce, 0x12}

// Archive is a report that passed every check.
type Archive struct {
	Record *Record
	// Entries is every entry in zip order, report.yaml included.
	Entries []Entry
}

// Entry returns the named entry's bytes.
func (a *Archive) Entry(name string) ([]byte, bool) {
	for _, e := range a.Entries {
		if e.Name == name {
			return e.Data, true
		}
	}
	return nil, false
}

// Read reads the report zip in r, size bytes long, under [DefaultLimits]. It
// returns an [*Error] for any report the format refuses, and inflates nothing
// the record does not name.
func Read(r io.ReaderAt, size int64) (*Archive, error) {
	return read(r, size, DefaultLimits())
}

// read is [Read] under lim. Only tests pass other limits, to drive a guard at
// a small size; the list caps are part of the format, so no caller may.
func read(r io.ReaderAt, size int64, lim Limits) (*Archive, error) {
	zr, byName, err := openZip(r, size, lim)
	if err != nil {
		return nil, err
	}

	var inflated int64
	read := func(name string, limit int64) ([]byte, error) {
		f, ok := byName[name]
		if !ok {
			return nil, rejectf(ReasonMissingEntry, name, "the report has no such entry")
		}
		data, err := inflate(f, min(limit, lim.MaxEntryBytes), lim.MaxInflatedBytes-inflated)
		inflated += int64(len(data))
		return data, err
	}

	raw, err := read(RecordPath, lim.MaxRecordBytes)
	if err != nil {
		return nil, err
	}
	rec, err := decodeRecord(raw, lim)
	if err != nil {
		return nil, err
	}

	// Every entry is named before any but the record inflates.
	digests := map[string]string{RecordPath: "", MarkdownPath: ""}
	for _, f := range rec.Found.Findings {
		for _, s := range f.scripts() {
			digests[s.Entry] = s.SHA256
		}
	}
	for name := range digests {
		if _, ok := byName[name]; !ok {
			return nil, rejectf(ReasonMissingEntry, name, "the record names an entry the zip lacks")
		}
	}
	_, register := byName[RegisterPath]
	for _, f := range zr.File {
		_, named := digests[f.Name]
		switch {
		case named, f.Name == RegisterPath:
		case f.Name == RegisterDataPath && register:
		default:
			return nil, rejectf(ReasonUnexpectedEntry, f.Name, "the record does not name this entry")
		}
	}

	a := &Archive{Record: rec, Entries: make([]Entry, 0, len(zr.File))}
	for _, f := range zr.File {
		data := raw
		if f.Name != RecordPath {
			limit := lim.MaxEntryBytes
			want := digests[f.Name]
			if want != "" {
				limit = lim.MaxScriptBytes
			}
			if data, err = read(f.Name, limit); err != nil {
				return nil, err
			}
			if want != "" {
				if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
					return nil, rejectf(ReasonDigestMismatch, f.Name, "entry's SHA-256 is not the one the record names")
				}
			}
		}
		a.Entries = append(a.Entries, Entry{Name: f.Name, Data: data})
	}
	return a, nil
}

// openZip parses the zip in r and checks everything but its entries'
// contents: the size, each entry's header, duplicate names, and the byte
// layout the package doc's "The zip" section pins. It inflates nothing.
func openZip(r io.ReaderAt, size int64, lim Limits) (*zip.Reader, map[string]*zip.File, error) {
	if size < 0 {
		return nil, nil, rejectf(ReasonMalformed, "", "negative size")
	}
	if size > lim.MaxZipBytes {
		return nil, nil, rejectf(ReasonZipTooLarge, "", "zip is %d bytes, limit is %d", size, lim.MaxZipBytes)
	}
	zr, err := zip.NewReader(r, size)
	// Names are checked below whatever GODEBUG says, so ErrInsecurePath adds nothing.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, nil, &Error{Reason: ReasonMalformed, err: err}
	}
	if zr.Comment != "" {
		return nil, nil, rejectf(ReasonMalformed, "", "zip has a comment")
	}
	if len(zr.File) > lim.MaxEntries {
		return nil, nil, rejectf(ReasonTooManyEntries, "", "%d entries, limit is %d", len(zr.File), lim.MaxEntries)
	}

	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if err := checkEntry(f); err != nil {
			return nil, nil, err
		}
		if _, dup := byName[f.Name]; dup {
			return nil, nil, rejectf(ReasonDuplicateEntry, f.Name, "entry appears twice")
		}
		byName[f.Name] = f
	}

	// Every byte is entry data, a field archive/zip reads, or the value
	// zip.Writer writes, so nothing hides from a reader of the entries.
	// ReadAt may return io.EOF with a full read, so only the count matters.
	readAt := func(p []byte, off int64) bool {
		n, _ := r.ReadAt(p, off)
		return n == len(p)
	}
	le16, le32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	offsets := make([]int64, len(zr.File))
	var off int64
	for i, f := range zr.File {
		offsets[i] = off
		if f.CompressedSize64 >= math.MaxUint32 || f.UncompressedSize64 >= math.MaxUint32 {
			return nil, nil, rejectf(ReasonMalformed, f.Name, "zip64 sizes")
		}
		h := make([]byte, 30+len(f.Name)+len(stamp))
		if !readAt(h, off) || le32(h) != 0x04034b50 {
			return nil, nil, rejectf(ReasonMalformed, f.Name, "entry does not start where the previous one ended")
		}
		// CRC and sizes are zero here: the descriptor after the data has them.
		if le16(h[4:]) != versionNeeded || le16(h[6:]) != flagDescriptor || le16(h[8:]) != f.Method ||
			le16(h[10:]) != dosTime || le16(h[12:]) != dosDate || !allZero(h[14:26]) ||
			int(le16(h[26:])) != len(f.Name) || int(le16(h[28:])) != len(stamp) ||
			string(h[30:30+len(f.Name)]) != f.Name || !bytes.Equal(h[30+len(f.Name):], stamp) {
			return nil, nil, rejectf(ReasonMalformed, f.Name, "local header is not the one the writer emits")
		}
		var d [16]byte
		off += int64(len(h)) + int64(f.CompressedSize64)
		if !readAt(d[:], off) || le32(d[:]) != 0x08074b50 || le32(d[4:]) != f.CRC32 ||
			uint64(le32(d[8:])) != f.CompressedSize64 || uint64(le32(d[12:])) != f.UncompressedSize64 {
			return nil, nil, rejectf(ReasonMalformed, f.Name, "data descriptor does not match the central directory")
		}
		off += int64(len(d))
	}
	var end [22]byte
	if size < int64(len(end)) || !readAt(end[:], size-int64(len(end))) {
		return nil, nil, rejectf(ReasonMalformed, "", "no end of central directory")
	}
	dirSize, dirOff := int64(le32(end[12:])), int64(le32(end[16:]))
	if le32(end[:]) != 0x06054b50 || le32(end[4:]) != 0 || int(le16(end[8:])) != len(zr.File) ||
		int(le16(end[10:])) != len(zr.File) || le16(end[20:]) != 0 {
		return nil, nil, rejectf(ReasonMalformed, "", "end record is not the one the writer emits")
	}
	if dirOff != off || dirOff+dirSize != size-int64(len(end)) {
		return nil, nil, rejectf(ReasonMalformed, "", "bytes outside the entries and the central directory")
	}
	// The records, walked from the directory's start, fill exactly its span.
	// Each record's local header offset is the one the walk above found.
	for i, f := range zr.File {
		c := make([]byte, 46+len(f.Name)+len(stamp))
		// Version made by, c[4:6], is the writer's own and left unchecked.
		if !readAt(c, off) || le32(c) != 0x02014b50 || le16(c[6:]) != versionNeeded ||
			le16(c[8:]) != flagDescriptor || le16(c[12:]) != dosTime || le16(c[14:]) != dosDate ||
			int(le16(c[28:])) != len(f.Name) || int(le16(c[30:])) != len(stamp) || le16(c[32:]) != 0 ||
			!allZero(c[34:42]) || int64(le32(c[42:])) != offsets[i] ||
			string(c[46:46+len(f.Name)]) != f.Name || !bytes.Equal(c[46+len(f.Name):], stamp) {
			return nil, nil, rejectf(ReasonMalformed, f.Name, "central record is not the one the writer emits")
		}
		off += int64(len(c))
	}
	if off != size-int64(len(end)) {
		return nil, nil, rejectf(ReasonMalformed, "", "bytes outside the entries and the central directory")
	}
	return zr, byName, nil
}

// checkEntry enforces the rules on one entry's header.
func checkEntry(f *zip.File) error {
	if err := checkName(f.Name); err != nil {
		return err
	}
	switch {
	case f.Method != zip.Store && f.Method != zip.Deflate:
		return rejectf(ReasonCompression, f.Name, "compression method %d", f.Method)
	case f.Flags&0x1 != 0:
		return rejectf(ReasonEncrypted, f.Name, "entry is encrypted")
	case !f.Mode().IsRegular():
		return rejectf(ReasonUnexpectedEntry, f.Name, "entry is not a regular file")
	case f.Comment != "":
		return rejectf(ReasonMalformed, f.Name, "entry has a comment")
	}
	return nil
}

// checkName refuses an entry name that is not relative, slash-separated and
// clean. Only fixed names are accepted later; this keeps the reason accurate.
func checkName(name string) error {
	if why := unsafePath(name, strictBytes); why != "" {
		return rejectf(ReasonUnsafeName, name, "%s", why)
	}
	return nil
}

// strictBytes are the bytes refused in entry names, which a reader may
// unpack, and in location paths, which the bundle already keeps free of them.
const strictBytes = "\\:"

// unsafePath says why p is not a relative, slash-separated, clean path free
// of control and bidi characters and the bytes in banned, or returns "" when
// it is one.
func unsafePath(p, banned string) string {
	switch {
	case p == "":
		return "empty path"
	case !utf8.ValidString(p), strings.ContainsAny(p, banned):
		return "path holds a byte paths may not"
	case strings.ContainsFunc(p, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }):
		// A path is printed whole; a control character could rewrite the
		// line, and a bidi one reorder how it reads.
		return "path holds a control or bidi character"
	case strings.HasPrefix(p, "/"):
		return "path is absolute"
	}
	for s := range strings.SplitSeq(p, "/") {
		if s == "" || s == "." || s == ".." {
			return `path has an empty, "." or ".." segment`
		}
	}
	return ""
}

// inflate reads f's compressed bytes and inflates them, counting the bytes
// rather than trusting the header. The compressed bytes must end with the
// stream, and the inflated bytes must match the directory's CRC and size.
func inflate(f *zip.File, limit, budget int64) ([]byte, error) {
	raw, err := f.OpenRaw()
	if err != nil {
		return nil, &Error{Reason: ReasonMalformed, Entry: f.Name, err: err}
	}
	// flate reads a ByteReader a byte at a time, so it stops at the final
	// block and leaves any bytes after it in br.
	br := bufio.NewReader(raw)
	var rc io.Reader = br
	if f.Method == zip.Deflate {
		fr := flate.NewReader(br)
		defer fr.Close()
		rc = fr
	}
	data, err := io.ReadAll(io.LimitReader(rc, min(limit, budget)+1))
	if err != nil {
		return nil, &Error{Reason: ReasonMalformed, Entry: f.Name, err: err}
	}
	switch n := int64(len(data)); {
	case n > limit:
		return nil, rejectf(ReasonEntryTooLarge, f.Name, "entry inflates past %d bytes", limit)
	case n > budget:
		return nil, rejectf(ReasonInflateTooLarge, f.Name, "the entries inflate past the total limit")
	}
	if _, err := br.ReadByte(); !errors.Is(err, io.EOF) {
		return nil, rejectf(ReasonMalformed, f.Name, "bytes after the entry's compressed stream")
	}
	if uint64(len(data)) != f.UncompressedSize64 || crc32.ChecksumIEEE(data) != f.CRC32 {
		return nil, rejectf(ReasonMalformed, f.Name, "entry's size or CRC does not match the central directory")
	}
	return data, nil
}

// allZero reports whether every byte of b is zero.
func allZero(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c != 0 })
}

// decodeRecord decodes report.yaml strictly: the format first, so a later
// version is refused for its version rather than its fields.
func decodeRecord(data []byte, lim Limits) (*Record, error) {
	// yaml.v3 builds the whole node tree before any check runs, at a few
	// hundred times the bytes for a record dense with nodes.
	if n := indicators(data); n > lim.MaxRecordIndicators {
		return nil, rejectf(ReasonEntryTooLarge, RecordPath, "%d bytes that can open a YAML node, limit is %d", n, lim.MaxRecordIndicators)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, &Error{Reason: ReasonInvalidRecord, Entry: RecordPath, err: err}
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, rejectf(ReasonDisallowedYAML, RecordPath, "more than one document")
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, rejectf(ReasonInvalidRecord, RecordPath, "the document is not a mapping")
	}
	if format := topLevel(doc.Content[0], "format"); format != Format {
		return nil, rejectf(ReasonUnknownFormat, RecordPath, "format %q, want %q", format, Format)
	}
	if err := plainYAML(&doc); err != nil {
		return nil, err
	}
	if err := typedYAML(doc.Content[0], reflect.TypeFor[Record](), ""); err != nil {
		return nil, err
	}

	rec := new(Record)
	if err := doc.Decode(rec); err != nil {
		return nil, &Error{Reason: ReasonInvalidRecord, Entry: RecordPath, err: err}
	}
	if err := rec.validate(lim); err != nil {
		return nil, err
	}
	return rec, nil
}

// indicators counts the bytes that can open a YAML node: ':', ',', '?', '[',
// '{', and '-' before a non-word byte. Each opens at most three, so n bounds a parse.
func indicators(data []byte) int {
	n := 0
	for i, c := range data {
		switch c {
		case ':', ',', '?', '[', '{':
			n++
		case '-':
			if i+1 == len(data) || !strings.ContainsRune(wordBytes, rune(data[i+1])) {
				n++
			}
		}
	}
	return n
}

// wordBytes are the bytes after a '-' that make it part of a scalar.
const wordBytes = "-0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// topLevel returns a plain scalar key's scalar value in m, or "".
func topLevel(m *yaml.Node, key string) string {
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Value == key && v.Kind == yaml.ScalarNode {
			return v.Value
		}
	}
	return ""
}

// plainYAML refuses the YAML features the record never needs: anchors,
// aliases, merge keys and explicit tags.
func plainYAML(n *yaml.Node) error {
	switch {
	case n.Anchor != "":
		return rejectf(ReasonDisallowedYAML, RecordPath, "line %d: anchor", n.Line)
	case n.Kind == yaml.AliasNode:
		return rejectf(ReasonDisallowedYAML, RecordPath, "line %d: alias", n.Line)
	case n.Style&yaml.TaggedStyle != 0:
		return rejectf(ReasonDisallowedYAML, RecordPath, "line %d: explicit tag", n.Line)
	case n.Tag == "!!merge":
		return rejectf(ReasonDisallowedYAML, RecordPath, "line %d: merge key", n.Line)
	}
	for _, c := range n.Content {
		if err := plainYAML(c); err != nil {
			return err
		}
	}
	return nil
}

// typedYAML checks n against the Go type t that it decodes into: every key is
// a distinct field of t, every key without omitempty is present, and every scalar is
// plain decimal, true or false, a string or a timestamp as t requires. The
// decoder alone would turn 1.75 into 1 and a missing or null bool into false.
func typedYAML(n *yaml.Node, t reflect.Type, field string) error {
	bad := func(want string) error {
		return rejectf(ReasonInvalidRecord, RecordPath, "line %d: %s: %s %q is not %s", n.Line, field, n.ShortTag(), n.Value, want)
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t == reflect.TypeFor[time.Time]():
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!timestamp" {
			return bad("a timestamp")
		}
	case t.Kind() == reflect.String:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
			return bad("a string")
		}
	case t.Kind() == reflect.Bool:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" || (n.Value != "true" && n.Value != "false") {
			return bad("true or false")
		}
	case t.Kind() == reflect.Int, t.Kind() == reflect.Int64:
		v := strings.TrimPrefix(n.Value, "-")
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" || v == "" || strings.Trim(v, "0123456789") != "" || (len(v) > 1 && v[0] == '0') {
			return bad("a decimal integer")
		}
	case t.Kind() == reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			return bad("a list")
		}
		for i, c := range n.Content {
			if err := typedYAML(c, t.Elem(), fmt.Sprintf("%s[%d]", field, i)); err != nil {
				return err
			}
		}
	case t.Kind() == reflect.Struct:
		if n.Kind != yaml.MappingNode {
			return bad("a mapping")
		}
		known := make(map[string]struct{}, t.NumField())
		for sf := range t.Fields() {
			name, _, _ := strings.Cut(sf.Tag.Get("yaml"), ",")
			known[name] = struct{}{}
		}
		values := make(map[string]*yaml.Node, t.NumField())
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			// Node.Decode has no KnownFields, so unknown keys are refused here.
			if _, ok := known[k.Value]; !ok || k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" {
				return rejectf(ReasonInvalidRecord, RecordPath, "line %d: %s: unknown field %q", k.Line, cmp.Or(field, "record"), k.Value)
			}
			// yaml.v3 compares every pair of keys in a mapping it decodes, so
			// only mappings of distinct fields may reach it.
			if _, dup := values[k.Value]; dup {
				return rejectf(ReasonInvalidRecord, RecordPath, "line %d: %s: duplicate field %q", k.Line, cmp.Or(field, "record"), k.Value)
			}
			values[k.Value] = n.Content[i+1]
		}
		for sf := range t.Fields() {
			name, opts, _ := strings.Cut(sf.Tag.Get("yaml"), ",")
			key := strings.TrimPrefix(field+"."+name, ".")
			v, ok := values[name]
			switch {
			case !ok && opts != "omitempty":
				return rejectf(ReasonInvalidRecord, RecordPath, "line %d: %s is required", n.Line, key)
			case ok:
				if err := typedYAML(v, sf.Type, key); err != nil {
					return err
				}
			}
		}
	default:
		return bad("a value this format carries")
	}
	return nil
}
