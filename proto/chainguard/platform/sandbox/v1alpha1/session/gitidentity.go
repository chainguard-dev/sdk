/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxGitIdentityLen bounds each of a GitIdentity's values, in bytes.
const MaxGitIdentityLen = 256

// ValidateGitIdentity checks a create request's git_identity. Nil is valid:
// the field is optional. Each value comes from the caller's laptop and ends
// up in the guest's git config and in every commit made there, so a newline
// (which would let a value write a second config entry or a second commit
// header), any other control character, and the `<` and `>` that delimit
// the email in a commit's ident line are refused.
func ValidateGitIdentity(id *GitIdentity) error {
	if id == nil {
		return nil
	}
	if err := validateGitIdentityValue(id.GetName()); err != nil {
		return fmt.Errorf("name: %w", err)
	}
	if err := validateGitIdentityValue(id.GetEmail()); err != nil {
		return fmt.Errorf("email: %w", err)
	}
	return nil
}

// RecordedGitIdentity is the git_identity a session records for a create
// carrying id, which ValidateGitIdentity has accepted: nil when neither value
// is set, so a record never carries an empty one, else a copy of id.
func RecordedGitIdentity(id *GitIdentity) *GitIdentity {
	if id.GetName() == "" && id.GetEmail() == "" {
		return nil
	}
	return &GitIdentity{Name: id.GetName(), Email: id.GetEmail()}
}

func validateGitIdentityValue(v string) error {
	switch {
	case len(v) > MaxGitIdentityLen:
		return fmt.Errorf("%d bytes is over the limit of %d", len(v), MaxGitIdentityLen)
	case !utf8.ValidString(v):
		return fmt.Errorf("not valid UTF-8")
	case strings.ContainsFunc(v, unicode.IsControl):
		return fmt.Errorf("contains a control character")
	case strings.ContainsAny(v, "<>"):
		return fmt.Errorf("contains '<' or '>'")
	}
	return nil
}
