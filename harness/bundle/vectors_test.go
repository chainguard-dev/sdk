/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package bundle_test

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"chainguard.dev/sdk/harness/bundle"
	"github.com/google/go-cmp/cmp"
)

type acceptVector struct {
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	Bundle        string           `json:"bundle_hex"`
	BundleSize    int              `json:"bundle_size"`
	BundleSHA256  string           `json:"bundle_sha256"`
	Manifest      *bundle.Manifest `json:"manifest"`
	TreeHashInput string           `json:"tree_hash_input"`
}

// bundleVectors mirrors testdata/bundle-vectors.json, the conformance vectors
// harness/upload-format.md publishes for clients in other languages.
type bundleVectors struct {
	Description       string         `json:"description"`
	Accept            []acceptVector `json:"accept"`
	TreeHashEdgeCases []acceptVector `json:"tree_hash_edge_cases"`
	Reject            []struct {
		Name   string        `json:"name"`
		Bundle string        `json:"bundle_hex"`
		Reason bundle.Reason `json:"reason"`
	} `json:"reject"`
}

func loadBundleVectors(t *testing.T) *bundleVectors {
	t.Helper()
	b, err := os.ReadFile("testdata/bundle-vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var v bundleVectors
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	if len(v.Accept) == 0 || len(v.Reject) == 0 {
		t.Fatal("vectors file has no accept or no reject vectors")
	}
	return &v
}

func TestBundleAcceptVectors(t *testing.T) {
	v := loadBundleVectors(t)
	for _, tc := range append(v.Accept, v.TreeHashEdgeCases...) {
		t.Run(tc.Name, func(t *testing.T) {
			raw, err := hex.DecodeString(tc.Bundle)
			if err != nil {
				t.Fatalf("decode bundle: %v", err)
			}
			if len(raw) != tc.BundleSize {
				t.Errorf("bundle size: got = %d, want = %d", len(raw), tc.BundleSize)
			}
			if sum := sha256.Sum256(raw); "sha256:"+hex.EncodeToString(sum[:]) != tc.BundleSHA256 {
				t.Errorf("bundle sha256: got = sha256:%x, want = %s", sum, tc.BundleSHA256)
			}
			m, err := bundle.Validate(t.Context(), bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			if tc.Manifest != nil {
				if diff := cmp.Diff(tc.Manifest, m); diff != "" {
					t.Errorf("manifest (-want, +got):\n%s", diff)
				}
			}
			if tc.TreeHashInput != "" {
				if sum := sha256.Sum256([]byte(tc.TreeHashInput)); hex.EncodeToString(sum[:]) != m.TreeSHA256 {
					t.Errorf("tree_hash_input hashes to %x, manifest declares %s", sum, m.TreeSHA256)
				}
			}
		})
	}
}

// TestGoldenVectorsMatchWriter re-packs each golden vector's tree with
// bundle.Writer. The spec is normative about what the writer produces, so a
// writer change the reader still accepts must not leave the vectors stale.
// The compressed bytes are not pinned, so the decompressed tar is compared.
func TestGoldenVectorsMatchWriter(t *testing.T) {
	var golden int
	for _, tc := range loadBundleVectors(t).Accept {
		if tc.Manifest == nil {
			continue
		}
		golden++
		t.Run(tc.Name, func(t *testing.T) {
			raw, err := hex.DecodeString(tc.Bundle)
			if err != nil {
				t.Fatalf("decode bundle: %v", err)
			}
			want := untar(t, raw)

			var entries []bundle.Entry
			tr := tar.NewReader(bytes.NewReader(want))
			for {
				h, err := tr.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("read tar: %v", err)
				}
				if h.Name == bundle.ManifestPath {
					continue
				}
				e := bundle.Entry{Path: strings.TrimSuffix(h.Name, "/"), Mode: os.FileMode(h.Mode)}
				switch h.Typeflag {
				case tar.TypeReg:
					content, err := io.ReadAll(tr)
					if err != nil {
						t.Fatalf("read %s: %v", h.Name, err)
					}
					e.Type, e.Size = bundle.TypeFile, int64(len(content))
					e.Open = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil }
				case tar.TypeDir:
					e.Type = bundle.TypeDir
				case tar.TypeSymlink:
					e.Type, e.LinkTarget = bundle.TypeSymlink, h.Linkname
				default:
					t.Fatalf("%s: unexpected typeflag %q", h.Name, h.Typeflag)
				}
				entries = append(entries, e)
			}

			var out bytes.Buffer
			m, err := (&bundle.Writer{}).Write(t.Context(), &out, bundle.Manifest{
				Kind:           tc.Manifest.Kind,
				Commit:         tc.Manifest.Commit,
				Dirty:          tc.Manifest.Dirty,
				IncludeIgnored: tc.Manifest.IncludeIgnored,
				Client:         tc.Manifest.Client,
			}, entries)
			if err != nil {
				t.Fatalf("write: %v", err)
			}
			if diff := cmp.Diff(tc.Manifest, m); diff != "" {
				t.Errorf("manifest (-want, +got):\n%s", diff)
			}
			if got := untar(t, out.Bytes()); !bytes.Equal(got, want) {
				i := 0
				for i < min(len(got), len(want)) && got[i] == want[i] {
					i++
				}
				t.Errorf("re-packed tar differs from the golden vector's at byte %d: got %d bytes, want %d", i, len(got), len(want))
			}
		})
	}
	if golden == 0 {
		t.Fatal("no golden vectors")
	}
}

func TestBundleRejectVectors(t *testing.T) {
	for _, tc := range loadBundleVectors(t).Reject {
		t.Run(tc.Name, func(t *testing.T) {
			raw, err := hex.DecodeString(tc.Bundle)
			if err != nil {
				t.Fatalf("decode bundle: %v", err)
			}
			_, err = bundle.Validate(t.Context(), bytes.NewReader(raw))
			rejected, ok := errors.AsType[*bundle.Error](err)
			if !ok {
				t.Fatalf("validate: got %v, want a *bundle.Error", err)
			}
			if rejected.Reason != tc.Reason {
				t.Errorf("reason: got = %s, want = %s (%v)", rejected.Reason, tc.Reason, err)
			}
		})
	}
}
