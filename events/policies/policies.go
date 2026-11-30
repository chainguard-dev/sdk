/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package policies

// CheckResult describes the outcome of a single policy evaluation.
type CheckResult struct {
	// PolicyID is the UIDP of the policy that was evaluated.
	PolicyID string `json:"policy_id"`
	// PolicyName is the human-readable name of the policy.
	PolicyName string `json:"policy_name"`
	// Mode is the policy binding mode ("POLICY_MODE_ENFORCED" or "POLICY_MODE_DRY_RUN").
	Mode string `json:"mode"`
	// Result is the evaluation outcome ("RESULT_ALLOWED", "RESULT_DENIED", or "RESULT_ERROR").
	Result string `json:"result"`
	// Reasons carries the per-denial strings a policy's `reasons` rule
	// emitted, in the order the policy declared them. Empty on ALLOW,
	// on RESULT_ERROR, and on policies that don't declare a `reasons`
	// rule.
	Reasons []string `json:"reasons,omitempty"`
}
