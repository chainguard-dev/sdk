/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1_test

import (
	"errors"
	"fmt"
	"testing"

	sessionv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRefused(t *testing.T) {
	unavailable := status.Error(codes.Unavailable, "this organization's entitlement cannot be read right now; retry shortly")
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "marked unavailable", err: sessionv1alpha1.Refused(unavailable), want: true},
		{name: "marked and wrapped", err: fmt.Errorf("exec: %w", sessionv1alpha1.Refused(unavailable)), want: true},
		{name: "bare unavailable", err: unavailable},
		{name: "other code is not marked", err: sessionv1alpha1.Refused(status.Error(codes.PermissionDenied, "permission denied"))},
		{name: "not a status", err: sessionv1alpha1.Refused(errors.New("boom"))},
		{name: "nil", err: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionv1alpha1.IsRefused(tc.err); got != tc.want {
				t.Errorf("IsRefused(%v): got = %t, want = %t", tc.err, got, tc.want)
			}
		})
	}
	if got := status.Code(sessionv1alpha1.Refused(unavailable)); got != codes.Unavailable {
		t.Errorf("Refused code: got = %s, want = Unavailable", got)
	}
}

func TestNotRun(t *testing.T) {
	precondition := status.Error(codes.FailedPrecondition, `"s" did not start running within 5m0s: it is parked; resuming`)
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "marked failed precondition", err: sessionv1alpha1.NotRun(precondition), want: true},
		{name: "marked and wrapped", err: fmt.Errorf("exec: %w", sessionv1alpha1.NotRun(precondition)), want: true},
		{name: "bare failed precondition", err: precondition},
		{name: "other code is not marked", err: sessionv1alpha1.NotRun(status.Error(codes.NotFound, "not found"))},
		{name: "refused is not not-run", err: sessionv1alpha1.Refused(status.Error(codes.Unavailable, "retry shortly"))},
		{name: "not a status", err: sessionv1alpha1.NotRun(errors.New("boom"))},
		{name: "nil", err: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionv1alpha1.IsNotRun(tc.err); got != tc.want {
				t.Errorf("IsNotRun(%v): got = %t, want = %t", tc.err, got, tc.want)
			}
			if sessionv1alpha1.IsRefused(tc.err) && tc.want {
				t.Errorf("IsRefused(%v): got = true, want = false: a not-run refusal is not retried", tc.err)
			}
		})
	}
}
