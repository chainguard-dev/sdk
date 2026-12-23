/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package reportopen_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"chainguard.dev/sdk/harness"
	"chainguard.dev/sdk/harness/report"
	"chainguard.dev/sdk/harness/reportopen"
	"chainguard.dev/sdk/internal/aeadstream"
	harnesspb "chainguard.dev/sdk/proto/chainguard/platform/harness/v1alpha2"
)

const (
	runObjectTag         = "harness-run-object-v1alpha1"
	customerReportKeyTag = "harness-report-dek-customer-v1alpha1"
	// testChunkSize is small, so a test report spans several chunks.
	testChunkSize = 256
	testParent    = "0123456789abcdef0123456789abcdef01234567"
	testHunt      = testParent + "/0123456789abcdef"
)

// testKeys are two RSA-3072 customer keys, generated once since generation is slow.
var testKeys = sync.OnceValues(func() ([2]*rsa.PrivateKey, error) {
	var keys [2]*rsa.PrivateKey
	for i := range keys {
		k, err := rsa.GenerateKey(rand.Reader, 3072)
		if err != nil {
			return keys, err
		}
		keys[i] = k
	}
	return keys, nil
})

func keys(t *testing.T) (customer, other *rsa.PrivateKey) {
	t.Helper()
	k, err := testKeys()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	return k[0], k[1]
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return b
}

// newHunt is a random hunt UUID in the canonical form the harness binds.
func newHunt(t *testing.T) string {
	t.Helper()
	b := randomBytes(t, 16)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func hexSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func fingerprint(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	fp, err := reportopen.KeySHA256(&key.PublicKey)
	if err != nil {
		t.Fatalf("KeySHA256: %v", err)
	}
	return fp
}

// TestKeySHA256 pins KeySHA256 to the fingerprint the server computes: the
// SHA-256 of the SubjectPublicKeyInfo DER a client uploads, which
// harness.ParseReportPublicKey accepts.
func TestKeySHA256(t *testing.T) {
	customer, _ := keys(t)
	der, err := x509.MarshalPKIXPublicKey(&customer.PublicKey)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey: %v", err)
	}
	if _, err := harness.ParseReportPublicKey(der); err != nil {
		t.Fatalf("ParseReportPublicKey: %v", err)
	}
	sum := sha256.Sum256(der)
	got, err := reportopen.KeySHA256(&customer.PublicKey)
	if err != nil {
		t.Fatalf("KeySHA256: %v", err)
	}
	if want := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("KeySHA256: got %s, want %s", got, want)
	}
}

// reportZip is a minimal report the format admits, zipped as the pipeline
// zips one.
func reportZip(t *testing.T) []byte {
	t.Helper()
	start := time.Date(2026, time.November, 30, 10, 0, 0, 0, time.UTC)
	yml, err := report.Encode(&report.Record{
		Format: report.Format,
		Hunt: report.HuntSummary{
			Status:  report.StatusRootEnded,
			Sources: []report.Source{{TreeSHA256: hexSHA256(randomBytes(t, 8)), Files: 1, Bytes: 9}},
			Started: start,
			Ended:   start.Add(time.Hour),
		},
		Found: report.Found{Prose: "nothing found"},
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range []report.Entry{
		{Name: report.RecordPath, Data: yml},
		{Name: report.MarkdownPath, Data: []byte("# Report\n\n" + strings.Repeat("Nothing found. ", 64))},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.Name, Method: zip.Deflate, Modified: time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatalf("CreateHeader: %v", err)
		}
		if _, err := w.Write(e.Data); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	return b.Bytes()
}

// seal seals plaintext as the harness seals a run object, bound to tag, hunt
// and detail, in chunks of testChunkSize.
func seal(t *testing.T, dek []byte, tag, hunt, detail string, plaintext []byte) []byte {
	t.Helper()
	return sealChunked(t, testChunkSize, dek, tag, hunt, detail, plaintext)
}

func sealChunked(t *testing.T, chunkSize int, dek []byte, tag, hunt, detail string, plaintext []byte) []byte {
	t.Helper()
	var binding []byte
	for _, f := range []string{tag, hunt, detail} {
		binding = binary.BigEndian.AppendUint16(binding, uint16(len(f)))
		binding = append(binding, f...)
	}
	prefix := randomBytes(t, aeadstream.NoncePrefixSize)
	header := append([]byte("CGRS\x01"), prefix...)
	header = binary.BigEndian.AppendUint32(header, uint32(chunkSize))
	header = binary.BigEndian.AppendUint16(header, uint16(len(binding)))
	header = append(header, binding...)

	out := bytes.NewBuffer(bytes.Clone(header))
	w, err := aeadstream.NewWriter(out, dek, header, prefix, chunkSize)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if _, err := w.Write(plaintext); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return out.Bytes()
}

// wrap wraps dek to pub as tag || hunt || dek.
func wrap(t *testing.T, pub *rsa.PublicKey, tag, hunt string, dek []byte) []byte {
	t.Helper()
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, []byte(tag+hunt+string(dek)), nil)
	if err != nil {
		t.Fatalf("EncryptOAEP: %v", err)
	}
	return wrapped
}

// fakeReports serves object in parts of page bytes, as the Reports API does.
// edit, if set, changes each answer before it is returned.
//
// As GetReportRequest.report_public_key documents, a download key on the call at
// offset 0 is first parsed with harness.ParseReportPublicKey, so a bad key is
// INVALID_ARGUMENT. With dek set, the hunt has no pinned key, and the key gets
// dek wrapped to it for hunt, named by the SHA-256 of the DER sent. Without
// dek, the hunt is pinned to keySHA and refuses a download key.
type fakeReports struct {
	object  []byte
	wrapped []byte
	keySHA  string
	page    int
	err     error
	edit    func(req *harnesspb.GetReportRequest, part *harnesspb.Report)

	dek  []byte
	hunt string
	// downloadKeys records each download key read, one per download.
	downloadKeys [][]byte
	// keyedOffsets records the offset of every call that sent a key, read or
	// not, since the server ignores a key past offset 0.
	keyedOffsets []int64
	// calls counts GetReport calls.
	calls int
}

var _ harnesspb.ReportsClient = (*fakeReports)(nil)

func (f *fakeReports) GetReport(_ context.Context, req *harnesspb.GetReportRequest, opts ...grpc.CallOption) (*harnesspb.Report, error) {
	f.calls++
	if len(req.GetReportPublicKey()) > 0 {
		f.keyedOffsets = append(f.keyedOffsets, req.GetOffset())
	}
	if f.err != nil {
		return nil, f.err
	}
	// An 8 MiB part needs a raised limit, which a fake that sends small parts
	// would never notice missing.
	raised := false
	for _, o := range opts {
		if o, ok := o.(grpc.MaxRecvMsgSizeCallOption); ok && o.MaxRecvMsgSize >= 9<<20 {
			raised = true
		}
	}
	switch {
	case !raised:
		return nil, status.Error(codes.ResourceExhausted, "receive limit not raised")
	case req.GetParentId() != testParent || req.GetId() != testHunt:
		return nil, status.Error(codes.NotFound, "no such hunt")
	case req.GetObject() != harnesspb.GetReportRequest_OBJECT_REPORT:
		return nil, status.Error(codes.InvalidArgument, "not the report")
	case req.GetOffset() < 0 || req.GetOffset() >= int64(len(f.object)):
		return nil, status.Error(codes.OutOfRange, "offset is past the end")
	}
	off := int(req.GetOffset())
	part := &harnesspb.Report{
		Size:   int64(len(f.object)),
		Sha256: hexSHA256(f.object),
		Data:   bytes.Clone(f.object[off:min(off+f.page, len(f.object))]),
		Offset: req.GetOffset(),
	}
	if off == 0 {
		part.CustomerWrappedReportDek = f.wrapped
		part.CustomerKeySha256 = f.keySHA
		if der := req.GetReportPublicKey(); len(der) > 0 {
			pub, err := harness.ParseReportPublicKey(der)
			if err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
			if f.dek == nil {
				return nil, status.Error(codes.FailedPrecondition, "the hunt pinned a customer key")
			}
			f.downloadKeys = append(f.downloadKeys, bytes.Clone(der))
			wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, []byte(customerReportKeyTag+f.hunt+string(f.dek)), nil)
			if err != nil {
				return nil, status.Error(codes.Internal, err.Error())
			}
			part.CustomerWrappedReportDek = wrapped
			part.CustomerKeySha256 = hexSHA256(der)
		}
	}
	if f.edit != nil {
		f.edit(req, part)
	}
	return part, nil
}

// fetch fetches object, served with wrapped and keySHA, in parts of 100 bytes.
func fetch(t *testing.T, object, wrapped []byte, keySHA string) *reportopen.Sealed {
	t.Helper()
	client := &fakeReports{object: object, wrapped: wrapped, keySHA: keySHA, page: 100}
	sealed, err := reportopen.Fetch(t.Context(), client, testParent, testHunt)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	return sealed
}

// sealedReport is one hunt's report sealed and wrapped to customer.
type sealedReport struct {
	zip, object, wrapped, dek []byte
	hunt                      string
}

func newSealedReport(t *testing.T, customer *rsa.PrivateKey) sealedReport {
	t.Helper()
	s := sealedReport{zip: reportZip(t), dek: randomBytes(t, 32), hunt: newHunt(t)}
	s.object = seal(t, s.dek, runObjectTag, s.hunt, "report", s.zip)
	s.wrapped = wrap(t, &customer.PublicKey, customerReportKeyTag, s.hunt, s.dek)
	return s
}

func TestFetchOpen(t *testing.T) {
	customer, _ := keys(t)
	s := newSealedReport(t, customer)
	archive, err := report.Read(bytes.NewReader(s.zip), int64(len(s.zip)))
	if err != nil {
		t.Fatalf("report.Read of the test zip: %v", err)
	}
	want := &reportopen.Report{Archive: archive}
	type sealedInfo struct{ SHA256, CustomerKeySHA256 string }
	wantInfo := sealedInfo{SHA256: hexSHA256(s.object), CustomerKeySHA256: fingerprint(t, customer)}

	for _, page := range []int{len(s.object), len(s.object) - 1, testChunkSize + 16, 7, 1} {
		t.Run(fmt.Sprintf("parts of %d bytes", page), func(t *testing.T) {
			client := &fakeReports{object: s.object, wrapped: s.wrapped, keySHA: wantInfo.CustomerKeySHA256, page: page}
			sealed, err := reportopen.Fetch(t.Context(), client, testParent, testHunt)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if diff := cmp.Diff(wantInfo, sealedInfo{SHA256: sealed.SHA256(), CustomerKeySHA256: sealed.CustomerKeySHA256()}); diff != "" {
				t.Errorf("Sealed (-want, +got):\n%s", diff)
			}
			got, err := sealed.Open(customer)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Open (-want, +got):\n%s", diff)
			}
			if len(client.keyedOffsets) != 0 {
				t.Errorf("Fetch sent a download key at offsets %v, want none", client.keyedOffsets)
			}
		})
	}
}

func TestFetchRefuses(t *testing.T) {
	customer, _ := keys(t)
	s := newSealedReport(t, customer)
	keySHA := fingerprint(t, customer)
	// The largest sealed report the harness serves.
	maxSealed := int64(64<<20 + 64<<10)
	onFirst := func(edit func(*harnesspb.Report)) func(*harnesspb.GetReportRequest, *harnesspb.Report) {
		return func(req *harnesspb.GetReportRequest, part *harnesspb.Report) {
			if req.GetOffset() == 0 {
				edit(part)
			}
		}
	}
	onLater := func(edit func(*harnesspb.Report)) func(*harnesspb.GetReportRequest, *harnesspb.Report) {
		return func(req *harnesspb.GetReportRequest, part *harnesspb.Report) {
			if req.GetOffset() > 0 {
				edit(part)
			}
		}
	}

	for _, tc := range []struct {
		name    string
		edit    func(*harnesspb.GetReportRequest, *harnesspb.Report)
		wantErr error
	}{{
		name:    "a size larger than any report",
		edit:    onFirst(func(p *harnesspb.Report) { p.Size = maxSealed + 1 }),
		wantErr: reportopen.ErrTooLarge,
	}, {
		// Later parts report the real size, so it fails, but not as too large.
		name:    "a size at the limit",
		edit:    onFirst(func(p *harnesspb.Report) { p.Size = maxSealed }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a size of zero",
		edit:    onFirst(func(p *harnesspb.Report) { p.Size, p.Data = 0, nil }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "no bytes before the end",
		edit:    onLater(func(p *harnesspb.Report) { p.Data = nil }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a part at another offset than asked",
		edit:    onLater(func(p *harnesspb.Report) { p.Offset = 0 }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a size that changes between parts",
		edit:    onLater(func(p *harnesspb.Report) { p.Size++ }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a digest that changes between parts",
		edit:    onLater(func(p *harnesspb.Report) { p.Sha256 = strings.Repeat("0", 64) }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a part that runs past the end",
		edit:    onFirst(func(p *harnesspb.Report) { p.Data = append(bytes.Clone(s.object), 0) }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "no report key",
		edit:    onFirst(func(p *harnesspb.Report) { p.CustomerWrappedReportDek = nil }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a digest that is not lowercase hex",
		edit:    func(_ *harnesspb.GetReportRequest, p *harnesspb.Report) { p.Sha256 = strings.ToUpper(p.GetSha256()) },
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name:    "a customer key fingerprint that is not hex",
		edit:    onFirst(func(p *harnesspb.Report) { p.CustomerKeySha256 = "sha256:" + keySHA }),
		wantErr: reportopen.ErrMalformedResponse,
	}, {
		name: "a digest the object does not match",
		edit: func(_ *harnesspb.GetReportRequest, p *harnesspb.Report) {
			p.Sha256 = hexSHA256([]byte("another object"))
		},
		wantErr: reportopen.ErrDigestMismatch,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeReports{object: s.object, wrapped: s.wrapped, keySHA: keySHA, page: 100, edit: tc.edit}
			got, err := reportopen.Fetch(t.Context(), client, testParent, testHunt)
			if !errors.Is(err, tc.wantErr) || got != nil {
				t.Errorf("Fetch: got (%v, %v), want %v", got, err, tc.wantErr)
			}
		})
	}

	t.Run("a server error keeps its status", func(t *testing.T) {
		client := &fakeReports{err: status.Error(codes.FailedPrecondition, "not released")}
		if _, err := reportopen.Fetch(t.Context(), client, testParent, testHunt); status.Code(err) != codes.FailedPrecondition {
			t.Errorf("Fetch: got %v, want FailedPrecondition", err)
		}
	})
}

func TestOpenRefuses(t *testing.T) {
	customer, other := keys(t)
	keySHA := fingerprint(t, customer)
	s := newSealedReport(t, customer)
	withByte := func(b []byte, i int) []byte {
		b = bytes.Clone(b)
		b[i] ^= 1
		return b
	}
	// Header offsets: format, chunk size and the binding's length.
	const formatAt, chunkSizeAt, bindingLenAt = 4, 12, 16
	withBytes := func(at int, v ...byte) []byte {
		b := bytes.Clone(s.object)
		copy(b[at:], v)
		return b
	}
	uint32BE := func(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }
	uint16BE := func(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }

	// A row's zero wrapped and key mean s.wrapped and customer.
	for _, tc := range []struct {
		name        string
		object      []byte
		wrapped     []byte
		key         *rsa.PrivateKey
		wantErr     error
		wantInError []string
	}{{
		name:    "a report key wrapped for another hunt",
		object:  s.object,
		wrapped: wrap(t, &customer.PublicKey, customerReportKeyTag, newHunt(t), s.dek),
		wantErr: reportopen.ErrForeignReportKey,
	}, {
		name:    "a report key with another purpose tag",
		object:  s.object,
		wrapped: wrap(t, &customer.PublicKey, "harness-report-dek-v1alpha1", s.hunt, s.dek),
		wantErr: reportopen.ErrForeignReportKey,
	}, {
		name:    "a report key wrapped to another key",
		object:  s.object,
		wrapped: wrap(t, &other.PublicKey, customerReportKeyTag, s.hunt, s.dek),
		wantErr: reportopen.ErrForeignReportKey,
	}, {
		name:    "an object sealed for another purpose",
		object:  seal(t, s.dek, "harness-mirror-v1alpha1", s.hunt, "report", s.zip),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "the run record",
		object:  seal(t, s.dek, runObjectTag, s.hunt, "record", s.zip),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "an object that is not sealed",
		object:  s.zip,
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "an object shorter than a header",
		object:  s.object[:10],
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a later sealed format",
		object:  withBytes(formatAt, 2),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a chunk size of zero",
		object:  withBytes(chunkSizeAt, uint32BE(0)...),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a chunk size past the largest",
		object:  withBytes(chunkSizeAt, uint32BE(aeadstream.MaxChunkSize+1)...),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a binding longer than the limit",
		object:  withBytes(bindingLenAt, uint16BE(2049)...),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a binding its fields do not fill",
		object:  withBytes(bindingLenAt, uint16BE(10)...),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a hunt UUID not in canonical form",
		object:  seal(t, s.dek, runObjectTag, strings.ToUpper(s.hunt), "report", s.zip),
		wrapped: wrap(t, &customer.PublicKey, customerReportKeyTag, strings.ToUpper(s.hunt), s.dek),
		wantErr: reportopen.ErrNotSealedReport,
	}, {
		name:    "a report key of another length",
		object:  s.object,
		wrapped: wrap(t, &customer.PublicKey, customerReportKeyTag, s.hunt, s.dek[:16]),
		wantErr: reportopen.ErrForeignReportKey,
	}, {
		name:    "an object sealed for another hunt under its key",
		object:  seal(t, s.dek, runObjectTag, newHunt(t), "report", s.zip),
		wantErr: reportopen.ErrForeignReportKey,
	}, {
		name:    "a tampered chunk",
		object:  withByte(s.object, len(s.object)-testChunkSize),
		wantErr: reportopen.ErrTampered,
	}, {
		name:    "a tampered header",
		object:  withByte(s.object, len("CGRS")+1),
		wantErr: reportopen.ErrTampered,
	}, {
		name:    "a truncated object",
		object:  s.object[:len(s.object)-10],
		wantErr: reportopen.ErrTampered,
	}, {
		name:    "an object sealed under another key",
		object:  seal(t, randomBytes(t, 32), runObjectTag, s.hunt, "report", s.zip),
		wantErr: reportopen.ErrTampered,
	}, {
		name:        "the wrong private key",
		object:      s.object,
		key:         other,
		wantErr:     reportopen.ErrKeyMismatch,
		wantInError: []string{keySHA, fingerprint(t, other)},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			key, wrapped := tc.key, tc.wrapped
			if key == nil {
				key = customer
			}
			if wrapped == nil {
				wrapped = s.wrapped
			}
			// The server checks only the digest, so each object is served
			// under its own.
			got, err := fetch(t, tc.object, wrapped, keySHA).Open(key)
			if !errors.Is(err, tc.wantErr) || got != nil {
				t.Errorf("Open: got (%v, %v), want %v", got, err, tc.wantErr)
			}
			for _, w := range tc.wantInError {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("Open: got %v, want it to name %s", err, w)
				}
			}
		})
	}

	// A plaintext that opens as a zip is never read as Markdown.
	t.Run("a plaintext that starts as a zip but is not a report zip", func(t *testing.T) {
		notZip := append([]byte("PK\x03\x04"), randomBytes(t, 100)...)
		got, err := fetch(t, seal(t, s.dek, runObjectTag, s.hunt, "report", notZip), s.wrapped, keySHA).Open(customer)
		if re, ok := errors.AsType[*report.Error](err); !ok || re.Reason != report.ReasonMalformed || got != nil {
			t.Errorf("Open: got (%v, %v), want a %s report.Error", got, err, report.ReasonMalformed)
		}
	})
}

// TestOpenLegacyReport opens reports sealed before the zip format: a bare
// report.md, delivered as it is unless it hides a zip.
func TestOpenLegacyReport(t *testing.T) {
	customer, _ := keys(t)
	keySHA := fingerprint(t, customer)
	s := newSealedReport(t, customer)
	// Longer than testChunkSize, so it spans several chunks.
	markdown := []byte("# Report\n\n" + strings.Repeat("Nothing found. ", 64) + hex.EncodeToString(randomBytes(t, 16)) + "\n")

	for _, tc := range []struct {
		name      string
		plaintext []byte
		want      *reportopen.Report
		wantErr   error
	}{{
		name:      "a report.md",
		plaintext: markdown,
		want:      &reportopen.Report{Markdown: markdown},
	}, {
		name:      "a report.md that names a zip's local header magic",
		plaintext: append(bytes.Clone(markdown), "PK\x03\x04"...),
		want:      &reportopen.Report{Markdown: append(bytes.Clone(markdown), "PK\x03\x04"...)},
	}, {
		name:      "a report zip behind a Markdown prefix",
		plaintext: append(bytes.Clone(markdown), s.zip...),
		wantErr:   reportopen.ErrHiddenZip,
	}, {
		name:      "a zip's end record alone",
		plaintext: append(bytes.Clone(markdown), "PK\x05\x06"...),
		wantErr:   reportopen.ErrHiddenZip,
	}, {
		name:      "an empty report",
		plaintext: []byte{},
		wantErr:   reportopen.ErrEmptyReport,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fetch(t, seal(t, s.dek, runObjectTag, s.hunt, "report", tc.plaintext), s.wrapped, keySHA).Open(customer)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Open: got %v, want %v", err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Open (-want, +got):\n%s", diff)
			}
		})
	}

	// A report.md is bounded by what the harness serves, not by the zip limit.
	// Sealed in testChunkSize chunks and compared by cmp's per-element
	// reflection, this report takes minutes under -race, so it uses the
	// harness's 1 MiB chunks and bytes.Equal.
	t.Run("a report.md larger than any report zip", func(t *testing.T) {
		big := bytes.Repeat([]byte("Nothing found.\n"), int(report.DefaultLimits().MaxZipBytes+1<<20)/15+1)
		object := sealChunked(t, 1<<20, s.dek, runObjectTag, s.hunt, "report", big)
		client := &fakeReports{object: object, wrapped: s.wrapped, keySHA: keySHA, page: 8 << 20}
		sealed, err := reportopen.Fetch(t.Context(), client, testParent, testHunt)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		got, err := sealed.Open(customer)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if diff := cmp.Diff(&reportopen.Report{Markdown: big}, got, cmp.Comparer(bytes.Equal)); diff != "" {
			t.Errorf("Open (-want, +got):\n%s", diff)
		}
	})
}

// TestOpenPackage opens a customer report package, a zip with no report.yaml.
func TestOpenPackage(t *testing.T) {
	customer, _ := keys(t)
	keySHA := fingerprint(t, customer)
	s := newSealedReport(t, customer)
	// A customer report package as the harness writes it.
	golden, err := os.ReadFile("../report/testdata/package.zip")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := report.ReadPackage(bytes.NewReader(golden), int64(len(golden)))
	if err != nil {
		t.Fatalf("report.ReadPackage of the golden zip: %v", err)
	}
	rezip := func(entries []report.Entry) []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		for _, e := range entries {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: e.Name, Method: zip.Deflate, Modified: time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatalf("CreateHeader: %v", err)
			}
			if _, err := w.Write(e.Data); err != nil {
				t.Fatalf("Write: %v", err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatalf("zip Close: %v", err)
		}
		return b.Bytes()
	}

	for _, tc := range []struct {
		name       string
		plaintext  []byte
		want       *reportopen.Report
		wantReason report.Reason
		wantEntry  string
	}{{
		name:      "the four files",
		plaintext: golden,
		want:      &reportopen.Report{Package: pkg},
	}, {
		name:       "three of the four files",
		plaintext:  rezip(pkg.Files()[:3]),
		wantReason: report.ReasonMissingEntry,
		wantEntry:  "cvss-proposals.md",
	}, {
		name:       "a report.md alone",
		plaintext:  rezip(pkg.Files()[:1]),
		wantReason: report.ReasonMissingEntry,
		wantEntry:  "findings-register.md",
	}, {
		name:       "a v1alpha1 report missing its report.yaml",
		plaintext:  rezip([]report.Entry{pkg.Files()[0], {Name: "findings/F-001/poc.sh", Data: []byte("true\n")}}),
		wantReason: report.ReasonUnexpectedEntry,
		wantEntry:  "findings/F-001/poc.sh",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fetch(t, seal(t, s.dek, runObjectTag, s.hunt, "report", tc.plaintext), s.wrapped, keySHA).Open(customer)
			if tc.wantReason != "" {
				if re, ok := errors.AsType[*report.Error](err); !ok || re.Reason != tc.wantReason || re.Entry != tc.wantEntry || got != nil {
					t.Errorf("Open: got (%v, %v), want a %s report.Error for %s", got, err, tc.wantReason, tc.wantEntry)
				}
				// Read's error and ReadPackage's name different entries, so the
				// message has to say that the zip matched neither format.
				if err == nil || !strings.Contains(err.Error(), "neither") {
					t.Errorf("Open: got %v, want it to say the zip is neither format", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Open (-want, +got):\n%s", diff)
			}
		})
	}
}

// TestOpenKeyInAnotherEncoding opens a report whose key the customer uploaded
// in a DER encoding Go parses but does not write: the server names that key
// by the hash of the bytes uploaded, which KeySHA256 does not reproduce.
func TestOpenKeyInAnotherEncoding(t *testing.T) {
	customer, _ := keys(t)
	// An RSAPublicKey with a field past the exponent, which x509 parses and
	// drops.
	inner, err := asn1.Marshal(struct {
		N     *big.Int
		E     int
		Extra int
	}{customer.N, customer.E, 1})
	if err != nil {
		t.Fatalf("asn1.Marshal: %v", err)
	}
	spki, err := asn1.Marshal(struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}{
		pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}, Parameters: asn1.NullRawValue},
		asn1.BitString{Bytes: inner, BitLength: 8 * len(inner)},
	})
	if err != nil {
		t.Fatalf("asn1.Marshal: %v", err)
	}
	uploaded := hexSHA256(spki)
	if uploaded == fingerprint(t, customer) {
		t.Fatal("the uploaded encoding hashes as KeySHA256 does; the test checks nothing")
	}
	s := newSealedReport(t, customer)
	archive, err := report.Read(bytes.NewReader(s.zip), int64(len(s.zip)))
	if err != nil {
		t.Fatalf("report.Read of the test zip: %v", err)
	}

	for _, tc := range []struct {
		name    string
		wrapped []byte
		want    *reportopen.Report
		wantErr error
	}{{
		name:    "the report key wrapped to it",
		wrapped: s.wrapped,
		want:    &reportopen.Report{Archive: archive},
	}, {
		name:    "a report key wrapped to it for another hunt",
		wrapped: wrap(t, &customer.PublicKey, customerReportKeyTag, newHunt(t), s.dek),
		wantErr: reportopen.ErrForeignReportKey,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fetch(t, s.object, tc.wrapped, uploaded).Open(customer)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Open: got %v, want %v", err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Open (-want, +got):\n%s", diff)
			}
		})
	}
}

func TestArgumentsRequired(t *testing.T) {
	client := &fakeReports{err: errors.New("GetReport called")}
	for _, tc := range []struct {
		name             string
		client           harnesspb.ReportsClient
		parentID, huntID string
	}{
		{name: "no client", parentID: testParent, huntID: testHunt},
		{name: "no parent", client: client, huntID: testHunt},
		{name: "no hunt", client: client, parentID: testParent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := reportopen.Fetch(t.Context(), tc.client, tc.parentID, tc.huntID)
			if err == nil || got != nil || strings.Contains(err.Error(), "GetReport called") {
				t.Errorf("Fetch: got (%v, %v), want an argument error before any call", got, err)
			}
		})
	}
	t.Run("no private key", func(t *testing.T) {
		customer, _ := keys(t)
		s := newSealedReport(t, customer)
		if got, err := fetch(t, s.object, s.wrapped, fingerprint(t, customer)).Open(nil); err == nil || got != nil {
			t.Errorf("Open(nil): got (%v, %v), want an error", got, err)
		}
	})
}

// downloadServer serves s for a hunt with no pinned key, in parts of page
// bytes.
func downloadServer(s sealedReport, page int) *fakeReports {
	return &fakeReports{object: s.object, page: page, dek: s.dek, hunt: s.hunt}
}

func TestDownload(t *testing.T) {
	customer, _ := keys(t)
	s := newSealedReport(t, customer)
	archive, err := report.Read(bytes.NewReader(s.zip), int64(len(s.zip)))
	if err != nil {
		t.Fatalf("report.Read of the test zip: %v", err)
	}
	want := &reportopen.Report{Archive: archive}

	for _, page := range []int{len(s.object), testChunkSize + 16} {
		t.Run(fmt.Sprintf("parts of %d bytes", page), func(t *testing.T) {
			client := downloadServer(s, page)
			got, err := reportopen.Download(t.Context(), client, testParent, testHunt)
			if err != nil {
				t.Fatalf("Download: %v", err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Download (-want, +got):\n%s", diff)
			}
			if n := len(client.downloadKeys); n != 1 {
				t.Errorf("download keys read: got %d, want 1", n)
			}
			if diff := cmp.Diff([]int64{0}, client.keyedOffsets); diff != "" {
				t.Errorf("offsets that sent a download key (-want, +got):\n%s", diff)
			}
		})
	}

	// A download cut off after its first part restarts with a new key, since
	// the first key went with the failed call.
	t.Run("a retry after an interrupted download", func(t *testing.T) {
		client := downloadServer(s, 100)
		interrupted := false
		client.edit = func(req *harnesspb.GetReportRequest, part *harnesspb.Report) {
			if req.GetOffset() > 0 && !interrupted {
				interrupted = true
				part.Offset = -1
			}
		}
		if _, err := reportopen.Download(t.Context(), client, testParent, testHunt); !errors.Is(err, reportopen.ErrMalformedResponse) {
			t.Fatalf("interrupted Download: got %v, want ErrMalformedResponse", err)
		}
		got, err := reportopen.Download(t.Context(), client, testParent, testHunt)
		if err != nil {
			t.Fatalf("retried Download: %v", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("retried Download (-want, +got):\n%s", diff)
		}
		if n := len(client.downloadKeys); n != 2 || bytes.Equal(client.downloadKeys[0], client.downloadKeys[1]) {
			t.Errorf("download keys: got %d, want 2 different keys", n)
		}
	})
}

func TestDownloadRefuses(t *testing.T) {
	customer, other := keys(t)
	s := newSealedReport(t, customer)
	otherSHA := fingerprint(t, other)

	for _, tc := range []struct {
		name string
		// edit changes the first part, which carries the report key.
		edit    func(*harnesspb.Report)
		wantErr error
	}{{
		// The report key is wrapped to the download key, so a decrypt would
		// succeed: only a check made before decrypting refuses it.
		name:    "a fingerprint that is not the download key's",
		edit:    func(p *harnesspb.Report) { p.CustomerKeySha256 = otherSHA },
		wantErr: reportopen.ErrKeyMismatch,
	}, {
		name: "a server that ignores the download key",
		edit: func(p *harnesspb.Report) {
			p.CustomerWrappedReportDek = s.wrapped
			p.CustomerKeySha256 = fingerprint(t, customer)
		},
		wantErr: reportopen.ErrKeyMismatch,
	}, {
		name:    "no fingerprint",
		edit:    func(p *harnesspb.Report) { p.CustomerKeySha256 = "" },
		wantErr: reportopen.ErrMalformedResponse,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			client := downloadServer(s, 100)
			client.edit = func(req *harnesspb.GetReportRequest, p *harnesspb.Report) {
				if req.GetOffset() == 0 {
					tc.edit(p)
				}
			}
			got, err := reportopen.Download(t.Context(), client, testParent, testHunt)
			if !errors.Is(err, tc.wantErr) || got != nil {
				t.Errorf("Download: got (%v, %v), want %v", got, err, tc.wantErr)
			}
			// The first part decides each refusal, so the rest is never read.
			if client.calls != 1 {
				t.Errorf("GetReport calls: got %d, want 1", client.calls)
			}
		})
	}

	t.Run("a hunt that pinned a key", func(t *testing.T) {
		client := &fakeReports{object: s.object, wrapped: s.wrapped, keySHA: fingerprint(t, customer), page: 100}
		got, err := reportopen.Download(t.Context(), client, testParent, testHunt)
		if status.Code(err) != codes.FailedPrecondition || got != nil {
			t.Errorf("Download: got (%v, %v), want FailedPrecondition", got, err)
		}
	})

	t.Run("arguments are checked before any call", func(t *testing.T) {
		client := &fakeReports{err: errors.New("GetReport called")}
		for _, args := range [][2]string{{"", testHunt}, {testParent, ""}} {
			got, err := reportopen.Download(t.Context(), client, args[0], args[1])
			if err == nil || got != nil || strings.Contains(err.Error(), "GetReport called") {
				t.Errorf("Download(%q, %q): got (%v, %v), want an argument error", args[0], args[1], got, err)
			}
		}
		if _, err := reportopen.Download(t.Context(), nil, testParent, testHunt); err == nil {
			t.Error("Download with no client: got nil error")
		}
	})
}
