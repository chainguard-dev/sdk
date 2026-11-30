/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1_test

import (
	"fmt"

	sessionv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/session"
)

// ExampleRepository shows the arm-agnostic accessors: a caller reading a
// session's repository or revision does not switch on the arm.
func ExampleRepository() {
	source := &sessionv1alpha1.Session{Environment: &sessionv1alpha1.Session_Source{Source: &sessionv1alpha1.Source{
		Repository: "https://github.com/acme/parser",
	}}}
	inline := &sessionv1alpha1.Session{Environment: &sessionv1alpha1.Session_InlineConfig{InlineConfig: &sessionv1alpha1.InlineConfig{
		Repository: "https://github.com/acme/parser",
		Document:   []byte("version: 1\nenvironment: {packages: [go-1.26]}\nchecks: {develop: {}}\n"),
		Provenance: sessionv1alpha1.Provenance_AUTHORED,
	}}}
	workspace := &sessionv1alpha1.Session{Environment: &sessionv1alpha1.Session_Workspace{Workspace: &sessionv1alpha1.Workspace{
		Label:      "/home/dev/src/parser",
		Repository: "https://github.com/acme/parser",
		Document:   []byte("version: 1\nenvironment: {packages: [go-1.26]}\nchecks: {develop: {}}\n"),
		Provenance: sessionv1alpha1.Provenance_SYNTHESIZED,
	}}}
	for _, s := range []*sessionv1alpha1.Session{source, inline, workspace} {
		sessionv1alpha1.SetRevision(s, "c3a0db6ed4112b32c3e432090d6f596694274256")
		fmt.Println(sessionv1alpha1.EnvironmentArm(s), sessionv1alpha1.Repository(s), sessionv1alpha1.Revision(s)[:7])
	}
	// Output:
	// source https://github.com/acme/parser c3a0db6
	// inline_config https://github.com/acme/parser c3a0db6
	// workspace https://github.com/acme/parser c3a0db6
}

// ExampleDocument shows the accessors for a caller-supplied document: the
// arms that carry one answer with it and its provenance, the source arm —
// whose document is the repository's own — with neither.
func ExampleDocument() {
	source := &sessionv1alpha1.Session{Environment: &sessionv1alpha1.Session_Source{Source: &sessionv1alpha1.Source{
		Repository: "https://github.com/acme/parser",
	}}}
	workspace := &sessionv1alpha1.Session{Environment: &sessionv1alpha1.Session_Workspace{Workspace: &sessionv1alpha1.Workspace{
		Label:      "/home/dev/src/parser",
		Document:   []byte("version: 1\nenvironment: {}\nchecks: {develop: {}}\n"),
		Provenance: sessionv1alpha1.Provenance_AUTHORED,
	}}}
	for _, s := range []*sessionv1alpha1.Session{source, workspace} {
		fmt.Printf("%s: %d bytes, %s\n", sessionv1alpha1.EnvironmentArm(s), len(sessionv1alpha1.Document(s)), sessionv1alpha1.DocumentProvenance(s))
	}
	// Output:
	// source: 0 bytes, PROVENANCE_UNSPECIFIED
	// workspace: 49 bytes, AUTHORED
}
