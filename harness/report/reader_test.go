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
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/google/go-cmp/cmp"
)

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

// TestReadPackageZip holds the package's files to the layout and header
// values the package doc's "The zip" section pins.
func TestReadPackageZip(t *testing.T) {
	good := goldenPackage.Files()
	replace := func(name string, data []byte) []Entry {
		out := slices.Clone(good)
		for i := range out {
			if out[i].Name == name {
				out[i].Data = data
			}
		}
		return out
	}
	drop := func(name string) []Entry {
		return slices.DeleteFunc(slices.Clone(good), func(e Entry) bool { return e.Name == name })
	}
	plus := func(es ...Entry) []Entry { return append(slices.Clone(good), es...) }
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
			return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "customer/../report.md"}))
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
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: `customer\x`})) },
		want: ReasonUnsafeName,
	}, {
		name: "colon name",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "customer/c:x"})) },
		want: ReasonUnsafeName,
	}, {
		name: "duplicate entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: MarkdownPath})) },
		want: ReasonDuplicateEntry,
	}, {
		name: "a fifth entry",
		zip:  func(t *testing.T) []byte { return zipped(t, plus(Entry{Name: "notes.txt"})) },
		want: ReasonUnexpectedEntry,
	}, {
		name: "directory entry",
		zip:  func(t *testing.T) []byte { return rawZip(t, zip.Deflate, 0, plus(Entry{Name: "customer/"})) },
		want: ReasonUnsafeName,
	}, {
		name: "missing report.md",
		zip:  func(t *testing.T) []byte { return zipped(t, drop(MarkdownPath)) },
		want: ReasonMissingEntry,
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
			i := bytes.Index(z, []byte("# Security"))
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
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			z := tc.zip(t)
			p, err := readPackage(bytes.NewReader(z), int64(len(z)), tc.limits.withDefaults())
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ReadPackage: %v", err)
				}
				return
			}
			if p != nil {
				t.Errorf("ReadPackage: got a package alongside the error, want nil")
			}
			re, ok := errors.AsType[*Error](err)
			if !ok {
				t.Fatalf("ReadPackage: got = %v, want an *Error with reason %s", err, tc.want)
			}
			if re.Reason != tc.want {
				t.Errorf("reason: got = %s (%v), want = %s", re.Reason, err, tc.want)
			}
		})
	}
}

func FuzzReadPackage(f *testing.F) {
	f.Add(zipped(f, goldenPackage.Files()))
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ReadPackage(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Fatalf("ReadPackage: %v is not an *Error", err)
			}
			return
		}
		// What ReadPackage accepts, rezipped, it accepts again.
		out := zipped(t, p.Files())
		again, err := ReadPackage(bytes.NewReader(out), int64(len(out)))
		if err != nil {
			t.Fatalf("ReadPackage of the rewrite: %v", err)
		}
		if diff := cmp.Diff(p, again); diff != "" {
			t.Errorf("package (-first, +rewrite):\n%s", diff)
		}
	})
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
	}
}

// TestErrorEscapes checks that a refusal's message holds no control bytes,
// though the zip it refuses chose the entry's name, and that Error never panics.
func TestErrorEscapes(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{{
		name: "entry name",
		err: func() error {
			z := rawZip(t, zip.Deflate, 0, append(goldenPackage.Files(), Entry{Name: "\x1b]8;;http://x\a\x1b[2J"}))
			_, err := ReadPackage(bytes.NewReader(z), int64(len(z)))
			return err
		}(),
	}, {
		name: "wrapped error",
		err:  &Error{Reason: ReasonMalformed, Entry: "a\x1bb", err: errors.New("x\x1b[31m\u009b\r")},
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
