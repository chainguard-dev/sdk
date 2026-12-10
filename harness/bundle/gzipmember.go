/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package bundle

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"
)

// A gzip member's header can carry optional fields (FEXTRA, FNAME, FCOMMENT,
// RFC 1952 §2.3.1) that a decoder reads past without decoding, and a gzip file
// can hold several members, which a multistream decoder joins and a
// single-member one stops before. Bytes in either place never reach the tar,
// so no entry declares them and tree_sha256 does not cover them: the channel
// zstdframe.go closes for zstd. A bundle is one member that sets no flags,
// with nothing after it.
//
// RFC 1952 also has a decoder refuse the reserved flag bits, which
// compress/gzip does not check. Refusing every flag covers them.

// gzipMagic opens every gzip member.
var gzipMagic = [2]byte{0x1f, 0x8b}

// gzipFlagOffset is FLG's offset in the member header, after ID1, ID2 and CM.
const gzipFlagOffset = 3

// gzipMember decodes exactly one member and refuses any byte after it.
type gzipMember struct {
	src *bufio.Reader
	zr  *gzip.Reader
	err *Error
}

func newGzipMember(src io.Reader) (*gzipMember, error) {
	// compress/gzip reads straight from an io.ByteReader rather than through a
	// buffer of its own, so whatever is left in br once the member ends is
	// exactly what follows it.
	br := bufio.NewReader(src)
	hdr, err := br.Peek(gzipFlagOffset + 1)
	if err != nil {
		return nil, wrapRead(err, "", "reading gzip header")
	}
	if flg := hdr[gzipFlagOffset]; flg != 0 {
		return nil, rejectf(ReasonMalformed, "", "gzip header sets flags %#02x: a bundle's member sets none, so it carries no optional fields", flg)
	}
	zr, err := gzip.NewReader(br)
	if err != nil {
		return nil, wrapRead(err, "", "reading gzip header")
	}
	zr.Multistream(false)
	return &gzipMember{src: br, zr: zr}, nil
}

func (g *gzipMember) Read(p []byte) (int, error) {
	if g.err != nil {
		return 0, g.err
	}
	n, err := g.zr.Read(p)
	if !errors.Is(err, io.EOF) {
		return n, err
	}
	// The member has ended and its CRC-32 and ISIZE matched.
	switch _, err := g.src.ReadByte(); {
	case err == nil:
		g.err = rejectf(ReasonMalformed, "", "data after the bundle's gzip member: a bundle is one member, and bytes outside it are never decoded")
		return 0, g.err
	case !errors.Is(err, io.EOF):
		return n, err
	}
	return n, io.EOF
}

func (g *gzipMember) Close() error { return g.zr.Close() }
