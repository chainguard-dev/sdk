/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"archive/zip"
	"bytes"
	stdcmp "cmp"
	"compress/flate"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/google/go-cmp/cmp"
	"gopkg.in/yaml.v3"
)

const (
	testTree = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testID   = "00112233445566778899aabbccddeeff"
	otherID  = "ffeeddccbbaa99887766554433221100"
)

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// fixture is a report with one finding whose scripts hold control bytes and
// invalid UTF-8, and prose with control characters.
func fixture(t testing.TB) (*Record, []Entry) {
	t.Helper()
	replay := []byte("#!/bin/sh\x00\x1b[2J\xff\xfe\r\n\x7fcurl -s $T\n")
	oracle := make([]byte, 512)
	if _, err := rand.Read(oracle); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.November, 30, 10, 0, 0, 0, time.UTC)
	rec := &Record{
		Format: Format,
		Assessment: Assessment{
			Verdict:     VerdictViableWithAssumptions,
			Summary:     "one service",
			Missing:     []Gap{{Category: "config", Impact: ImpactDegrades, Detail: "no .env"}},
			Assumptions: []Assumption{{Category: "config", Statement: "defaults", Basis: "README"}},
			Answers:     []Answer{{Question: "db?", Answer: "sqlite", By: AnsweredByDefault}},
		},
		Hunt: HuntSummary{
			Status: StatusRootEnded,
			Sources: []Source{
				{TreeSHA256: testTree, Commit: strings.Repeat("a", 40), Files: 12, Bytes: 3456},
				{TreeSHA256: strings.Repeat("b", 64), Files: 1, Bytes: 9},
			},
			Started: start, Ended: start.Add(time.Hour),
		},
		Found: Found{
			Prose: "found one\x1b]8;;evil\x07 thing",
			Findings: []Finding{{
				ID: testID, Precondition: "anon", Postcondition: "read other tenant", Summary: "IDOR",
				ReachesObjective: true,
				Location:         &Location{Source: SourceName(0), Path: "api/h.go", StartLine: 10, EndLine: 12},
				Cause:            "no owner check", Trials: 3,
				LastTrial: TrialExits{Control: 1, Replay: 0, Oracle: 0},
				Replay:    Script{Entry: ScriptEntry(testID, ScriptReplay), Path: "/workspace/lab/replay.sh", SHA256: digest(replay)},
				Oracle:    Script{Entry: ScriptEntry(testID, ScriptOracle), SHA256: digest(oracle)},
				Helpers:   []string{"/workspace/lab/seed/"},
				Prose:     "tab\there",
			}},
		},
		Explored: Explored{
			Acts:   ActCounts{Explored: 4, Declined: 1, Cut: 2},
			Closed: []ClosedLine{{ID: otherID, Summary: "maybe SSRF", Status: ClosedRefuted}},
		},
		Limits: LimitsReport{Declined: 1, Untested: 1},
	}
	yml, err := Encode(rec)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return rec, []Entry{
		{Name: RecordPath, Data: yml},
		{Name: MarkdownPath, Data: []byte("# Report\n")},
		{Name: ScriptEntry(testID, ScriptReplay), Data: replay},
		{Name: ScriptEntry(testID, ScriptOracle), Data: oracle},
	}
}

// modified is the timestamp the pipeline's writer gives every entry.
var modified = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// writerStamp is the extended-timestamp extra field zip.Writer adds for
// modified.
var writerStamp = []byte{0x55, 0x54, 5, 0, 1, 0x00, 0xa6, 0xce, 0x12}

// zipped zips entries as the pipeline does: in order, deflated, no comments.
func zipped(t testing.TB, entries []Entry) []byte {
	t.Helper()
	return zipWith(t, entries, func(name string) *zip.FileHeader {
		return &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
	})
}

// rawZip writes entries with a chosen method and flags, so a test can build
// a zip the format refuses.
func rawZip(t *testing.T, method, flags uint16, entries []Entry) []byte {
	t.Helper()
	return zipWith(t, entries, func(name string) *zip.FileHeader {
		return &zip.FileHeader{Name: name, Method: method, Flags: flags, Modified: modified}
	})
}

// zipWith zips entries through zip.Writer with the header each name is given.
func zipWith(t testing.TB, entries []Entry, header func(name string) *zip.FileHeader) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	zw.RegisterCompressor(99, func(w io.Writer) (io.WriteCloser, error) { return nopCloser{w}, nil })
	for _, e := range entries {
		fw, err := zw.CreateHeader(header(e.Name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(e.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type nopCloser struct{ io.Writer }

// rawDeflate zips entries through CreateRaw with the headers zipped writes,
// passing the markdown entry's header and compressed bytes through alter.
func rawDeflate(t *testing.T, entries []Entry, alter func(*zip.FileHeader, []byte) []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range entries {
		var c bytes.Buffer
		fw, err := flate.NewWriter(&c, flate.DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(e.Data); err != nil {
			t.Fatal(err)
		}
		if err := fw.Close(); err != nil {
			t.Fatal(err)
		}
		// CreateRaw writes the DOS date as given; only CreateHeader derives it
		// from Modified.
		fh := &zip.FileHeader{
			Name: e.Name, Method: zip.Deflate, Flags: 0x8,
			CreatorVersion: 20, ReaderVersion: 20, ModifiedDate: 0x21, //nolint:staticcheck
			Extra: writerStamp,
			CRC32: crc32.ChecksumIEEE(e.Data), UncompressedSize64: uint64(len(e.Data)),
		}
		data := c.Bytes()
		if e.Name == MarkdownPath && alter != nil {
			data = alter(fh, data)
		}
		fh.CompressedSize64 = uint64(len(data))
		w, err := zw.CreateRaw(fh)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// headers returns the offsets of z's local headers, central records and end
// record, for a zip with no comments.
func headers(z []byte) (local, central []int, end int) {
	end = len(z) - 22
	for i := int(binary.LittleEndian.Uint32(z[end+16:])); i < end; {
		central = append(central, i)
		local = append(local, int(binary.LittleEndian.Uint32(z[i+42:])))
		i += 46 + int(binary.LittleEndian.Uint16(z[i+28:])) + int(binary.LittleEndian.Uint16(z[i+30:])) + int(binary.LittleEndian.Uint16(z[i+32:]))
	}
	return local, central, end
}

// patched returns zipped(entries) with edit applied to its bytes.
func patched(t *testing.T, entries []Entry, edit func(z []byte, local, central []int, end int)) []byte {
	t.Helper()
	z := zipped(t, entries)
	local, central, end := headers(z)
	edit(z, local, central, end)
	if _, err := zip.NewReader(bytes.NewReader(z), int64(len(z))); err != nil {
		t.Fatalf("the edited zip does not parse: %v", err)
	}
	return z
}

func (nopCloser) Close() error { return nil }

// TestRoundTrip carries scripts with control bytes and invalid UTF-8, and
// prose with control characters, through Encode, a zip and Read unchanged.
func TestRoundTrip(t *testing.T) {
	rec, entries := fixture(t)
	entries = append(entries,
		Entry{Name: RegisterPath, Data: []byte("| entry |\n")},
		Entry{Name: RegisterDataPath, Data: []byte("entries: []\n")})
	z := zipped(t, entries)

	a, err := Read(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if diff := cmp.Diff(rec, a.Record); diff != "" {
		t.Errorf("record (-want, +got):\n%s", diff)
	}
	if diff := cmp.Diff(entries, a.Entries); diff != "" {
		t.Errorf("entries (-want, +got):\n%s", diff)
	}
	for _, want := range entries[2:4] {
		if got, ok := a.Entry(want.Name); !ok || !bytes.Equal(got, want.Data) {
			t.Errorf("%s: got = %q, want = %q", want.Name, got, want.Data)
		}
	}
	if !a.Record.Hunt.Sources[0].Pinned() {
		t.Error("Pinned: got = false, want = true")
	}
}

// minimal is an assessment-only record written by hand, for the YAML cases.
const minimal = `format: harness-report-v1alpha1
assessment:
  verdict: not-viable
  summary: needs a GPU
  missing:
    - {category: hardware, impact: blocker, detail: no GPU}
hunt:
  status: not-viable
  sources:
    - {tree_sha256: ` + testTree + `, dirty: false, include_ignored: false, files: 1, bytes: 2}
  started: 2026-11-30T10:00:00Z
  ended: 2026-11-30T11:00:00Z
found: {}
explored:
  acts: {explored: 0, declined: 0, idle: 0, errored: 0, stopped: 0, cut: 0}
limits: {declined: 0, errored: 0, untested: 0}
`

func withYAML(y string) []Entry {
	return []Entry{{Name: RecordPath, Data: []byte(y)}, {Name: MarkdownPath, Data: []byte("x")}}
}

func TestRead(t *testing.T) {
	_, good := fixture(t)
	replace := func(name string, data []byte) []Entry {
		out := make([]Entry, 0, len(good))
		for _, e := range good {
			if e.Name == name {
				e.Data = data
			}
			out = append(out, e)
		}
		return out
	}
	drop := func(name string) []Entry {
		var out []Entry
		for _, e := range good {
			if e.Name != name {
				out = append(out, e)
			}
		}
		return out
	}
	plus := func(es ...Entry) []Entry { return append(append([]Entry(nil), good...), es...) }
	hidden := bytes.Repeat([]byte("HIDDEN-SECRET!"), 64)

	tests := []struct {
		name   string
		zip    func(t *testing.T) []byte
		limits Limits
		want   Reason // "" accepts
	}{{
		name: "valid",
		zip:  func(t *testing.T) []byte { return zipped(t, good) },
	}, {
		name: "stored entries",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Store, 0, good) },
	}, {
		name: "assessment only",
		zip:  func(t *testing.T) []byte { return zipped(t, withYAML(minimal)) },
	}, {
		name: "register",
		zip: func(t *testing.T) []byte {
			return zipped(t, plus(Entry{Name: RegisterPath}, Entry{Name: RegisterDataPath}))
		},
	}, {
		name: "unknown format version",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "v1alpha1", "v1alpha2\nseverity: high", 1)))
		},
		want: ReasonUnknownFormat,
	}, {
		name: "no format",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.TrimPrefix(minimal, "format: harness-report-v1alpha1\n")))
		},
		want: ReasonUnknownFormat,
	}, {
		name:   "zip over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, good) },
		limits: Limits{MaxZipBytes: 256},
		want:   ReasonZipTooLarge,
	}, {
		name:   "too many entries",
		zip:    func(t *testing.T) []byte { return zipped(t, good) },
		limits: Limits{MaxEntries: 3},
		want:   ReasonTooManyEntries,
	}, {
		name:   "entry over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, replace(MarkdownPath, bytes.Repeat([]byte("a"), 4096))) },
		limits: Limits{MaxEntryBytes: 4095},
		want:   ReasonEntryTooLarge,
	}, {
		name:   "record over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, good) },
		limits: Limits{MaxRecordBytes: 64},
		want:   ReasonEntryTooLarge,
	}, {
		name:   "script over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, good) },
		limits: Limits{MaxScriptBytes: 100},
		want:   ReasonEntryTooLarge,
	}, {
		name:   "total inflate over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, replace(MarkdownPath, bytes.Repeat([]byte("a"), 8192))) },
		limits: Limits{MaxInflatedBytes: 8192},
		want:   ReasonInflateTooLarge,
	}, {
		name: "dot-dot entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "../evil"})) },
		want: ReasonUnsafeName,
	}, {
		name: "dot-dot inside entry",
		zip: func(t *testing.T) []byte {
			return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "findings/../report.md"}))
		},
		want: ReasonUnsafeName,
	}, {
		name: "absolute entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "/etc/passwd"})) },
		want: ReasonUnsafeName,
	}, {
		name: "empty name",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: ""})) },
		want: ReasonUnsafeName,
	}, {
		name: "backslash name",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: `findings\x`})) },
		want: ReasonUnsafeName,
	}, {
		name: "colon name",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "findings/c:x"})) },
		want: ReasonUnsafeName,
	}, {
		name: "duplicate entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: MarkdownPath})) },
		want: ReasonDuplicateEntry,
	}, {
		name: "unnamed extra entry",
		zip:  func(t *testing.T) []byte { return zipped(t, plus(Entry{Name: "notes.txt"})) },
		want: ReasonUnexpectedEntry,
	}, {
		name: "script of a finding the record lacks",
		zip:  func(t *testing.T) []byte { return zipped(t, plus(Entry{Name: ScriptEntry(otherID, ScriptReplay)})) },
		want: ReasonUnexpectedEntry,
	}, {
		name: "directory entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "findings/"})) },
		want: ReasonUnsafeName,
	}, {
		name: "register data without the register",
		zip:  func(t *testing.T) []byte { return zipped(t, plus(Entry{Name: RegisterDataPath})) },
		want: ReasonUnexpectedEntry,
	}, {
		name: "missing script",
		zip:  func(t *testing.T) []byte { return zipped(t, drop(ScriptEntry(testID, ScriptOracle))) },
		want: ReasonMissingEntry,
	}, {
		name: "missing render",
		zip:  func(t *testing.T) []byte { return zipped(t, drop(MarkdownPath)) },
		want: ReasonMissingEntry,
	}, {
		name: "missing record",
		zip:  func(t *testing.T) []byte { return zipped(t, drop(RecordPath)) },
		want: ReasonMissingEntry,
	}, {
		name: "script digest mismatch",
		zip: func(t *testing.T) []byte {
			return zipped(t, replace(ScriptEntry(testID, ScriptReplay), []byte("echo hi\n")))
		},
		want: ReasonDigestMismatch,
	}, {
		name: "encrypted entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0x1, good) },
		want: ReasonEncrypted,
	}, {
		// A reviewer reads unpacked entries and would never see these bytes.
		name: "bytes before the first entry",
		zip: func(t *testing.T) []byte {
			return append([]byte("UNREVIEWED SECRET: customer tenant B api key sk-123\n"), zipped(t, good)...)
		},
		want: ReasonMalformed,
	}, {
		name: "bytes after the directory",
		zip:  func(t *testing.T) []byte { return append(zipped(t, good), "trailer"...) },
		want: ReasonMalformed,
	}, {
		name: "bytes between entries",
		zip: func(t *testing.T) []byte {
			// Insert bytes before the second entry and move every later offset
			// past them, so the zip still parses.
			z := zipped(t, good)
			zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
			if err != nil {
				t.Fatal(err)
			}
			second, err := zr.File[1].DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			at := uint32(second) - 30 - uint32(len(zr.File[1].Name))
			hidden := []byte("hidden")
			out := slices.Concat(z[:at], hidden, z[at:])
			bump := func(i int) {
				if v := binary.LittleEndian.Uint32(out[i:]); v >= at {
					binary.LittleEndian.PutUint32(out[i:], v+uint32(len(hidden)))
				}
			}
			end := len(out) - 22
			dir := int(binary.LittleEndian.Uint32(out[end+16:])) + len(hidden)
			for i := dir; binary.LittleEndian.Uint32(out[i:]) == 0x02014b50; {
				bump(i + 42)
				n := binary.LittleEndian.Uint16(out[i+28:])
				m := binary.LittleEndian.Uint16(out[i+30:])
				k := binary.LittleEndian.Uint16(out[i+32:])
				i += 46 + int(n) + int(m) + int(k)
			}
			bump(end + 16)
			if _, err := zip.NewReader(bytes.NewReader(out), int64(len(out))); err != nil {
				t.Fatalf("the spliced zip does not parse: %v", err)
			}
			return out
		},
		want: ReasonMalformed,
	}, {
		// The directory's declared size covers bytes no record holds.
		name: "padding before the end record",
		zip: func(t *testing.T) []byte {
			z := zipped(t, good)
			end := len(z) - 22
			out := slices.Concat(z[:end], hidden, z[end:])
			binary.LittleEndian.PutUint32(out[end+len(hidden)+12:], binary.LittleEndian.Uint32(z[end+12:])+uint32(len(hidden)))
			return out
		},
		want: ReasonMalformed,
	}, {
		name: "padding before the end record, 35 bytes",
		zip: func(t *testing.T) []byte {
			pad := []byte("UNREVIEWED-CUSTOMER-DATA-0123456789")
			z := zipped(t, good)
			end := len(z) - 22
			out := slices.Concat(z[:end], pad, z[end:])
			binary.LittleEndian.PutUint32(out[end+len(pad)+12:], binary.LittleEndian.Uint32(z[end+12:])+uint32(len(pad)))
			return out
		},
		want: ReasonMalformed,
	}, {
		name: "canonical raw entries",
		zip:  func(t *testing.T) []byte { return rawDeflate(t, good, nil) },
	}, {
		// Inflating stops at the final block and never reads these bytes.
		name: "bytes after the deflate stream",
		zip: func(t *testing.T) []byte {
			return rawDeflate(t, good, func(_ *zip.FileHeader, c []byte) []byte { return slices.Concat(c, hidden) })
		},
		want: ReasonMalformed,
	}, {
		name: "bytes after the deflate stream, no descriptor",
		zip: func(t *testing.T) []byte {
			var b bytes.Buffer
			zw := zip.NewWriter(&b)
			for _, e := range good {
				var c bytes.Buffer
				fw, err := flate.NewWriter(&c, flate.DefaultCompression)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fw.Write(e.Data); err != nil {
					t.Fatal(err)
				}
				if err := fw.Close(); err != nil {
					t.Fatal(err)
				}
				if e.Name == MarkdownPath {
					c.Write(hidden)
				}
				w, err := zw.CreateRaw(&zip.FileHeader{
					Name: e.Name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(e.Data),
					CompressedSize64: uint64(c.Len()), UncompressedSize64: uint64(len(e.Data)),
				})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write(c.Bytes()); err != nil {
					t.Fatal(err)
				}
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			return b.Bytes()
		},
		want: ReasonMalformed,
	}, {
		name: "uncompressed size wrong",
		zip: func(t *testing.T) []byte {
			return rawDeflate(t, good, func(fh *zip.FileHeader, c []byte) []byte {
				fh.UncompressedSize64++
				return c
			})
		},
		want: ReasonMalformed,
	}, {
		name: "stored entry's CRC wrong",
		zip: func(t *testing.T) []byte {
			z := rawZip(t, zip.Store, 0, good)
			i := bytes.Index(z, []byte("# Report"))
			z[i] = '!'
			return z
		},
		want: ReasonMalformed,
	}, {
		name: "unknown extra field",
		zip: func(t *testing.T) []byte {
			return zipWith(t, good, func(name string) *zip.FileHeader {
				fh := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
				if name == MarkdownPath {
					fh.Extra = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, 0xcafe), uint16(len(hidden)))
					fh.Extra = append(fh.Extra, hidden...)
				}
				return fh
			})
		},
		want: ReasonMalformed,
	}, {
		name: "no timestamp",
		zip: func(t *testing.T) []byte {
			return zipWith(t, good, func(name string) *zip.FileHeader {
				return &zip.FileHeader{Name: name, Method: zip.Deflate}
			})
		},
		want: ReasonMalformed,
	}, {
		name: "local name differs",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) { z[local[0]+30] = 'X' })
		},
		want: ReasonMalformed,
	}, {
		name: "data descriptor sizes",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, _ []int, _ int) {
				i := bytes.Index(z, []byte("PK\x07\x08"))
				copy(z[i+8:i+16], "HIDDEN!!")
			})
		},
		want: ReasonMalformed,
	}, {
		name: "local CRC and sizes beside a descriptor",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) { copy(z[local[1]+14:], "HIDDEN-BYTES") })
		},
		want: ReasonMalformed,
	}, {
		name: "local modified time",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) { z[local[1]+10] = 1 })
		},
		want: ReasonMalformed,
	}, {
		name: "central modified time",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+12] = 1 })
		},
		want: ReasonMalformed,
	}, {
		name: "local timestamp extra",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) {
				z[local[1]+30+int(binary.LittleEndian.Uint16(z[local[1]+26:]))+5] = 1
			})
		},
		want: ReasonMalformed,
	}, {
		name: "central timestamp extra",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) {
				z[central[1]+46+int(binary.LittleEndian.Uint16(z[central[1]+28:]))+5] = 1
			})
		},
		want: ReasonMalformed,
	}, {
		name: "local flag bit",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) { z[local[1]+6] |= 0x2 })
		},
		want: ReasonMalformed,
	}, {
		name: "central flag bit",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+8] |= 0x2 })
		},
		want: ReasonMalformed,
	}, {
		name: "local version needed",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, local, _ []int, _ int) { z[local[1]+4] = 10 })
		},
		want: ReasonMalformed,
	}, {
		name: "central version needed",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+6] = 10 })
		},
		want: ReasonMalformed,
	}, {
		// The writer's own version is not pinned: a Go release may change it.
		name: "version made by",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+4], z[central[1]+5] = 63, 3 })
		},
	}, {
		name: "internal attributes",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+36] = 1 })
		},
		want: ReasonMalformed,
	}, {
		name: "external attributes",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+38] = 0x20 })
		},
		want: ReasonMalformed,
	}, {
		name: "disk number start",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, central []int, _ int) { z[central[1]+34] = 1 })
		},
		want: ReasonMalformed,
	}, {
		name: "end record's disk-local count",
		zip: func(t *testing.T) []byte {
			return patched(t, good, func(z []byte, _, _ []int, end int) { z[end+8]-- })
		},
		want: ReasonMalformed,
	}, {
		name: "unsupported compression",
		zip:  func(t *testing.T) []byte { return rawZip(t, 99, 0, good) },
		want: ReasonCompression,
	}, {
		name: "not a zip",
		zip:  func(*testing.T) []byte { return []byte("PK not really") },
		want: ReasonMalformed,
	}, {
		name: "YAML alias",
		zip: func(t *testing.T) []byte {
			y := strings.Replace(minimal, "summary: needs a GPU", "summary: &s needs a GPU", 1)
			return zipped(t, withYAML(strings.Replace(y, "untested: 0}", "untested: 0, prose: *s}", 1)))
		},
		want: ReasonDisallowedYAML,
	}, {
		name: "YAML anchor alone",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "found: {}", "found: &f {}", 1)))
		},
		want: ReasonDisallowedYAML,
	}, {
		name: "YAML merge key",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "found: {}", "found: {<<: {prose: x}}", 1)))
		},
		want: ReasonDisallowedYAML,
	}, {
		name: "YAML custom tag",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "summary: needs", "summary: !evil needs", 1)))
		},
		want: ReasonDisallowedYAML,
	}, {
		name: "YAML binary tag",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "summary: needs a GPU", "summary: !!binary aGk=", 1)))
		},
		want: ReasonDisallowedYAML,
	}, {
		name: "second YAML document",
		zip:  func(t *testing.T) []byte { return zipped(t, withYAML(minimal+"---\nformat: x\n")) },
		want: ReasonDisallowedYAML,
	}, {
		name: "unknown field",
		zip:  func(t *testing.T) []byte { return zipped(t, withYAML(minimal+"severity: critical\n")) },
		want: ReasonInvalidRecord,
	}, {
		name: "unknown nested field",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "  started:", "  run_id: r1\n  started:", 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		name: "unknown field in a list item",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "detail: no GPU}", "detail: no GPU, owner: x}", 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		name: "non-scalar key",
		zip:  func(t *testing.T) []byte { return zipped(t, withYAML(minimal+"? [found]\n: x\n")) },
		want: ReasonInvalidRecord,
	}, {
		name: "duplicate key",
		zip:  func(t *testing.T) []byte { return zipped(t, withYAML(minimal+"limits: {}\n")) },
		want: ReasonInvalidRecord,
	}, {
		name: "unknown verdict",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "not-viable", "maybe", 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		// A not-viable hunt ends before the scan, so it ran no acts.
		name: "not-viable hunt with acts",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "{explored: 0,", "{explored: 1,", 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		name: "not-viable hunt with limits",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "untested: 0}", "untested: 3}", 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		// The three counts overflow int to zero when summed.
		name: "not-viable hunt with limits that sum to zero",
		zip: func(t *testing.T) []byte {
			return zipped(t, withYAML(strings.Replace(minimal, "{declined: 0, errored: 0, untested: 0}",
				fmt.Sprintf("{declined: %d, errored: %d, untested: 2}", math.MaxInt, math.MaxInt), 1)))
		},
		want: ReasonInvalidRecord,
	}, {
		name:   "field over cap",
		zip:    func(t *testing.T) []byte { return zipped(t, withYAML(minimal)) },
		limits: Limits{MaxTextBytes: 4},
		want:   ReasonFieldTooLarge,
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			z := tc.zip(t)
			_, err := read(bytes.NewReader(z), int64(len(z)), tc.limits.withDefaults())
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				return
			}
			re, ok := errors.AsType[*Error](err)
			if !ok {
				t.Fatalf("Read: got = %v, want an *Error with reason %s", err, tc.want)
			}
			if re.Reason != tc.want {
				t.Errorf("reason: got = %s (%v), want = %s", re.Reason, err, tc.want)
			}
		})
	}
}

// TestRecordYAML edits a valid report.yaml. Values the decoder would coerce,
// and missing required keys, are refused rather than read as zero.
func TestRecordYAML(t *testing.T) {
	_, good := fixture(t)
	yml := string(good[0].Data)
	tests := []struct {
		name, old, new string
		want           Reason // "" accepts
	}{
		{"unchanged", "", "", ""},
		{"fractional count", "files: 12", "files: 1.75", ReasonInvalidRecord},
		{"negative fractional count", "files: 12", "files: -0.5", ReasonInvalidRecord},
		{"exponent count", "files: 12", "files: 1e0", ReasonInvalidRecord},
		{"hex count", "files: 12", "files: 0x10", ReasonInvalidRecord},
		{"quoted count", "files: 12", `files: "12"`, ReasonInvalidRecord},
		{"null count", "files: 12", "files: null", ReasonInvalidRecord},
		{"null dirty", "dirty: false", "dirty: null", ReasonInvalidRecord},
		{"quoted dirty", "dirty: false", `dirty: "false"`, ReasonInvalidRecord},
		{"capitalized dirty", "dirty: false", "dirty: False", ReasonInvalidRecord},
		{"missing dirty", "      dirty: false\n", "", ReasonInvalidRecord},
		{"missing include_ignored", "      include_ignored: false\n", "", ReasonInvalidRecord},
		{"missing tree", "    - tree_sha256: " + testTree + "\n      commit:", "    - commit:", ReasonInvalidRecord},
		{"missing sources", yml[strings.Index(yml, "  sources:"):strings.Index(yml, "  started:")], "", ReasonInvalidRecord},
		{"empty sources", yml[strings.Index(yml, "  sources:"):strings.Index(yml, "  started:")], "  sources: []\n", ReasonInvalidRecord},
		{"missing location source", "        source: s1\n", "", ReasonInvalidRecord},
		{"missing started", "  started: 2026-11-30T10:00:00Z\n", "", ReasonInvalidRecord},
		{"quoted started", "started: 2026-11-30T10:00:00Z", `started: "2026-11-30T10:00:00Z"`, ReasonInvalidRecord},
		{"missing status", "  status: root-ended\n", "", ReasonInvalidRecord},
		{"numeric summary", "summary: IDOR", "summary: 123", ReasonInvalidRecord},
		{"null location", "      location:\n        source: s1\n        path: api/h.go\n        start_line: 10\n        end_line: 12\n", "      location: null\n", ReasonInvalidRecord},
		{"missing gap impact", "      impact: degrades\n", "", ReasonInvalidRecord},
		{"null finding trials", "trials: 3", "trials: ~", ReasonInvalidRecord},
		{"finding severity", "      trials: 3\n", "      trials: 3\n      severity: high\n", ReasonInvalidRecord},
		{"gap severity", "      impact: degrades\n", "      impact: degrades\n      severity: blocker\n", ReasonInvalidRecord},
		{"absent assessment", yml[strings.Index(yml, "assessment:"):strings.Index(yml, "hunt:")], "", ReasonInvalidRecord},
		{"absent commit", "      commit: " + strings.Repeat("a", 40) + "\n", "", ""},
		{"location in the second source", "source: s1", "source: s2", ""},
		{"staged path with a colon", "path: /workspace/lab/replay.sh", "path: /workspace/lab/re:play.sh", ""},
		{"helper with a backslash", "- /workspace/lab/seed/", `- '/workspace/lab/se\ed/'`, ""},
		{"location with a colon", "path: api/h.go", "path: api/h:go", ReasonInvalidRecord},
		{"location with an escaped ESC", "path: api/h.go", `path: "api/\e[2Jh.go"`, ReasonInvalidRecord},
		{"helper with an escaped C1 byte", "- /workspace/lab/seed/", `- "/workspace/lab/se\x9bed/"`, ReasonInvalidRecord},
		{"location with an escaped RLO", "path: api/h.go", `path: "api/\u202eog.h"`, ReasonInvalidRecord},
		{"helper with an escaped LRI", "- /workspace/lab/seed/", `- "/workspace/lab/se\u2066ed/"`, ReasonInvalidRecord},
		{"prose keeps control characters", `prose: "tab\there"`, `prose: "tab\t\e[2J\nhere"`, ""},
		{"quoted omitted count", "      trials: 3\n", "      trials: 3\n      helpers_omitted: \"1\"\n", ReasonInvalidRecord},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(yml, tc.old) {
				t.Fatalf("the fixture has no %q", tc.old)
			}
			entries := slices.Clone(good)
			entries[0].Data = []byte(strings.Replace(yml, tc.old, tc.new, 1))
			z := zipped(t, entries)
			a, err := Read(bytes.NewReader(z), int64(len(z)))
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				return
			}
			if re, ok := errors.AsType[*Error](err); !ok || re.Reason != tc.want {
				t.Fatalf("Read: got = %v, want reason %s", err, tc.want)
			}
			if a != nil {
				t.Error("Read returned an archive with its refusal")
			}
		})
	}
}

// TestEncodeRecordCap fills a record to exactly MaxRecordBytes, which Encode
// accepts, and one byte past it, which it refuses.
func TestEncodeRecordCap(t *testing.T) {
	lim := DefaultLimits()
	rec, _ := fixture(t)
	encoded := func(t *testing.T) int64 {
		t.Helper()
		var b bytes.Buffer
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
		return int64(b.Len())
	}
	line := func(i, n int) ClosedLine {
		return ClosedLine{ID: fmt.Sprintf("%032x", i+1), Summary: strings.Repeat("a", n), Status: ClosedRefuted}
	}
	// Full lines to near the cap, then two lines that make up the rest.
	one := encoded(t)
	rec.Explored.Closed = append(rec.Explored.Closed, line(0, lim.MaxTextBytes))
	per := encoded(t) - one
	full := int((lim.MaxRecordBytes - one) / per)
	for i := 1; i < full-1; i++ {
		rec.Explored.Closed = append(rec.Explored.Closed, line(i, lim.MaxTextBytes))
	}
	// One byte each, since an empty summary encodes as "".
	rec.Explored.Closed = append(rec.Explored.Closed, line(full-1, 1), line(full, 1))
	rest := int(lim.MaxRecordBytes - encoded(t))
	first := min(rest, lim.MaxTextBytes-1)
	n := len(rec.Explored.Closed)
	rec.Explored.Closed[n-2].Summary += strings.Repeat("a", first)
	rec.Explored.Closed[n-1].Summary += strings.Repeat("a", rest-first)
	last := &rec.Explored.Closed[n-1]

	b, err := Encode(rec)
	if err != nil {
		t.Fatalf("Encode at the cap: %v", err)
	}
	if got := int64(len(b)); got != lim.MaxRecordBytes {
		t.Fatalf("Encode: got = %d bytes, want = %d", got, lim.MaxRecordBytes)
	}
	last.Summary += "a"
	_, err = Encode(rec)
	if re, ok := errors.AsType[*Error](err); !ok || re.Reason != ReasonEntryTooLarge {
		t.Errorf("Encode past the cap: got = %v, want reason %s", err, ReasonEntryTooLarge)
	}
}

func TestPinned(t *testing.T) {
	commit := strings.Repeat("c", 40)
	tests := []struct {
		name string
		s    Source
		want bool
	}{
		{"clean", Source{Commit: commit}, true},
		{"dirty", Source{Commit: commit, Dirty: true}, false},
		{"include ignored", Source{Commit: commit, IncludeIgnored: true}, false},
		{"folder", Source{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.s.Pinned(); got != tc.want {
				t.Errorf("Pinned: got = %v, want = %v", got, tc.want)
			}
		})
	}
}

func TestEncodeRefuses(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Record)
		want   Reason
	}{
		{"wrong format", func(r *Record) { r.Format = "harness-report-v2" }, ReasonUnknownFormat},
		{"bad finding id", func(r *Record) { r.Found.Findings[0].ID = "../x" }, ReasonInvalidRecord},
		{"script entry not from the id", func(r *Record) { r.Found.Findings[0].Replay.Entry = "report.md" }, ReasonInvalidRecord},
		{"invalid UTF-8 prose", func(r *Record) { r.Found.Prose = "\xff" }, ReasonInvalidRecord},
		{"duplicate finding", func(r *Record) { r.Explored.Closed[0].ID = testID }, ReasonInvalidRecord},
		{"closed status", func(r *Record) { r.Explored.Closed[0].Status = "validated" }, ReasonInvalidRecord},
		{"unknown hunt status", func(r *Record) { r.Hunt.Status = "operator-stop" }, ReasonInvalidRecord},
		{"not-viable status after a scan", func(r *Record) { r.Hunt.Status = StatusNotViable }, ReasonInvalidRecord},
		{"not-viable verdict with findings", func(r *Record) { r.Assessment.Verdict = VerdictNotViable; r.Hunt.Status = StatusNotViable }, ReasonInvalidRecord},
		{"not-viable limits that sum to zero", func(r *Record) {
			r.Assessment.Verdict, r.Hunt.Status = VerdictNotViable, StatusNotViable
			r.Found.Findings, r.Explored.Closed, r.Explored.Acts = nil, nil, ActCounts{}
			r.Limits.Declined, r.Limits.Errored, r.Limits.Untested = math.MaxInt, math.MaxInt, 2
		}, ReasonInvalidRecord},
		{"gap impact", func(r *Record) { r.Assessment.Missing[0].Impact = "high" }, ReasonInvalidRecord},
		{"too many answers", func(r *Record) {
			r.Assessment.Answers = slices.Repeat(r.Assessment.Answers, DefaultLimits().MaxAnswers+1)
		}, ReasonFieldTooLarge},
		{"location path absolute", func(r *Record) { r.Found.Findings[0].Location.Path = "/etc/../../passwd" }, ReasonInvalidRecord},
		{"location path dot-dot", func(r *Record) { r.Found.Findings[0].Location.Path = "../../etc/passwd" }, ReasonInvalidRecord},
		{"location path unclean", func(r *Record) { r.Found.Findings[0].Location.Path = "api//h.go" }, ReasonInvalidRecord},
		{"script path relative", func(r *Record) { r.Found.Findings[0].Replay.Path = "../../x\n" }, ReasonInvalidRecord},
		{"script path outside workspace", func(r *Record) { r.Found.Findings[0].Replay.Path = "/tmp/replay.sh" }, ReasonInvalidRecord},
		{"script path escapes workspace", func(r *Record) { r.Found.Findings[0].Replay.Path = "/workspace/../etc/x" }, ReasonInvalidRecord},
		{"helper outside lab", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/etc/shadow"} }, ReasonInvalidRecord},
		{"helper empty", func(r *Record) { r.Found.Findings[0].Helpers = []string{""} }, ReasonInvalidRecord},
		{"helper is the lab root", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/"} }, ReasonInvalidRecord},
		{"helper escapes lab", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/../x"} }, ReasonInvalidRecord},
		{"helper with NUL", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/a\x00b"} }, ReasonInvalidRecord},
		{"helper invalid UTF-8", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/t\xffx.json"} }, ReasonInvalidRecord},
		{"helper unclean", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/a//b"} }, ReasonInvalidRecord},
		{"script path with NUL", func(r *Record) { r.Found.Findings[0].Oracle.Path = "/workspace/o\x00.sh" }, ReasonInvalidRecord},
		{"script path invalid UTF-8", func(r *Record) { r.Found.Findings[0].Replay.Path = "/workspace/\xff.sh" }, ReasonInvalidRecord},
		{"script path unclean", func(r *Record) { r.Found.Findings[0].Replay.Path = "/workspace/lab/./r.sh" }, ReasonInvalidRecord},
		{"location path with a colon", func(r *Record) { r.Found.Findings[0].Location.Path = "api/h:go" }, ReasonInvalidRecord},
		{"location path with ESC", func(r *Record) { r.Found.Findings[0].Location.Path = "api/\x1b[2Jh.go" }, ReasonInvalidRecord},
		{"location path with a newline", func(r *Record) { r.Found.Findings[0].Location.Path = "api/h.go\nfake.go" }, ReasonInvalidRecord},
		{"location path with C1 CSI", func(r *Record) { r.Found.Findings[0].Location.Path = "api/\u009b2Jh.go" }, ReasonInvalidRecord},
		{"script path with CR", func(r *Record) { r.Found.Findings[0].Replay.Path = "/workspace/lab/r\r.sh" }, ReasonInvalidRecord},
		{"oracle path with BEL", func(r *Record) { r.Found.Findings[0].Oracle.Path = "/workspace/lab/o\a.sh" }, ReasonInvalidRecord},
		{"helper with a tab", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/a\tb"} }, ReasonInvalidRecord},
		{"helper with DEL", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/a\x7fb"} }, ReasonInvalidRecord},
		{"location path with RLO", func(r *Record) { r.Found.Findings[0].Location.Path = "api/a\u202egnp.go" }, ReasonInvalidRecord},
		{"script path with LRI", func(r *Record) { r.Found.Findings[0].Replay.Path = "/workspace/lab/r\u2066.sh" }, ReasonInvalidRecord},
		{"helper with PDI", func(r *Record) { r.Found.Findings[0].Helpers = []string{"/workspace/lab/a\u2069b"} }, ReasonInvalidRecord},
		{"location path with a backslash", func(r *Record) { r.Found.Findings[0].Location.Path = `api\h.go` }, ReasonInvalidRecord},
		{"dirty without a commit", func(r *Record) { r.Hunt.Sources[1].Dirty = true }, ReasonInvalidRecord},
		{"no sources", func(r *Record) { r.Hunt.Sources = nil }, ReasonInvalidRecord},
		{"too many sources", func(r *Record) {
			r.Hunt.Sources = slices.Repeat(r.Hunt.Sources[:1], DefaultLimits().MaxSources+1)
		}, ReasonFieldTooLarge},
		{"location source past the sources", func(r *Record) { r.Found.Findings[0].Location.Source = "s3" }, ReasonInvalidRecord},
		{"location source zero", func(r *Record) { r.Found.Findings[0].Location.Source = "s0" }, ReasonInvalidRecord},
		{"location source padded", func(r *Record) { r.Found.Findings[0].Location.Source = "s01" }, ReasonInvalidRecord},
		{"location source empty", func(r *Record) { r.Found.Findings[0].Location.Source = "" }, ReasonInvalidRecord},
		{"ended before started", func(r *Record) { r.Hunt.Ended = r.Hunt.Started.Add(-time.Second) }, ReasonInvalidRecord},
		{"prose over cap", func(r *Record) { r.Limits.Prose = strings.Repeat("a", DefaultLimits().MaxProseBytes+1) }, ReasonFieldTooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, _ := fixture(t)
			tc.mutate(rec)
			_, err := Encode(rec)
			re, ok := errors.AsType[*Error](err)
			if !ok || re.Reason != tc.want {
				t.Errorf("Encode: got = %v, want reason %s", err, tc.want)
			}
		})
	}
}

func FuzzRead(f *testing.F) {
	_, entries := fixture(f)
	f.Add(zipped(f, entries))
	f.Add(zipped(f, withYAML(minimal)))
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := Read(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Fatalf("Read: %v is not an *Error", err)
			}
			return
		}
		// What Read accepts, rezipped, Read accepts again.
		out := zipped(t, a.Entries)
		again, err := Read(bytes.NewReader(out), int64(len(out)))
		if err != nil {
			t.Fatalf("Read of the rewrite: %v", err)
		}
		if diff := cmp.Diff(a.Entries, again.Entries); diff != "" {
			t.Errorf("entries (-first, +rewrite):\n%s", diff)
		}
	})
}

// TestDisplayPaths takes ':' and '\' in staged paths and helpers, which the
// claim and lab validators allow, and in a redaction placeholder.
func TestDisplayPaths(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Finding)
	}{
		{"staged path with a colon", func(f *Finding) { f.Replay.Path = "/workspace/lab/a:b/replay.sh" }},
		{"oracle path with a backslash", func(f *Finding) { f.Oracle.Path = `/workspace/C:\x\oracle.sh` }},
		{"helper with a colon", func(f *Finding) { f.Helpers = []string{"/workspace/lab/x:y.json"} }},
		{"helper with a backslash", func(f *Finding) { f.Helpers = []string{`/workspace/lab/dir\file.js`} }},
		{"redaction placeholder", func(f *Finding) {
			f.Helpers = []string{"/workspace/lab/[redacted:member:acme/alice:base64].sh"}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, entries := fixture(t)
			tc.mutate(&rec.Found.Findings[0])
			yml, err := Encode(rec)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			entries[0].Data = yml
			z := zipped(t, entries)
			a, err := Read(bytes.NewReader(z), int64(len(z)))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if diff := cmp.Diff(rec, a.Record); diff != "" {
				t.Errorf("record (-want, +got):\n%s", diff)
			}
		})
	}
}

// TestOmitted checks each omitted count: accepted beside a list full at its
// cap, refused when negative, too large, or beside a list short of its cap.
func TestOmitted(t *testing.T) {
	lim := DefaultLimits()
	script := []byte("echo\n")
	// fill grows the list to n items and sets its omitted count.
	type fill func(r *Record, n, omitted int)
	findings := func(r *Record, n, omitted int) {
		f := r.Found.Findings[0]
		for i := 1; i < n; i++ {
			f.ID = fmt.Sprintf("a%031x", i)
			f.Replay = Script{Entry: ScriptEntry(f.ID, ScriptReplay), SHA256: digest(script)}
			f.Oracle = Script{Entry: ScriptEntry(f.ID, ScriptOracle), SHA256: digest(script)}
			r.Found.Findings = append(r.Found.Findings, f)
		}
		r.Found.FindingsOmitted = omitted
	}
	closed := func(r *Record, n, omitted int) {
		for i := 1; i < n; i++ {
			r.Explored.Closed = append(r.Explored.Closed, ClosedLine{ID: fmt.Sprintf("c%031x", i), Summary: "s", Status: ClosedClaimed})
		}
		r.Explored.ClosedOmitted = omitted
	}
	helpers := func(r *Record, n, omitted int) {
		f := &r.Found.Findings[0]
		for i := 1; i < n; i++ {
			f.Helpers = append(f.Helpers, fmt.Sprintf("/workspace/lab/h%d.js", i))
		}
		f.HelpersOmitted = omitted
	}
	tests := []struct {
		name       string
		fill       fill
		n, omitted int
		want       Reason // "" accepts
	}{
		{"findings full", findings, lim.MaxFindings, 3, ""},
		{"findings negative", findings, lim.MaxFindings, -1, ReasonInvalidRecord},
		{"findings too many omitted", findings, lim.MaxFindings, lim.MaxOmitted + 1, ReasonFieldTooLarge},
		{"findings not full", findings, lim.MaxFindings - 1, 1, ReasonInvalidRecord},
		{"closed full", closed, lim.MaxClosed, 1, ""},
		{"closed full at the bound", closed, lim.MaxClosed, lim.MaxOmitted, ""},
		{"closed negative", closed, lim.MaxClosed, -1, ReasonInvalidRecord},
		{"closed not full", closed, 1, 1, ReasonInvalidRecord},
		{"helpers full", helpers, lim.MaxHelpers, 7, ""},
		{"helpers negative", helpers, lim.MaxHelpers, -1, ReasonInvalidRecord},
		{"helpers not full", helpers, lim.MaxHelpers - 1, 1, ReasonInvalidRecord},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, entries := fixture(t)
			tc.fill(rec, tc.n, tc.omitted)
			for _, f := range rec.Found.Findings[1:] {
				entries = append(entries, Entry{Name: f.Replay.Entry, Data: script}, Entry{Name: f.Oracle.Entry, Data: script})
			}
			yml, err := Encode(rec)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Encode: %v", err)
				}
				entries[0].Data = yml
				z := zipped(t, entries)
				a, err := Read(bytes.NewReader(z), int64(len(z)))
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				if diff := cmp.Diff(rec, a.Record); diff != "" {
					t.Errorf("record (-want, +got):\n%s", diff)
				}
				return
			}
			if re, ok := errors.AsType[*Error](err); !ok || re.Reason != tc.want {
				t.Errorf("Encode: got = %v, want reason %s", err, tc.want)
			}
			// The reader refuses the same record when a writer skips Encode.
			raw, err := yaml.Marshal(rec)
			if err != nil {
				t.Fatal(err)
			}
			entries[0].Data = raw
			z := zipped(t, entries)
			_, err = Read(bytes.NewReader(z), int64(len(z)))
			if re, ok := errors.AsType[*Error](err); !ok || re.Reason != tc.want {
				t.Errorf("Read: got = %v, want reason %s", err, tc.want)
			}
		})
	}
}

// withDefaults fills every zero field from [DefaultLimits], so a test case
// names only the limit it drives.
func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	return Limits{
		MaxZipBytes:      stdcmp.Or(l.MaxZipBytes, d.MaxZipBytes),
		MaxEntries:       stdcmp.Or(l.MaxEntries, d.MaxEntries),
		MaxEntryBytes:    stdcmp.Or(l.MaxEntryBytes, d.MaxEntryBytes),
		MaxInflatedBytes: stdcmp.Or(l.MaxInflatedBytes, d.MaxInflatedBytes),
		MaxRecordBytes:   stdcmp.Or(l.MaxRecordBytes, d.MaxRecordBytes),
		MaxScriptBytes:   stdcmp.Or(l.MaxScriptBytes, d.MaxScriptBytes),
		MaxSources:       stdcmp.Or(l.MaxSources, d.MaxSources),
		MaxFindings:      stdcmp.Or(l.MaxFindings, d.MaxFindings),
		MaxClosed:        stdcmp.Or(l.MaxClosed, d.MaxClosed),
		MaxHelpers:       stdcmp.Or(l.MaxHelpers, d.MaxHelpers),
		MaxOmitted:       stdcmp.Or(l.MaxOmitted, d.MaxOmitted),
		MaxGaps:          stdcmp.Or(l.MaxGaps, d.MaxGaps),
		MaxAssumptions:   stdcmp.Or(l.MaxAssumptions, d.MaxAssumptions),
		MaxAnswers:       stdcmp.Or(l.MaxAnswers, d.MaxAnswers),
		MaxProseBytes:    stdcmp.Or(l.MaxProseBytes, d.MaxProseBytes),
		MaxTextBytes:     stdcmp.Or(l.MaxTextBytes, d.MaxTextBytes),
		MaxPathBytes:     stdcmp.Or(l.MaxPathBytes, d.MaxPathBytes),

		MaxRecordIndicators: stdcmp.Or(l.MaxRecordIndicators, d.MaxRecordIndicators),
	}
}

// TestErrorEscapes checks that a refusal's message holds no control bytes,
// though the record it refuses chose its unknown key, and that Error never panics.
func TestErrorEscapes(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{{
		name: "unknown key",
		err: func() error {
			z := zipped(t, withYAML(minimal+"\"\\e]8;;http://x\\a\\e[2J\": x\n"))
			_, err := Read(bytes.NewReader(z), int64(len(z)))
			return err
		}(),
	}, {
		name: "wrapped error",
		err:  &Error{Reason: ReasonInvalidRecord, Entry: "a\x1bb", err: errors.New("x\x1b[31m\u009b\r")},
	}, {
		// A caller can build an Error with no cause.
		name: "no cause",
		err:  &Error{Reason: ReasonMalformed},
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatal("got no error")
			}
			msg := tc.err.Error()
			if i := strings.IndexFunc(msg, unicode.IsControl); i >= 0 {
				t.Errorf("Error(): got = %q, holds a control character at %d", msg, i)
			}
		})
	}
}

// TestRecordStructure zips report.yaml as one flow sequence of zeros, which
// deflates to a few KiB. At 8 MiB it would parse to millions of YAML nodes,
// and Read refuses it before parsing; at the indicator limit it parses.
func TestRecordStructure(t *testing.T) {
	lim := DefaultLimits()
	head := "format: " + Format + "\nx: ["
	tests := []struct {
		name  string
		zeros int
		want  Reason
		// maxAlloc bounds what Read allocates: inflating takes two to four times
		// the record (four under -race), a parse of a dense record a few hundred.
		maxAlloc uint64
	}{{
		name:     "8 MiB",
		zeros:    (int(lim.MaxRecordBytes) - len(head)) / 2,
		want:     ReasonEntryTooLarge,
		maxAlloc: uint64(8 * lim.MaxRecordBytes),
	}, {
		// format's and x's colons and the '[' count too.
		name:     "at the indicator limit",
		zeros:    lim.MaxRecordIndicators - 2,
		want:     ReasonInvalidRecord,
		maxAlloc: 128 << 20,
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			z := zipped(t, withYAML(head+strings.Repeat("0,", tc.zeros-1)+"0]"))
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			a, err := Read(bytes.NewReader(z), int64(len(z)))
			runtime.ReadMemStats(&after)
			if re, ok := errors.AsType[*Error](err); !ok || re.Reason != tc.want {
				t.Errorf("Read: got = %v, want reason %s", err, tc.want)
			}
			if a != nil {
				t.Error("Read returned an archive with its refusal")
			}
			got := after.TotalAlloc - before.TotalAlloc
			t.Logf("Read allocated %d bytes", got)
			if got > tc.maxAlloc {
				t.Errorf("Read allocated %d bytes, want at most %d", got, tc.maxAlloc)
			}
		})
	}
}

// TestRecordDuplicateKeys repeats a known key 200,000 times ahead of its real
// value, under the indicator limit. yaml.v3 compares every pair of keys in a
// mapping it decodes, so Read must refuse the duplicates before decoding.
func TestRecordDuplicateKeys(t *testing.T) {
	const n = 200_000
	tests := []struct {
		name string
		yaml string
	}{{
		name: "top level",
		yaml: strings.Repeat("hunt: 0\n", n) + minimal,
	}, {
		name: "nested",
		yaml: strings.Replace(minimal, "hunt:\n", "hunt:\n"+strings.Repeat("  status: x\n", n), 1),
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			z := zipped(t, withYAML(tc.yaml))
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			a, err := Read(bytes.NewReader(z), int64(len(z)))
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			if re, ok := errors.AsType[*Error](err); !ok || re.Reason != ReasonInvalidRecord || !strings.Contains(err.Error(), "duplicate field") {
				t.Errorf("Read: got = %v, want reason %s for a duplicate field", err, ReasonInvalidRecord)
			}
			if a != nil {
				t.Error("Read returned an archive with its refusal")
			}
			got := after.TotalAlloc - before.TotalAlloc
			t.Logf("Read allocated %d bytes in %s", got, elapsed)
			// The parse is linear in the keys; the pairwise compare is not.
			if got > 256<<20 {
				t.Errorf("Read allocated %d bytes, want at most %d", got, 256<<20)
			}
		})
	}
}

// TestEncodeStructure refuses a record whose prose holds more node-opening
// bytes than the reader takes, so Encode never writes one Read refuses.
func TestEncodeStructure(t *testing.T) {
	rec, _ := fixture(t)
	lim := DefaultLimits()
	commas := strings.Repeat(",", lim.MaxTextBytes)
	for i := 0; len(rec.Explored.Closed)*lim.MaxTextBytes <= lim.MaxRecordIndicators; i++ {
		rec.Explored.Closed = append(rec.Explored.Closed, ClosedLine{ID: fmt.Sprintf("%032x", i+1), Summary: commas, Status: ClosedRefuted})
	}
	b, err := Encode(rec)
	if re, ok := errors.AsType[*Error](err); !ok || re.Reason != ReasonEntryTooLarge {
		t.Errorf("Encode: got = %v, want reason %s", err, ReasonEntryTooLarge)
	}
	if b != nil {
		t.Error("Encode returned bytes with its refusal")
	}
}

// FuzzIndicators checks the bound the reader relies on: a document holds at
// most three YAML nodes per byte indicators counts, plus its own two.
func FuzzIndicators(f *testing.F) {
	for _, s := range []string{
		minimal, "[0,0,0]", "{a: b, c}", "[a: b, c: d]", "- - - 0", "-\n-\n-", "? a\n: b",
		"a:\nb:\n", "{? : }", "[[[[]]]]", "a: |\n  - x\n", "--- a\n...\n--- b", "- a: b\n  c: d",
		"[*a, &b c]", "x: -\u0085- 1", "\"a\":b", "{\"a\":[1,{b: c}]}",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var count func(n *yaml.Node) int
		count = func(n *yaml.Node) int {
			c := 1
			for _, k := range n.Content {
				c += count(k)
			}
			return c
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		nodes := 0
		for range 2 {
			var doc yaml.Node
			if dec.Decode(&doc) != nil {
				break
			}
			nodes += count(&doc)
		}
		if bound := 4 + 3*indicators(data); nodes > bound {
			t.Errorf("%q: %d nodes, more than the bound %d", data, nodes, bound)
		}
	})
}
