/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package reportopen

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"

	"google.golang.org/grpc"

	"chainguard.dev/sdk/harness"
	"chainguard.dev/sdk/harness/report"
	harnesspb "chainguard.dev/sdk/proto/chainguard/platform/harness/v1alpha2"
)

// MaxResponseSize is the gRPC receive limit [Fetch] sets on each GetReport
// call: one 8 MiB part plus the rest of the response.
const MaxResponseSize = 9 << 20

// maxSealedSize bounds the sealed report Fetch accepts: harness-fetch's
// maxSealedObject, a 64 MiB report plus the seal's header and chunk tags with
// margin. A legacy report.md is not held to the zip limit.
const maxSealedSize = 64<<20 + 64<<10

var (
	// ErrTooLarge is a sealed report larger than the harness serves.
	ErrTooLarge = errors.New("the sealed report is larger than the harness serves")
	// ErrMalformedResponse is a GetReport answer whose parts don't make up
	// one object: a part with no bytes before the end, at another offset
	// than asked, or past the end, a size or digest that changes between
	// parts, or a first part whose size, digest, key fingerprint or report
	// key is malformed or missing.
	ErrMalformedResponse = errors.New("the server's report parts are malformed")
	// ErrDigestMismatch is a sealed report whose SHA-256 is not the digest
	// the reviewer released.
	ErrDigestMismatch = errors.New("the sealed report does not match its released digest")
	// ErrKeyMismatch is a private key whose public half is not the key the
	// report key was wrapped to.
	ErrKeyMismatch = errors.New("the report was sealed to another key")
	// ErrForeignReportKey is a wrapped report key that does not open, or
	// opens as something other than this report's key.
	ErrForeignReportKey = errors.New("the wrapped report key is not this report's")
	// ErrNotSealedReport is an object that is not a sealed hunt report.
	ErrNotSealedReport = errors.New("the object is not a sealed hunt report")
	// ErrTampered is a sealed report that fails to authenticate: modified,
	// reordered or cut short.
	ErrTampered = errors.New("the sealed report fails to authenticate")
	// ErrHiddenZip is a report that does not start as a zip but holds a zip's
	// end record. Unzip tools read such a file as a zip, so it is neither a
	// legacy report.md nor a report zip.
	ErrHiddenZip = errors.New("the report is not a zip but holds one")
	// ErrEmptyReport is a report with no content: the hunt built no customer
	// report.
	ErrEmptyReport = errors.New("the report is empty")
)

// zipMagic opens a zip's first local header. A legacy report.md never starts
// with it.
var zipMagic = []byte("PK\x03\x04")

// Report is an opened hunt report. Exactly one of its fields is set.
type Report struct {
	// Archive is the report's harness-report-v1alpha1 zip, checked and
	// unpacked by [report.Read].
	Archive *report.Archive
	// Package is a customer report package: a zip of the four files an
	// operator releases, checked and unpacked by [report.ReadPackage].
	Package *report.Package
	// Markdown is a legacy report: a bare report.md, sealed before reports
	// were zips. It is returned as sealed, and its content is not checked.
	Markdown []byte
}

// Sealed is a hunt's sealed report, read whole and checked against its
// released digest.
type Sealed struct {
	data              []byte
	sha256            string
	wrappedKey        []byte
	customerKeySHA256 string
}

// SHA256 is the lowercase hex SHA-256 of the sealed report, the digest the
// reviewer released.
func (s *Sealed) SHA256() string { return s.sha256 }

// CustomerKeySHA256 is the lowercase hex SHA-256 of the DER
// SubjectPublicKeyInfo of the key that opens the report, as [KeySHA256]
// computes it. Use it to find the matching private key.
func (s *Sealed) CustomerKeySHA256() string { return s.customerKeySHA256 }

// Fetch reads the released report of the hunt whose UIDP is huntID, as the
// organization or folder parentID, and checks it against the digest the
// server returns. It is for a hunt that pinned a customer key; a hunt with
// no pinned key refuses it with FAILED_PRECONDITION, and its report needs
// [Download]. It sets the receive limit each call needs, so client may use
// gRPC's default limits.
//
// A server error is returned wrapped, so its gRPC status survives. Fetch
// fails with [ErrTooLarge], [ErrMalformedResponse] or [ErrDigestMismatch]
// when the server's answer doesn't hold together.
func Fetch(ctx context.Context, client harnesspb.ReportsClient, parentID, huntID string) (*Sealed, error) {
	if err := checkArgs(client, parentID, huntID); err != nil {
		return nil, err
	}
	return fetch(ctx, client, parentID, huntID, nil)
}

// Download fetches and opens the released report of the hunt whose UIDP is
// huntID, as the organization or folder parentID, for a hunt with no pinned
// key (HuntMetadata.customer_key_sha256 empty). It generates a one-time
// RSA-3072 key in memory, sends its public half as the download key, and
// drops the key once the report is open; the key is never written anywhere.
//
// A download that fails partway has lost its report key with its private
// key, so Download keeps nothing between calls: call it again to start over
// at offset 0 with a new key.
//
// It fails with the errors [Fetch] and [Sealed.Open] return, and with
// [ErrKeyMismatch] before any decrypt when the server wrapped the report key
// to another key than the download key. A server that doesn't serve download
// keys yet fails the call (with UNIMPLEMENTED where it can tell the key went
// unused) or wraps the report key to another key, which [ErrKeyMismatch]
// catches. A hunt that pinned a key refuses a download key with
// FAILED_PRECONDITION; open its report with [Fetch] and the pinned key's
// private half.
func Download(ctx context.Context, client harnesspb.ReportsClient, parentID, huntID string) (*Report, error) {
	if err := checkArgs(client, parentID, huntID); err != nil {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, harness.ReportKeyBits)
	if err != nil {
		return nil, fmt.Errorf("generate the download key: %w", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("encode the download key: %w", err)
	}
	s, err := fetch(ctx, client, parentID, huntID, der)
	if err != nil {
		return nil, err
	}
	return s.Open(key)
}

func checkArgs(client harnesspb.ReportsClient, parentID, huntID string) error {
	if client == nil {
		return errors.New("no Reports client")
	}
	if parentID == "" || huntID == "" {
		return errors.New("parentID and huntID are required")
	}
	return nil
}

// fetch reads the report, sending downloadKey on the call at offset 0, the
// only call the server reads it on.
func fetch(ctx context.Context, client harnesspb.ReportsClient, parentID, huntID string, downloadKey []byte) (*Sealed, error) {
	var (
		s           *Sealed
		size        int64
		downloadSHA string
	)
	if downloadKey != nil {
		sum := sha256.Sum256(downloadKey)
		downloadSHA = hex.EncodeToString(sum[:])
	}
	for offset := int64(0); s == nil || offset < size; {
		req := &harnesspb.GetReportRequest{
			ParentId: parentID,
			Id:       huntID,
			Offset:   offset,
			Object:   harnesspb.GetReportRequest_OBJECT_REPORT,
		}
		if offset == 0 {
			req.ReportPublicKey = downloadKey
		}
		part, err := client.GetReport(ctx, req, grpc.MaxCallRecvMsgSize(MaxResponseSize))
		if err != nil {
			return nil, fmt.Errorf("read the report at offset %d: %w", offset, err)
		}
		if s == nil {
			if s, err = firstPart(part); err != nil {
				return nil, err
			}
			// Open compares fingerprints only after a decrypt fails, so a server
			// that wrapped to another key is caught here, before reading the rest.
			if downloadSHA != "" && s.customerKeySHA256 != downloadSHA {
				return nil, fmt.Errorf("%w: the server wrapped the report key to %s, not to this download's key %s; it may not support download keys", ErrKeyMismatch, s.customerKeySHA256, downloadSHA)
			}
			size = part.GetSize()
		} else if part.GetSize() != size || part.GetSha256() != s.sha256 {
			return nil, fmt.Errorf("%w: the size or digest changed at offset %d", ErrMalformedResponse, offset)
		}
		data := part.GetData()
		switch {
		case part.GetOffset() != offset:
			return nil, fmt.Errorf("%w: asked for offset %d, got %d", ErrMalformedResponse, offset, part.GetOffset())
		case len(data) == 0:
			return nil, fmt.Errorf("%w: no bytes at offset %d of %d", ErrMalformedResponse, offset, size)
		case int64(len(data)) > size-offset:
			return nil, fmt.Errorf("%w: %d bytes at offset %d run past the end at %d", ErrMalformedResponse, len(data), offset, size)
		}
		s.data = append(s.data, data...)
		offset += int64(len(data))
	}
	sum := sha256.Sum256(s.data)
	if got := hex.EncodeToString(sum[:]); got != s.sha256 {
		return nil, fmt.Errorf("%w: got %s, want %s", ErrDigestMismatch, got, s.sha256)
	}
	return s, nil
}

// firstPart checks what only the report's first part carries, and returns a
// Sealed with room for the whole object.
func firstPart(part *harnesspb.Report) (*Sealed, error) {
	size := part.GetSize()
	switch {
	case size > maxSealedSize:
		return nil, fmt.Errorf("%w: %d bytes, limit is %d", ErrTooLarge, size, maxSealedSize)
	case size <= 0:
		return nil, fmt.Errorf("%w: size %d", ErrMalformedResponse, size)
	case !lowerHex(part.GetSha256(), sha256.Size):
		return nil, fmt.Errorf("%w: the digest is not lowercase hex SHA-256", ErrMalformedResponse)
	case !lowerHex(part.GetCustomerKeySha256(), sha256.Size):
		return nil, fmt.Errorf("%w: the customer key fingerprint is not lowercase hex SHA-256", ErrMalformedResponse)
	case len(part.GetCustomerWrappedReportDek()) == 0:
		return nil, fmt.Errorf("%w: the first part carries no report key", ErrMalformedResponse)
	}
	return &Sealed{
		data:              make([]byte, 0, size),
		sha256:            part.GetSha256(),
		wrappedKey:        bytes.Clone(part.GetCustomerWrappedReportDek()),
		customerKeySHA256: part.GetCustomerKeySha256(),
	}, nil
}

// Open decrypts the report with key, the customer's report private key. A
// report that starts as a zip is read as a harness-report-v1alpha1 zip into
// [Report.Archive], or, when it holds no report.yaml, as a customer report
// package into [Report.Package]. Any other report is a legacy report.md,
// returned in [Report.Markdown].
//
// It fails with [ErrKeyMismatch], naming both keys' fingerprints, when key is
// not the key the report was sealed to; with [ErrForeignReportKey] when the
// wrapped report key does not open, or is not bound to the report's hunt;
// with [ErrNotSealedReport] when the object is not sealed as a hunt report;
// with [ErrTampered] when it fails to authenticate; with [ErrEmptyReport]
// when the report has no content; and with [ErrHiddenZip] when a report that
// does not start as a zip holds one. A zip that both [report.Read] and
// [report.ReadPackage] refuse fails with an [*report.Error]: ReadPackage's,
// wrapped to say neither format matched, when the zip holds no report.yaml,
// and Read's otherwise.
func (s *Sealed) Open(key *rsa.PrivateKey) (*Report, error) {
	if key == nil {
		return nil, errors.New("no report private key")
	}
	fingerprint, err := KeySHA256(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	h, err := parseHeader(s.data)
	if err != nil {
		return nil, err
	}
	dek, err := unwrapReportKey(key, s.wrappedKey, h.hunt)
	// The server hashes the DER the customer uploaded, which differs from
	// fingerprint for a key Go parses but encodes otherwise, so only a key that
	// also fails to decrypt is another key.
	if errors.Is(err, errNotDecrypted) && fingerprint != s.customerKeySHA256 {
		return nil, fmt.Errorf("%w: the report opens with key %s, and the given key is %s", ErrKeyMismatch, s.customerKeySHA256, fingerprint)
	}
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	plaintext, err := h.open(s.data, dek)
	if err != nil {
		return nil, err
	}
	switch {
	case len(plaintext) == 0:
		return nil, ErrEmptyReport
	case bytes.HasPrefix(plaintext, zipMagic):
		a, err := report.Read(bytes.NewReader(plaintext), int64(len(plaintext)))
		if re, ok := errors.AsType[*report.Error](err); ok && re.Reason == report.ReasonMissingEntry && re.Entry == report.RecordPath {
			p, err := report.ReadPackage(bytes.NewReader(plaintext), int64(len(plaintext)))
			if err != nil {
				return nil, fmt.Errorf("the zip is neither a harness-report-v1alpha1 zip, having no %s, nor a customer report package: %w", report.RecordPath, err)
			}
			return &Report{Package: p}, nil
		}
		if err != nil {
			return nil, err
		}
		return &Report{Archive: a}, nil
	case bytes.Contains(plaintext, []byte("PK\x05\x06")):
		return nil, ErrHiddenZip
	default:
		return &Report{Markdown: plaintext}, nil
	}
}

// KeySHA256 returns the lowercase hex SHA-256 of pub's DER
// SubjectPublicKeyInfo as Go encodes it. That is the fingerprint the Reports
// and Hunts APIs name a customer key by, unless the key was uploaded
// in another encoding.
func KeySHA256(pub *rsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("encode the public key: %w", err)
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}

// lowerHex reports whether s is n bytes as lowercase hex.
func lowerHex(s string, n int) bool {
	if len(s) != 2*n {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
