/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1_test

import (
	"strings"
	"testing"

	sessionv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/session"
)

func TestValidateGitIdentity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      *sessionv1alpha1.GitIdentity
		wantErr string
	}{
		{name: "unset", id: nil},
		{name: "both", id: &sessionv1alpha1.GitIdentity{Name: "Dan Lorenc", Email: "dlorenc@chainguard.dev"}},
		{name: "name only", id: &sessionv1alpha1.GitIdentity{Name: "Dan Lorenc"}},
		{name: "unicode name", id: &sessionv1alpha1.GitIdentity{Name: "Zoë Ångström 李"}},
		{name: "shell metacharacters", id: &sessionv1alpha1.GitIdentity{Name: `$(touch /pwned) "; rm -rf / #'` + "`id`", Email: "a;b|c&d@example.com"}},
		{name: "at the limit", id: &sessionv1alpha1.GitIdentity{Name: strings.Repeat("a", sessionv1alpha1.MaxGitIdentityLen)}},
		{name: "over the limit", id: &sessionv1alpha1.GitIdentity{Name: strings.Repeat("a", sessionv1alpha1.MaxGitIdentityLen+1)}, wantErr: "name: 257 bytes"},
		{name: "newline in name", id: &sessionv1alpha1.GitIdentity{Name: "Dan\n[core]\n\tsshCommand = evil"}, wantErr: "name: contains a control character"},
		{name: "carriage return in email", id: &sessionv1alpha1.GitIdentity{Email: "a@b\r"}, wantErr: "email: contains a control character"},
		{name: "NUL", id: &sessionv1alpha1.GitIdentity{Name: "a\x00b"}, wantErr: "control character"},
		{name: "tab", id: &sessionv1alpha1.GitIdentity{Name: "a\tb"}, wantErr: "control character"},
		{name: "C1 control", id: &sessionv1alpha1.GitIdentity{Name: "a\u009bb"}, wantErr: "control character"},
		{name: "angle bracket", id: &sessionv1alpha1.GitIdentity{Email: "a@b> evil <c@d"}, wantErr: "email: contains '<' or '>'"},
		{name: "invalid UTF-8", id: &sessionv1alpha1.GitIdentity{Name: "a\xffb"}, wantErr: "not valid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := sessionv1alpha1.ValidateGitIdentity(tc.id)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("ValidateGitIdentity: got = %v, want = nil", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("ValidateGitIdentity: got = %v, want an error containing %q", err, tc.wantErr)
			}
		})
	}
}
