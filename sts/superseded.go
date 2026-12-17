/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sts

import (
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"chainguard.dev/sdk/auth/token"
)

const (
	// supersededErrorDomain and supersededErrorReason identify the
	// google.rpc.ErrorInfo the issuer attaches when it refuses a refresh token
	// it has already superseded. They are the issuer's wire contract; its own
	// constants live in a package outside this module.
	supersededErrorDomain = "oidc.chainguard.dev"
	supersededErrorReason = "REFRESH_TOKEN_SUPERSEDED"

	// familyRevokedErrorReason and unknownKeyErrorReason, in the same domain,
	// are the issuer's INVALID_ARGUMENT refusals of a token it will never
	// accept again: a replay, which revoked the token's family, and a token
	// whose key it does not hold, such as any member of a revoked family.
	familyRevokedErrorReason = "REFRESH_TOKEN_FAMILY_REVOKED"
	unknownKeyErrorReason    = "REFRESH_TOKEN_UNKNOWN_KEY"
)

// AsSupersededRefreshToken marks err as token.ErrPresentedTokenSuperseded when
// the issuer refused the presented refresh token because it had already been
// superseded, as token.ErrPresentedTokenRevoked when the issuer refused it for
// good (its family revoked, or its key unknown), and returns err unchanged
// otherwise. A nil error stays nil.
//
// A revoked token is discarded for a different reason than a superseded one:
// there is no replay left to prevent, but a kept token is presented and
// refused on every later run, and a client with no terminal never gets past it
// to a new login.
//
// Every caller that runs an Exchanger's Refresh inside token.Refresh should
// pass the exchange error through this, so that token.Refresh discards the
// refused token instead of leaving it to be presented again: the next
// presentation lands outside the issuer's grace window, which is replay, and
// the issuer revokes the family. The cache is shared between chainguard
// clients, so one that keeps a refused token hands the replay to the others.
//
// It lives here rather than in auth/token because recognizing the refusal
// means reading gRPC status details, which that package deliberately does not
// do, and it is exported rather than per-caller because the classification has
// to agree everywhere -- the reason is a wire contract, not a local choice.
//
// The reason is matched, not the status code. UNAUTHENTICATED is what every
// rejected token comes back as, and NotFound is what a scoped exchange returns
// when it resolves to no capabilities -- there the presented token is still the
// live head, so discarding on the code would destroy a working session.
func AsSupersededRefreshToken(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	for _, d := range st.Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok || info.GetDomain() != supersededErrorDomain {
			continue
		}
		switch {
		case st.Code() == codes.Unauthenticated && info.GetReason() == supersededErrorReason:
			return fmt.Errorf("%w: %w", token.ErrPresentedTokenSuperseded, err)
		case st.Code() == codes.InvalidArgument &&
			(info.GetReason() == familyRevokedErrorReason || info.GetReason() == unknownKeyErrorReason):
			return fmt.Errorf("%w: %w", token.ErrPresentedTokenRevoked, err)
		}
	}
	return err
}
