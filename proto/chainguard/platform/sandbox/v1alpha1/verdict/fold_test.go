/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package verdictv1alpha1

import "testing"

func TestFoldOutcome(t *testing.T) {
	for _, tc := range []struct {
		name     string
		outcomes []Outcome
		want     Outcome
	}{
		{name: "empty", want: Outcome_OUTCOME_PASSED},
		{name: "all passed", outcomes: []Outcome{Outcome_OUTCOME_PASSED, Outcome_OUTCOME_PASSED}, want: Outcome_OUTCOME_PASSED},
		{name: "failed beats errored", outcomes: []Outcome{Outcome_OUTCOME_ERRORED, Outcome_OUTCOME_FAILED}, want: Outcome_OUTCOME_FAILED},
		{name: "failed beats errored either order", outcomes: []Outcome{Outcome_OUTCOME_FAILED, Outcome_OUTCOME_ERRORED}, want: Outcome_OUTCOME_FAILED},
		{name: "errored alone", outcomes: []Outcome{Outcome_OUTCOME_PASSED, Outcome_OUTCOME_ERRORED}, want: Outcome_OUTCOME_ERRORED},
		{name: "skipped folds like errored", outcomes: []Outcome{Outcome_OUTCOME_PASSED, Outcome_OUTCOME_DEPENDENCY_FAILED}, want: Outcome_OUTCOME_ERRORED},
		{name: "not_instantiated is green", outcomes: []Outcome{Outcome_OUTCOME_PASSED, Outcome_OUTCOME_NOT_INSTANTIATED}, want: Outcome_OUTCOME_PASSED},
		{name: "not_instantiated alone is green", outcomes: []Outcome{Outcome_OUTCOME_NOT_INSTANTIATED}, want: Outcome_OUTCOME_PASSED},
		{name: "not_instantiated does not mask failure", outcomes: []Outcome{Outcome_OUTCOME_NOT_INSTANTIATED, Outcome_OUTCOME_FAILED}, want: Outcome_OUTCOME_FAILED},
		{name: "skipped does not mask failure", outcomes: []Outcome{Outcome_OUTCOME_FAILED, Outcome_OUTCOME_DEPENDENCY_FAILED}, want: Outcome_OUTCOME_FAILED},
		{name: "unspecified fails closed", outcomes: []Outcome{Outcome_OUTCOME_PASSED, Outcome_OUTCOME_UNSPECIFIED}, want: Outcome_OUTCOME_ERRORED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jobs := make([]*JobResult, 0, len(tc.outcomes))
			for _, o := range tc.outcomes {
				jobs = append(jobs, &JobResult{Outcome: o})
			}
			if got := FoldOutcome(jobs); got != tc.want {
				t.Errorf("FoldOutcome: got = %v, want = %v", got, tc.want)
			}
		})
	}
}

// TestFoldOutcomeSkipsAdvisory pins that an advisory job never decides the
// run: failed, errored, or skipped, the blocking jobs alone fold.
func TestFoldOutcomeSkipsAdvisory(t *testing.T) {
	for _, outcome := range []Outcome{
		Outcome_OUTCOME_FAILED,
		Outcome_OUTCOME_ERRORED,
		Outcome_OUTCOME_DEPENDENCY_FAILED,
		Outcome_OUTCOME_UNSPECIFIED,
	} {
		t.Run(outcome.String(), func(t *testing.T) {
			jobs := []*JobResult{
				{Name: "build", Outcome: Outcome_OUTCOME_PASSED},
				{Name: "lint", Outcome: outcome, Advisory: true},
			}
			if got := FoldOutcome(jobs); got != Outcome_OUTCOME_PASSED {
				t.Errorf("FoldOutcome: got = %v, want = PASSED", got)
			}
			jobs[0].Outcome = Outcome_OUTCOME_FAILED
			if got := FoldOutcome(jobs); got != Outcome_OUTCOME_FAILED {
				t.Errorf("FoldOutcome with a failed blocking job: got = %v, want = FAILED", got)
			}
		})
	}
}
