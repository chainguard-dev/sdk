/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package bundle_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"chainguard.dev/sdk/harness/bundle"
)

// gzipMember compresses data as one gzip member with no optional header
// fields.
func gzipMember(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("closing gzip: %v", err)
	}
	return buf.Bytes()
}

// regzip re-compresses a zstd bundle's tar as one gzip member, as a browser's
// CompressionStream writes it.
func regzip(t testing.TB, zstdBundle []byte) []byte {
	t.Helper()
	return gzipMember(t, untar(t, zstdBundle))
}

// Every rule here keeps bytes out of the bundle that the decoder would read
// past without decoding: no entry declares them and tree_sha256 never covers
// them, as with a zstd skippable frame.
func TestGzipHeaderAndMemberRules(t *testing.T) {
	zstdBundle, _ := pack(t, goldenManifest(), goldenEntries())
	valid := regzip(t, zstdBundle)
	edit := func(f func(b []byte) []byte) []byte {
		return f(bytes.Clone(valid))
	}
	withFlag := func(flg byte) []byte {
		return edit(func(b []byte) []byte { b[3] = flg; return b })
	}

	for _, tc := range []struct {
		name string
		data []byte
	}{
		// testdata/bundle-vectors.json has the rest: FTEXT, FHCRC, FEXTRA,
		// FNAME, FCOMMENT, reserved bit 5, a second member, trailing bytes
		// and a CRC-32 mismatch.
		{"reserved flag bit 6", withFlag(0x40)},
		{"reserved flag bit 7", withFlag(0x80)},
		{"compression method other than deflate", edit(func(b []byte) []byte { b[2] = 7; return b })},
		{"empty second member", append(bytes.Clone(valid), gzipMember(t, nil)...)},
		{"trailing zero bytes", append(bytes.Clone(valid), make([]byte, 512)...)},
		{"ISIZE mismatch", edit(func(b []byte) []byte { b[len(b)-1] ^= 1; return b })},
		{"truncated trailer", valid[:len(valid)-4]},
		{"magic alone", []byte{0x1f, 0x8b}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := bundle.Validate(t.Context(), bytes.NewReader(tc.data))
			if !isReason(err, bundle.ReasonMalformed) {
				t.Errorf("Validate: got %v, want %s", err, bundle.ReasonMalformed)
			}
		})
	}
}

// The size and ratio guards sit outside the decoder, so gzip gets them
// unchanged.
func TestGzipLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limits bundle.Limits
		body   string
		want   bundle.Reason
	}{{
		name:   "decoded stream too large",
		limits: bundle.Limits{MaxDecodedBytes: 4096, MaxFileBytes: 1 << 20},
		body:   strings.Repeat("x", 128<<10),
		want:   bundle.ReasonStreamTooLarge,
	}, {
		name:   "decompression ratio",
		limits: bundle.Limits{MaxRatio: 4, RatioFloorBytes: 4096, MaxFileBytes: 1 << 20, MaxDecodedBytes: 1 << 20},
		body:   strings.Repeat("x", 512<<10),
		want:   bundle.ReasonDecompressRatio,
	}, {
		name:   "compressed bundle too large",
		limits: bundle.Limits{MaxCompressedBytes: 16},
		body:   "x",
		want:   bundle.ReasonBundleTooLarge,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			data := regzip(t, rawBundle(t, nil, entries(file("big.bin", 0o644, tc.body))))
			_, err := (&bundle.Reader{Limits: tc.limits}).Read(t.Context(), bytes.NewReader(data), nil)
			if !isReason(err, tc.want) {
				t.Errorf("Read: got %v, want %s", err, tc.want)
			}
		})
	}
}

// A failure on the read that looks for bytes after the member must not pass
// for the end of the bundle: a limit hit there means bytes did follow.
func TestGzipFailureAfterMember(t *testing.T) {
	zstdBundle, _ := pack(t, goldenManifest(), goldenEntries())
	valid := regzip(t, zstdBundle)
	if _, err := bundle.Validate(t.Context(), bytes.NewReader(valid)); err != nil {
		t.Fatalf("Validate(valid): %v", err)
	}
	errSource := errors.New("source failed")
	for _, tc := range []struct {
		name   string
		limits bundle.Limits
		src    io.Reader
		want   func(error) bool
	}{{
		name: "source error",
		src:  io.MultiReader(bytes.NewReader(valid), iotest.ErrReader(errSource)),
		want: func(err error) bool { return errors.Is(err, errSource) },
	}, {
		name:   "compressed limit hit by trailing bytes",
		limits: bundle.Limits{MaxCompressedBytes: int64(len(valid))},
		src:    io.MultiReader(bytes.NewReader(valid), strings.NewReader("tail")),
		want:   func(err error) bool { return isReason(err, bundle.ReasonBundleTooLarge) },
	}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&bundle.Reader{Limits: tc.limits}).Read(t.Context(), tc.src, nil)
			if !tc.want(err) {
				t.Errorf("Read: got %v", err)
			}
		})
	}
}
