/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowrunv1alpha1_test

import (
	"fmt"

	workflowrunv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflowrun"
)

// ExampleWorkflowRun demonstrates the lifecycle fields of a WorkflowRun:
// the phase transitions from QUEUED through RUNNING to DONE, and the
// source context labels the change under test without becoming part of
// the signed verdict.
func ExampleWorkflowRun() {
	run := &workflowrunv1alpha1.WorkflowRun{
		Name:  "instances/my-instance/workflowRuns/abc123",
		Phase: workflowrunv1alpha1.Phase_RUNNING,
		SourceContext: &workflowrunv1alpha1.SourceContext{
			Repository: "https://github.com/chainguard-dev/mono",
			Revision:   "deadbeef",
		},
	}
	fmt.Println(run.GetName())
	fmt.Println(run.GetPhase())
	fmt.Println(run.GetSourceContext().GetRepository())
	// Output:
	// instances/my-instance/workflowRuns/abc123
	// RUNNING
	// https://github.com/chainguard-dev/mono
}

// ExamplePhase demonstrates the Phase enum values that describe the
// lifecycle position of a WorkflowRun, JobRun, or StepRun.
func ExamplePhase() {
	phases := []workflowrunv1alpha1.Phase{
		workflowrunv1alpha1.Phase_QUEUED,
		workflowrunv1alpha1.Phase_RUNNING,
		workflowrunv1alpha1.Phase_DONE,
	}
	for _, p := range phases {
		fmt.Println(p)
	}
	// Output:
	// QUEUED
	// RUNNING
	// DONE
}
