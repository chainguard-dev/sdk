/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package bundle

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"testing"
)

// A PAX size record is read only on a regular file too large for ustar, and
// only in canonical decimal, so one file has one framing.
func TestCheckHeaderPAXSize(t *testing.T) {
	for _, tt := range []struct {
		name     string
		typeflag byte
		size     int64
		record   string
		ok       bool
	}{
		{name: "8 GiB-1 with no record", typeflag: tar.TypeReg, size: 8<<30 - 1, ok: true},
		{name: "8 GiB", typeflag: tar.TypeReg, size: 8 << 30, record: "8589934592", ok: true},
		{name: "15 GiB", typeflag: tar.TypeReg, size: 15 << 30, record: "16106127360", ok: true},
		{name: "8 GiB-1 with a record", typeflag: tar.TypeReg, size: 8<<30 - 1, record: "8589934591"},
		{name: "a small file with a record", typeflag: tar.TypeReg, size: 5, record: "5"},
		{name: "a plus sign", typeflag: tar.TypeReg, size: 8 << 30, record: "+8589934592"},
		{name: "a leading zero", typeflag: tar.TypeReg, size: 8 << 30, record: "08589934592"},
		{name: "a directory", typeflag: tar.TypeDir, size: 8 << 30, record: "8589934592"},
		{name: "a symlink", typeflag: tar.TypeSymlink, record: "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hdr := &tar.Header{
				Typeflag: tt.typeflag,
				Name:     "image.bin",
				Mode:     0o644,
				Size:     tt.size,
				ModTime:  epoch,
				Format:   tar.FormatPAX,
			}
			if tt.record != "" {
				hdr.PAXRecords = map[string]string{"size": tt.record}
			}
			err := checkHeader(hdr, DefaultLimits())
			if tt.ok && err != nil {
				t.Fatalf("checkHeader: got = %v, want = nil", err)
			}
			if e, isErr := errors.AsType[*Error](err); !tt.ok && (!isErr || e.Reason != ReasonMetadata) {
				t.Fatalf("checkHeader: got = %v, want = %s", err, ReasonMetadata)
			}
		})
	}
}

// The writer's header for a file of 8 GiB or more carries a PAX size record,
// and the reader accepts it. Packing that much content is too slow for a test,
// so the entry stops after its header and the header goes to entryFromHeader.
func TestWriterSizeRecordIsRead(t *testing.T) {
	errNoContent := errors.New("no content")
	for _, size := range []int64{8 << 30, 15 << 30} {
		var buf bytes.Buffer
		e := Entry{
			Path: "image.bin", Type: TypeFile, Mode: modeFile, Size: size,
			Open: func() (io.ReadCloser, error) { return nil, errNoContent },
		}
		if err := writeEntry(tar.NewWriter(&buf), e, ""); !errors.Is(err, errNoContent) {
			t.Fatalf("writeEntry(%d): got = %v, want = %v", size, err, errNoContent)
		}
		hdr, err := tar.NewReader(&buf).Next()
		if err != nil {
			t.Fatalf("reading the header back: %v", err)
		}
		if _, ok := hdr.PAXRecords["size"]; !ok {
			t.Fatalf("size %d: the header has no PAX size record, so this test no longer covers one", size)
		}
		got, err := entryFromHeader(hdr, DefaultLimits())
		if err != nil {
			t.Fatalf("entryFromHeader(%d): %v", size, err)
		}
		if got.Size != size {
			t.Errorf("Size: got = %d, want = %d", got.Size, size)
		}
	}
}
