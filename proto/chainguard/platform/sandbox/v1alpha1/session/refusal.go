/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1

import (
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The ErrorInfo reasons, in refusalDomain, that mark a call as one that ran
// nothing: refusedReason a transient refusal made before any of its handler
// ran (Refused), notRunReason an Exec refused before its command reached the
// guest (NotRun).
const (
	refusedReason = "REFUSED_BEFORE_HANDLER"
	notRunReason  = "EXEC_NOT_RUN"
	refusalDomain = "sandbox.chainguard.dev"
)

// Refused marks err, an Unavailable status the server's admission returned
// before the call's handler ran (an entitlement that could not be read), as
// one that ran nothing: the caller may make the call again. Any other error
// is returned as it is.
func Refused(err error) error {
	return mark(err, codes.Unavailable, refusedReason)
}

// IsRefused reports whether err is a status Refused marked: the call ran
// nothing, so making it again cannot run anything twice. Unlike a bare
// Unavailable, which the Exec handler also returns for a command whose
// outcome is unknown.
func IsRefused(err error) bool {
	return marked(err, refusedReason)
}

// NotRun marks err, a FailedPrecondition status the Exec handler returned
// before the command reached the guest (a session that did not resume in
// time, one in a phase that runs nothing), as one that ran nothing. Unlike
// Refused it says nothing about trying again: the condition may last. Any
// other error is returned as it is.
func NotRun(err error) error {
	return mark(err, codes.FailedPrecondition, notRunReason)
}

// IsNotRun reports whether err is a status NotRun marked: the command never
// ran. Unlike a bare FailedPrecondition, which the Exec handler also returns
// for a command that started and whose outcome is unknown.
func IsNotRun(err error) bool {
	return marked(err, notRunReason)
}

// mark adds the ErrorInfo reason to err if it is a status with code.
func mark(err error, code codes.Code, reason string) error {
	st, ok := status.FromError(err)
	if !ok || st.Code() != code {
		return err
	}
	withInfo, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: refusalDomain})
	if derr != nil {
		return err
	}
	return withInfo.Err()
}

// marked reports whether err is a status carrying the ErrorInfo reason.
func marked(err error, reason string) bool {
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == reason && info.GetDomain() == refusalDomain {
			return true
		}
	}
	return false
}
