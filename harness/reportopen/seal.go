/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package reportopen

import (
	"bytes"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"chainguard.dev/sdk/internal/aeadstream"
)

// The sealed report's layout, as the harness writes it:
//
//	magic        4 bytes  "CGRS"
//	format       1 byte   1
//	nonce prefix 7 bytes  random per object
//	chunk size   4 bytes  big-endian
//	binding      2-byte big-endian length, then the purpose tag, the hunt's
//	             UUID and "report", each a 2-byte big-endian length and its
//	             bytes
//	chunks       aeadstream's, with the whole header as additional data
//
// The wrapped report key is the RSA-OAEP-SHA256 ciphertext, with no label,
// of customerReportKeyTag || the hunt's UUID || the 32-byte key.
const (
	sealedMagic  = "CGRS"
	sealedFormat = 1
	// sealedFixedSize is magic, format, nonce prefix, chunk size and the
	// binding's length.
	sealedFixedSize = len(sealedMagic) + 1 + aeadstream.NoncePrefixSize + 4 + 2
	// maxBindingSize bounds the binding read from an unauthenticated header.
	maxBindingSize = 2048

	runObjectTag         = "harness-run-object-v1alpha1"
	reportDetail         = "report"
	customerReportKeyTag = "harness-report-dek-customer-v1alpha1"

	uuidSize = 36
)

// errNotDecrypted is a wrapped report key the private key does not decrypt.
var errNotDecrypted = errors.New("it does not decrypt with this key")

// header is a sealed report's parsed header.
type header struct {
	// raw is the whole header, every chunk's additional data.
	raw         []byte
	noncePrefix []byte
	chunkSize   int
	hunt        string
}

// parseHeader reads the header at the start of sealed and refuses one not
// bound as a hunt's report.
func parseHeader(sealed []byte) (*header, error) {
	if len(sealed) < sealedFixedSize {
		return nil, fmt.Errorf("%w: %d bytes is shorter than a header", ErrNotSealedReport, len(sealed))
	}
	if string(sealed[:len(sealedMagic)]) != sealedMagic {
		return nil, fmt.Errorf("%w: no sealed object magic", ErrNotSealedReport)
	}
	if f := sealed[len(sealedMagic)]; f != sealedFormat {
		return nil, fmt.Errorf("%w: unsupported format %d", ErrNotSealedReport, f)
	}
	prefixAt := len(sealedMagic) + 1
	sizeAt := prefixAt + aeadstream.NoncePrefixSize
	chunkSize := binary.BigEndian.Uint32(sealed[sizeAt:])
	if chunkSize == 0 || chunkSize > aeadstream.MaxChunkSize {
		return nil, fmt.Errorf("%w: chunk size %d, want 1 to %d", ErrNotSealedReport, chunkSize, aeadstream.MaxChunkSize)
	}
	bindingLen := int(binary.BigEndian.Uint16(sealed[sizeAt+4:]))
	if bindingLen > maxBindingSize || len(sealed) < sealedFixedSize+bindingLen {
		return nil, fmt.Errorf("%w: a %d-byte binding", ErrNotSealedReport, bindingLen)
	}
	fields, ok := splitBinding(sealed[sealedFixedSize : sealedFixedSize+bindingLen])
	if !ok {
		return nil, fmt.Errorf("%w: the binding is malformed", ErrNotSealedReport)
	}
	tag, hunt, detail := fields[0], fields[1], fields[2]
	if tag != runObjectTag || detail != reportDetail || !canonicalUUID(hunt) {
		return nil, fmt.Errorf("%w: it is sealed for another purpose", ErrNotSealedReport)
	}
	return &header{
		raw:         sealed[:sealedFixedSize+bindingLen],
		noncePrefix: sealed[prefixAt:sizeAt],
		chunkSize:   int(chunkSize),
		hunt:        hunt,
	}, nil
}

// splitBinding returns the binding's three length-prefixed fields, and false
// unless they fill it exactly.
func splitBinding(b []byte) ([3]string, bool) {
	var fields [3]string
	for i := range fields {
		if len(b) < 2 {
			return fields, false
		}
		n := int(binary.BigEndian.Uint16(b))
		if len(b) < 2+n {
			return fields, false
		}
		fields[i], b = string(b[2:2+n]), b[2+n:]
	}
	return fields, len(b) == 0
}

// open returns the plaintext of sealed, whose header h parsed, under dek.
func (h *header) open(sealed, dek []byte) ([]byte, error) {
	r, err := aeadstream.NewReader(bytes.NewReader(sealed[len(h.raw):]), dek, h.raw, h.noncePrefix, h.chunkSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTampered, err)
	}
	// The plaintext is shorter than sealed, which Fetch bounded.
	plaintext, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTampered, err)
	}
	return plaintext, nil
}

// unwrapReportKey decrypts wrapped with key and returns the report key it
// holds, refusing one not tagged as hunt's report key wrapped for a customer.
func unwrapReportKey(key *rsa.PrivateKey, wrapped []byte, hunt string) ([]byte, error) {
	plaintext, err := rsa.DecryptOAEP(sha256.New(), nil, key, wrapped, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w: %w", ErrForeignReportKey, errNotDecrypted, err)
	}
	defer clear(plaintext)
	if len(plaintext) != len(customerReportKeyTag)+uuidSize+aeadstream.KeySize {
		return nil, fmt.Errorf("%w: it is %d bytes", ErrForeignReportKey, len(plaintext))
	}
	tag, rest := plaintext[:len(customerReportKeyTag)], plaintext[len(customerReportKeyTag):]
	if string(tag) != customerReportKeyTag {
		return nil, fmt.Errorf("%w: it is not tagged as a report key wrapped for a customer", ErrForeignReportKey)
	}
	if string(rest[:uuidSize]) != hunt {
		return nil, fmt.Errorf("%w: it is bound to another hunt", ErrForeignReportKey)
	}
	return bytes.Clone(rest[uuidSize:]), nil
}

// canonicalUUID reports whether s is a UUID in lowercase hyphenated form,
// the one form the harness binds.
func canonicalUUID(s string) bool {
	if len(s) != uuidSize {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
