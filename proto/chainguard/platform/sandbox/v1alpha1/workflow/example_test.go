/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowv1alpha1_test

import (
	"cmp"
	"fmt"

	workflowv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflow"
)

// ExampleWorkflow demonstrates a two-job DAG: test runs after build (the
// implicit gate: every need succeeded), gated by a `when` change gate and
// fanned out into literal foreach instance entries — each its own gate plus
// the variables and working directory the command receives.
func ExampleWorkflow() {
	wf := &workflowv1alpha1.Workflow{
		Name: "go-checks",
		Jobs: map[string]*workflowv1alpha1.Job{
			"build": {
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"go", "build", "./..."}}},
			},
			"test": {
				Needs: []string{"build"},
				When:  &workflowv1alpha1.When{Changed: []string{"**/*.go"}},
				Foreach: &workflowv1alpha1.Foreach{Entries: []*workflowv1alpha1.Foreach_Instance{
					{Name: "api", When: &workflowv1alpha1.When{Changed: []string{"api/**"}}, Vars: map[string]string{"DIRS": "./api"}},
					{Name: "cli", When: &workflowv1alpha1.When{Changed: []string{"cli/**"}}, Workdir: "cli"},
				}},
				Parallelism: 2,
				Steps:       []*workflowv1alpha1.Step{{Cmd: []string{"go", "test", "./..."}}},
			},
		},
	}
	test := wf.GetJobs()["test"]
	fmt.Println(test.GetWhen().GetChanged()[0])
	for _, e := range test.GetForeach().GetEntries() {
		fmt.Println(e.GetName(), cmp.Or(e.GetVars()["DIRS"], e.GetWorkdir()))
	}
	// Output:
	// **/*.go
	// api ./api
	// cli cli
}

// ExampleJob_resources demonstrates resource classes: names from the org's
// machine-pool menu, a file-level default on the workflow overridden by a
// job that picks its own. Shapes are never authored in the workflow.
func ExampleJob_resources() {
	wf := &workflowv1alpha1.Workflow{
		Resources: "small",
		Jobs: map[string]*workflowv1alpha1.Job{
			"go-test": {
				Resources: "large",
				Steps:     []*workflowv1alpha1.Step{{Cmd: []string{"go", "test", "./..."}}},
			},
			"go-vet": {
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"go", "vet", "./..."}}},
			},
		},
	}
	for _, name := range []string{"go-test", "go-vet"} {
		fmt.Println(name, cmp.Or(wf.GetJobs()[name].GetResources(), wf.GetResources()))
	}
	// Output:
	// go-test large
	// go-vet small
}

// ExampleJobInput demonstrates a git checkout: a repo at a ref, scoped by paths
// so the fetch (and hence the cache) covers only one subtree. Inputs mount
// additional trees only — the change under test is ambient.
func ExampleJobInput() {
	in := &workflowv1alpha1.JobInput{
		Source: &workflowv1alpha1.JobInput_Git{Git: &workflowv1alpha1.Git{
			Repo:  "https://github.com/chainguard-dev/mono",
			Ref:   "main",
			Paths: []string{"ai-cicd/actions/github"},
		}},
	}
	fmt.Println(in.GetGit().GetRepo())
	// Output:
	// https://github.com/chainguard-dev/mono
}

// ExampleContentDigest shows a workflow document's content address: a pure
// function of the document, identical no matter who computes it.
func ExampleContentDigest() {
	wf := &workflowv1alpha1.Workflow{
		Name: "ci",
		Jobs: map[string]*workflowv1alpha1.Job{
			"build": {Steps: []*workflowv1alpha1.Step{{Cmd: []string{"sh", "-c", "go build ./..."}}}},
		},
	}
	a, err := workflowv1alpha1.ContentDigest(wf)
	if err != nil {
		fmt.Println("digest:", err)
		return
	}
	b, err := workflowv1alpha1.ContentDigest(wf)
	if err != nil {
		fmt.Println("digest:", err)
		return
	}
	fmt.Println("hash length:", len(a.GetHash()))
	fmt.Println("deterministic:", a.GetHash() == b.GetHash() && a.GetSizeBytes() == b.GetSizeBytes())

	// Output:
	// hash length: 64
	// deterministic: true
}
