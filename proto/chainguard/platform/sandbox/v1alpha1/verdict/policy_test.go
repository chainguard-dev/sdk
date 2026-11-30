/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package verdictv1alpha1

import (
	"testing"

	workflowv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflow"
)

func TestPolicyFoldCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		policy   workflowv1alpha1.CheckPolicy
		advisory bool
		want     Outcome
	}{
		{name: "legacy blocking", want: Outcome_OUTCOME_FAILED},
		{name: "legacy advisory", advisory: true, want: Outcome_OUTCOME_PASSED},
		{name: "blocking overrides legacy", policy: workflowv1alpha1.CheckPolicy_CHECK_POLICY_BLOCKING, advisory: true, want: Outcome_OUTCOME_FAILED},
		{name: "advisory without legacy", policy: workflowv1alpha1.CheckPolicy_CHECK_POLICY_ADVISORY, want: Outcome_OUTCOME_PASSED},
		{name: "neutral without legacy", policy: workflowv1alpha1.CheckPolicy_CHECK_POLICY_NEUTRAL, want: Outcome_OUTCOME_PASSED},
		{name: "unknown fails closed", policy: 999, advisory: true, want: Outcome_OUTCOME_FAILED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jobs := []*JobResult{{Policy: tc.policy, Advisory: tc.advisory, Outcome: Outcome_OUTCOME_FAILED}}
			if got := FoldOutcome(jobs); got != tc.want {
				t.Errorf("FoldOutcome: got = %s, want = %s", got, tc.want)
			}
		})
	}
}
