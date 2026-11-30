/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package verdictv1alpha1_test

import (
	"fmt"

	verdictv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/verdict"
)

// ExampleVerdict demonstrates folded per-job results, including a job
// served from the action cache.
func ExampleVerdict() {
	v := &verdictv1alpha1.Verdict{
		Outcome: verdictv1alpha1.Outcome_OUTCOME_PASSED,
		Jobs: []*verdictv1alpha1.JobResult{{
			Name:    "go-test",
			Outcome: verdictv1alpha1.Outcome_OUTCOME_PASSED,
			Cached:  true,
		}},
	}
	fmt.Println(v.GetOutcome())
	fmt.Println(v.GetJobs()[0].GetName())
	// Output:
	// OUTCOME_PASSED
	// go-test
}

// ExampleFoldOutcome shows the shared run-level fold: FAILED outranks
// ERRORED, and a SKIPPED job folds like ERRORED without masking a
// failure.
func ExampleFoldOutcome() {
	outcome := verdictv1alpha1.FoldOutcome([]*verdictv1alpha1.JobResult{
		{Name: "unit", Outcome: verdictv1alpha1.Outcome_OUTCOME_FAILED},
		{Name: "lint", Outcome: verdictv1alpha1.Outcome_OUTCOME_ERRORED},
		{Name: "docs", Outcome: verdictv1alpha1.Outcome_OUTCOME_DEPENDENCY_FAILED},
	})
	fmt.Println(outcome)
	// Output: OUTCOME_FAILED
}
