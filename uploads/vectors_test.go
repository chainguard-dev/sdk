/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package uploads_test

import (
	"bytes"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"chainguard.dev/sdk/uploads"
)

// streamVectors mirrors testdata/stream-v2-vectors.json, the conformance
// vectors harness/upload-format.md publishes for clients in other languages.
type streamVectors struct {
	Description string `json:"description"`
	CRC32CCheck struct {
		InputHex string `json:"input_hex"`
		CRC32C   uint32 `json:"crc32c"`
	} `json:"crc32c_check"`
	Streams []struct {
		Name                string  `json:"name"`
		Description         string  `json:"description"`
		TestOnly            bool    `json:"test_only"`
		DEK                 string  `json:"dek_hex"`
		NoncePrefix         string  `json:"nonce_prefix_hex"`
		ChunkSize           uint32  `json:"chunk_size"`
		KeyVersion          uint64  `json:"key_version"`
		WrappedKey          string  `json:"wrapped_key_hex"`
		PlaintextHex        *string `json:"plaintext_hex"`
		PlaintextPatternLen *int64  `json:"plaintext_pattern_length"`
		Header              string  `json:"header_hex"`
		Envelope            string  `json:"envelope_hex"`
		EnvelopeSHA256      string  `json:"envelope_sha256"`
		EnvelopeSize        int64   `json:"envelope_size"`
		EnvelopeCRC32C      uint32  `json:"envelope_crc32c"`
	} `json:"stream_vectors"`
	SealedSizes []struct {
		ModulusBytes int   `json:"modulus_bytes"`
		Plaintext    int64 `json:"plaintext_size"`
		Envelope     int64 `json:"envelope_size"`
	} `json:"sealed_size_vectors"`
	Rejects []struct {
		Name     string `json:"name"`
		Note     string `json:"note"`
		Envelope string `json:"envelope_hex"`
	} `json:"reject_vectors"`
}

func loadStreamVectors(t *testing.T) *streamVectors {
	t.Helper()
	b, err := os.ReadFile("testdata/stream-v2-vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var v streamVectors
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	return &v
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	return b
}

// crc32c runs b through the CRC32CWriter a client streams its upload through.
func crc32c(t *testing.T, b []byte) uint32 {
	t.Helper()
	cw := uploads.NewCRC32CWriter(io.Discard)
	if _, err := cw.Write(b); err != nil {
		t.Fatalf("crc32c write: %v", err)
	}
	return cw.Sum32()
}

// TestStreamVectors checks each vector three ways: the header is the layout
// built from the vector's inputs, the envelope is that header followed by
// chunks sealChunks recomputes, and OpenStream opens it to the plaintext.
func TestStreamVectors(t *testing.T) {
	v := loadStreamVectors(t)
	if len(v.Streams) == 0 {
		t.Fatal("no stream vectors")
	}
	for _, tc := range v.Streams {
		t.Run(tc.Name, func(t *testing.T) {
			// test_only is what tells a client which vectors no writer may emit.
			if want := tc.ChunkSize != uploads.StreamChunkSize; tc.TestOnly != want {
				t.Errorf("test_only: got = %t, want = %t for chunk size %d", tc.TestOnly, want, tc.ChunkSize)
			}
			dek := mustHex(t, tc.DEK)
			prefix := mustHex(t, tc.NoncePrefix)
			wrapped := mustHex(t, tc.WrappedKey)

			var plaintext []byte
			switch {
			case tc.PlaintextHex != nil && tc.PlaintextPatternLen == nil:
				plaintext = mustHex(t, *tc.PlaintextHex)
			case tc.PlaintextHex == nil && tc.PlaintextPatternLen != nil:
				plaintext = make([]byte, *tc.PlaintextPatternLen)
				for i := range plaintext {
					plaintext[i] = byte(i)
				}
			default:
				t.Fatal("vector needs exactly one of plaintext_hex and plaintext_pattern_length")
			}

			header := []byte("CGUS\x02")
			header = append(header, prefix...)
			header = binary.BigEndian.AppendUint32(header, tc.ChunkSize)
			header = binary.BigEndian.AppendUint64(header, tc.KeyVersion)
			header = binary.BigEndian.AppendUint16(header, uint16(len(wrapped)))
			header = append(header, wrapped...)
			if got := hex.EncodeToString(header); got != tc.Header {
				t.Fatalf("header: got = %s, want = %s", got, tc.Header)
			}

			envelope := bytes.Clone(header)
			for _, chunk := range sealChunks(t, dek, prefix, header, plaintext, int(tc.ChunkSize)) {
				envelope = append(envelope, chunk...)
			}
			if tc.Envelope != "" && hex.EncodeToString(envelope) != tc.Envelope {
				t.Errorf("envelope differs from envelope_hex")
			}
			if got := sha256.Sum256(envelope); hex.EncodeToString(got[:]) != tc.EnvelopeSHA256 {
				t.Errorf("envelope sha256: got = %x, want = %s", got, tc.EnvelopeSHA256)
			}
			if got := int64(len(envelope)); got != tc.EnvelopeSize {
				t.Errorf("envelope size: got = %d, want = %d", got, tc.EnvelopeSize)
			}
			if got := crc32c(t, envelope); got != tc.EnvelopeCRC32C {
				t.Errorf("envelope crc32c: got = %d, want = %d", got, tc.EnvelopeCRC32C)
			}

			r, err := uploads.OpenStream(bytes.NewReader(envelope), func(keyVersion string, wrappedKey []byte) ([]byte, error) {
				if want := strconv.FormatUint(tc.KeyVersion, 10); keyVersion != want {
					t.Errorf("unwrap key version: got = %q, want = %q", keyVersion, want)
				}
				if !bytes.Equal(wrappedKey, wrapped) {
					t.Errorf("unwrap wrapped key: got = %x, want = %x", wrappedKey, wrapped)
				}
				return bytes.Clone(dek), nil
			})
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if !bytes.Equal(got, plaintext) {
				t.Errorf("plaintext: got %d bytes, want %d bytes", len(got), len(plaintext))
			}
		})
	}
}

// TestStreamVectorsCarryKnownAnswers keeps the published vectors and the
// known-answer vectors one set of bytes: each KAT vector is in the file under
// its name.
func TestStreamVectorsCarryKnownAnswers(t *testing.T) {
	published := map[string]string{}
	for _, tc := range loadStreamVectors(t).Streams {
		published[tc.Name] = tc.Envelope
	}
	for _, kat := range katVectors {
		if got, want := published[kat.name], kat.header+strings.Join(kat.chunks, ""); got != want {
			t.Errorf("%s: envelope_hex differs from the known-answer vector", kat.name)
		}
	}
}

func TestSealedSizeVectors(t *testing.T) {
	v := loadStreamVectors(t)
	if len(v.SealedSizes) == 0 {
		t.Fatal("no sealed size vectors")
	}
	for _, tc := range v.SealedSizes {
		// SealedSize reads only the modulus width, so it need not be a real key.
		pub := &rsa.PublicKey{N: new(big.Int).Lsh(big.NewInt(1), uint(tc.ModulusBytes*8-1)), E: 65537}
		got, err := uploads.SealedSize(pub, tc.Plaintext)
		if err != nil {
			t.Errorf("modulus %d, plaintext %d: %v", tc.ModulusBytes, tc.Plaintext, err)
			continue
		}
		if got != tc.Envelope {
			t.Errorf("modulus %d, plaintext %d: got = %d, want = %d", tc.ModulusBytes, tc.Plaintext, got, tc.Envelope)
		}
	}
}

func TestStreamRejectVectors(t *testing.T) {
	v := loadStreamVectors(t)
	if len(v.Rejects) == 0 {
		t.Fatal("no reject vectors")
	}
	dek := mustHex(t, v.Streams[0].DEK)
	for _, tc := range v.Rejects {
		t.Run(tc.Name, func(t *testing.T) {
			r, err := uploads.OpenStream(bytes.NewReader(mustHex(t, tc.Envelope)), func(string, []byte) ([]byte, error) {
				return bytes.Clone(dek), nil
			})
			if err == nil {
				_, err = io.ReadAll(r)
			}
			if err == nil {
				t.Error("envelope opened, want an error")
			}
		})
	}
}

func TestCRC32CVector(t *testing.T) {
	v := loadStreamVectors(t)
	if got := crc32c(t, mustHex(t, v.CRC32CCheck.InputHex)); got != v.CRC32CCheck.CRC32C {
		t.Errorf("crc32c: got = %d, want = %d", got, v.CRC32CCheck.CRC32C)
	}
}
