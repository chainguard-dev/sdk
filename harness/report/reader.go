/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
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
// clean, or that holds a control, bidi, backslash or colon character. Only
// the four fixed names are accepted later; this keeps the reason accurate.
func checkName(name string) error {
	why := ""
	switch {
	case name == "":
		why = "empty name"
	case !utf8.ValidString(name), strings.ContainsAny(name, "\\:"):
		why = "name holds a byte names may not"
	case strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }):
		// A name is printed whole; a control character could rewrite the
		// line, and a bidi one reorder how it reads.
		why = "name holds a control or bidi character"
	case strings.HasPrefix(name, "/"):
		why = "name is absolute"
	case slices.ContainsFunc(strings.Split(name, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }):
		why = `name has an empty, "." or ".." segment`
	default:
		return nil
	}
	return rejectf(ReasonUnsafeName, name, "%s", why)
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
