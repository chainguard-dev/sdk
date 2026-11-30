/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowv1alpha1

// PolicyOf reads both current and legacy plans and results. An explicit
// policy takes precedence over the legacy advisory field.
func PolicyOf(job interface {
	GetPolicy() CheckPolicy
	GetAdvisory() bool
}) CheckPolicy {
	if p := job.GetPolicy(); p != CheckPolicy_CHECK_POLICY_UNSPECIFIED {
		return p
	}
	if job.GetAdvisory() {
		return CheckPolicy_CHECK_POLICY_ADVISORY
	}
	return CheckPolicy_CHECK_POLICY_BLOCKING
}

// Blocks fails closed for unrecognized policies.
func (p CheckPolicy) Blocks() bool {
	return p != CheckPolicy_CHECK_POLICY_ADVISORY && p != CheckPolicy_CHECK_POLICY_NEUTRAL
}

// Label is the policy's YAML spelling.
func (p CheckPolicy) Label() string {
	switch p {
	case CheckPolicy_CHECK_POLICY_UNSPECIFIED, CheckPolicy_CHECK_POLICY_BLOCKING:
		return "blocking"
	case CheckPolicy_CHECK_POLICY_ADVISORY:
		return "advisory"
	case CheckPolicy_CHECK_POLICY_NEUTRAL:
		return "neutral"
	default:
		return p.String()
	}
}
