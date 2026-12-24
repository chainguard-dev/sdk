/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// The files in testdata/package.zip, a customer report package as the harness
// writes it.
var goldenPackage = Package{
	Report:        []byte("**CONFIDENTIAL**\n\n# Security assessment\n\nOne finding, F-001.\n"),
	Register:      []byte("**CONFIDENTIAL**\n\n| ID | Title | Severity |\n|---|---|---|\n| F-001 | Example finding | High |\n"),
	Findings:      []byte("findings:\n- id: F-001\n  title: Example finding\n  severity: High\n"),
	CVSSProposals: []byte("**CONFIDENTIAL**\n\n# CVSS proposals\n\n- F-001: CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:N/VA:N/SC:N/SI:N/SA:N\n"),
}

// TestReadPackageGolden reads a package zip as the harness writes it, so the
// reader accepts what the writer emits.
func TestReadPackageGolden(t *testing.T) {
	z, err := os.ReadFile("testdata/package.zip")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadPackage(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatalf("ReadPackage: %v", err)
	}
	if diff := cmp.Diff(&goldenPackage, got); diff != "" {
		t.Errorf("package (-want, +got):\n%s", diff)
	}
	// Files names the entries as the zip does, so they rezip to the same bytes.
	if again := zipped(t, got.Files()); !bytes.Equal(again, z) {
		t.Error("Files: the entries do not rezip to the golden zip")
	}
}

func TestReadPackage(t *testing.T) {
	files := goldenPackage.Files()
	with := func(edit func([]Entry) []Entry) []Entry {
		return edit(append([]Entry(nil), files...))
	}
	extra := Entry{Name: "notes.md", Data: []byte("x")}
	tests := []struct {
		name      string
		zip       []byte
		lim       Limits
		wantErr   Reason
		wantEntry string
	}{{
		name: "the four files",
		zip:  zipped(t, files),
	}, {
		name: "empty files",
		zip: zipped(t, with(func(e []Entry) []Entry {
			for i := range e {
				e[i].Data = nil
			}
			return e
		})),
	}, {
		name:      "a fifth file",
		zip:       zipped(t, append(files, extra)),
		wantErr:   ReasonUnexpectedEntry,
		wantEntry: "notes.md",
	}, {
		name:      "a missing file",
		zip:       zipped(t, files[:3]),
		wantErr:   ReasonMissingEntry,
		wantEntry: "cvss-proposals.md",
	}, {
		name: "a file swapped for another",
		zip: zipped(t, with(func(e []Entry) []Entry {
			e[1] = extra
			return e
		})),
		wantErr:   ReasonUnexpectedEntry,
		wantEntry: "notes.md",
	}, {
		name:    "no files",
		zip:     zipped(t, nil),
		wantErr: ReasonMissingEntry, wantEntry: MarkdownPath,
	}, {
		name: "a nested file",
		zip: zipped(t, with(func(e []Entry) []Entry {
			e[0].Name = "customer/report.md"
			return e
		})),
		wantErr:   ReasonUnexpectedEntry,
		wantEntry: "customer/report.md",
	}, {
		name:      "a file named twice",
		zip:       zipped(t, append(files, files[2])),
		wantErr:   ReasonDuplicateEntry,
		wantEntry: "findings.yaml",
	}, {
		name:      "a directory entry",
		zip:       zipped(t, append([]Entry{{Name: "customer/"}}, files...)),
		wantErr:   ReasonUnsafeName,
		wantEntry: "customer/",
	}, {
		name: "a directory named as a file",
		zip: zipWith(t, files, func(name string) *zip.FileHeader {
			fh := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
			if name == MarkdownPath {
				fh.SetMode(os.ModeDir | 0o755)
			}
			return fh
		}),
		wantErr:   ReasonUnexpectedEntry,
		wantEntry: MarkdownPath,
	}, {
		name: "files out of order",
		zip: zipped(t, with(func(e []Entry) []Entry {
			e[0], e[3] = e[3], e[0]
			return e
		})),
		wantErr:   ReasonMalformed,
		wantEntry: "cvss-proposals.md",
	}, {
		name:      "a v1alpha1 report",
		zip:       zipped(t, append([]Entry{{Name: "report.yaml", Data: []byte("format: harness-report-v1alpha1\n")}}, files...)),
		wantErr:   ReasonUnexpectedEntry,
		wantEntry: "report.yaml",
	}, {
		name:      "an oversized file",
		zip:       zipped(t, files),
		lim:       Limits{MaxEntryBytes: int64(len(goldenPackage.Register)) - 1},
		wantErr:   ReasonEntryTooLarge,
		wantEntry: "findings-register.md",
	}, {
		name:      "files that inflate past the total",
		zip:       zipped(t, files),
		lim:       Limits{MaxInflatedBytes: int64(len(goldenPackage.Report) + len(goldenPackage.Register))},
		wantErr:   ReasonInflateTooLarge,
		wantEntry: "findings.yaml",
	}, {
		name:    "an oversized zip",
		zip:     zipped(t, files),
		lim:     Limits{MaxZipBytes: 64},
		wantErr: ReasonZipTooLarge,
	}, {
		name:    "bytes after the zip",
		zip:     append(zipped(t, files), 0),
		wantErr: ReasonMalformed,
	}, {
		name: "a zip comment",
		zip: func() []byte {
			z := zipped(t, files)
			z[len(z)-2] = 1
			return append(z, 'x')
		}(),
		wantErr: ReasonMalformed,
	}, {
		name:      "an encrypted file",
		zip:       rawZip(t, zip.Deflate, 0x1, files),
		wantErr:   ReasonEncrypted,
		wantEntry: MarkdownPath,
	}, {
		name:      "another compression method",
		zip:       rawZip(t, 99, 0, files),
		wantErr:   ReasonCompression,
		wantEntry: MarkdownPath,
	}, {
		name:    "not a zip",
		zip:     goldenPackage.Report,
		wantErr: ReasonMalformed,
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readPackage(bytes.NewReader(tc.zip), int64(len(tc.zip)), tc.lim.withDefaults())
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("readPackage: %v", err)
				}
				if diff := cmp.Diff(tc.zip, zipped(t, got.Files())); diff != "" {
					t.Errorf("Files: the entries do not rezip to the zip read (-want, +got):\n%s", diff)
				}
				return
			}
			if got != nil {
				t.Errorf("readPackage: got a package %+v alongside the error, want nil", got)
			}
			rerr, ok := errors.AsType[*Error](err)
			if !ok {
				t.Fatalf("readPackage: got %v, want an *Error", err)
			}
			if rerr.Reason != tc.wantErr || rerr.Entry != tc.wantEntry {
				t.Errorf("readPackage: got %s %q, want %s %q: %v", rerr.Reason, rerr.Entry, tc.wantErr, tc.wantEntry, err)
			}
		})
	}
}
