/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1

// Repository is the git repository a session's workspace is materialized
// from (or, on the workspace arm, is a checkout of), whichever environment
// arm the session carries. Empty for a session with no arm, and for a
// workspace that is not a checkout of a github.com repository.
func Repository(s *Session) string {
	switch env := s.GetEnvironment().(type) {
	case *Session_Source:
		return env.Source.GetRepository()
	case *Session_InlineConfig:
		return env.InlineConfig.GetRepository()
	case *Session_Workspace:
		return env.Workspace.GetRepository()
	default:
		return ""
	}
}

// Revision is the commit a session opened (or will open) at, whichever
// environment arm it carries; empty until the caller or the first start
// resolves it. On the workspace arm it is the checkout's HEAD as the caller
// reported it, never resolved.
func Revision(s *Session) string {
	switch env := s.GetEnvironment().(type) {
	case *Session_Source:
		return env.Source.GetRevision()
	case *Session_InlineConfig:
		return env.InlineConfig.GetRevision()
	case *Session_Workspace:
		return env.Workspace.GetRevision()
	default:
		return ""
	}
}

// SetRevision records the commit a session opened at on whichever
// environment arm it carries. A session with no arm is left unchanged.
func SetRevision(s *Session, revision string) {
	switch env := s.GetEnvironment().(type) {
	case *Session_Source:
		env.Source.Revision = revision
	case *Session_InlineConfig:
		env.InlineConfig.Revision = revision
	case *Session_Workspace:
		env.Workspace.Revision = revision
	}
}

// Document is the caller-supplied environment document a session compiles
// from, on the arms that carry one (inline_config, workspace); nil on the
// source arm, whose document is the repository's own.
func Document(s *Session) []byte {
	switch env := s.GetEnvironment().(type) {
	case *Session_InlineConfig:
		return env.InlineConfig.GetDocument()
	case *Session_Workspace:
		return env.Workspace.GetDocument()
	default:
		return nil
	}
}

// DocumentProvenance is where a session's caller-supplied document came
// from, on the arms that carry one; PROVENANCE_UNSPECIFIED on the source arm.
func DocumentProvenance(s *Session) Provenance {
	switch env := s.GetEnvironment().(type) {
	case *Session_InlineConfig:
		return env.InlineConfig.GetProvenance()
	case *Session_Workspace:
		return env.Workspace.GetProvenance()
	default:
		return Provenance_PROVENANCE_UNSPECIFIED
	}
}

// EnvironmentArm names the environment arm a session carries ("source",
// "inline_config", "workspace"), or "" for none — the store's immutability
// check compares arms by this name.
func EnvironmentArm(s *Session) string {
	switch s.GetEnvironment().(type) {
	case *Session_Source:
		return "source"
	case *Session_InlineConfig:
		return "inline_config"
	case *Session_Workspace:
		return "workspace"
	default:
		return ""
	}
}
