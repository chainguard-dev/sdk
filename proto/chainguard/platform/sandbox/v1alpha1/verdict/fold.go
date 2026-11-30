/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package verdictv1alpha1

import workflowv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflow"

// FoldOutcome folds per-job outcomes into the run-level [Verdict.Outcome]:
// PASSED only if every blocking job passed — where NOT_INSTANTIATED counts as passed,
// the explicit zero-instance green the schema commits to; otherwise FAILED
// when any job failed, else ERRORED. FAILED outranks ERRORED — a run with
// both a failed and an errored job is FAILED, so downstream policy sees the
// definite rejection rather than the retryable ambiguity. A DEPENDENCY_FAILED job
// folds like ERRORED (it always has a failed or errored dependency, so it
// can never decide the fold alone), and so does any unrecognized outcome,
// fail-closed.
//
// Advisory and neutral jobs are skipped. Their recorded outcomes remain
// unchanged. The planner retains a base check's blocking policy until merge.
//
// CANCELLED does not appear here: a cancelled run mints no verdict, so the
// outcome is set on the run directly and no JobResult carries it. A producer
// that fed one in anyway would fold to ERRORED through the same fail-closed
// default.
//
// This is the one fold every verdict producer must share: two executors
// folding the same per-job outcomes differently would flip a verdict's
// retry-vs-reject disposition depending on which executor ran the workflow.
func FoldOutcome(jobs []*JobResult) Outcome {
	outcome := Outcome_OUTCOME_PASSED
	for _, j := range jobs {
		if !workflowv1alpha1.PolicyOf(j).Blocks() {
			continue
		}
		switch j.GetOutcome() {
		case Outcome_OUTCOME_PASSED, Outcome_OUTCOME_NOT_INSTANTIATED:
		case Outcome_OUTCOME_FAILED:
			outcome = Outcome_OUTCOME_FAILED
		default:
			if outcome != Outcome_OUTCOME_FAILED {
				outcome = Outcome_OUTCOME_ERRORED
			}
		}
	}
	return outcome
}
