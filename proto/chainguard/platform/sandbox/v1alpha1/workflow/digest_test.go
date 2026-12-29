/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowv1alpha1_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	digestv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/digest"
	workflowv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflow"
)

// TestContentDigestGolden pins the content address of a fixed document —
// deliberately map-heavy, since map-key ordering is the part of
// deterministic marshaling protobuf-go documents as an implementation
// detail. Digests are durable identities (GCS object keys,
// Run.workflow_digest values), so an encoding change is an identity break
// for every already-issued digest. If a protobuf-go upgrade fails this
// test, do not just re-golden it: decide how deployed digests migrate
// first (see the ContentDigest doc comment).
func TestContentDigestGolden(t *testing.T) {
	wf := &workflowv1alpha1.Workflow{
		Name: "golden",
		Jobs: map[string]*workflowv1alpha1.Job{
			"build": {
				Steps: []*workflowv1alpha1.Step{
					{Name: "compile", Cmd: []string{"sh", "-c", "go build ./..."}},
				},
			},
			"test": {
				Needs: []string{"build"},
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"sh", "-c", "go test ./..."}}},
			},
			"lint": {
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"sh", "-c", "golangci-lint run"}}},
			},
		},
	}

	got, err := workflowv1alpha1.ContentDigest(wf)
	if err != nil {
		t.Fatalf("ContentDigest: %v", err)
	}
	want := &digestv1alpha1.Digest{
		Hash:      "6e71dd75bc405022341c352d664a125ee82e12d879fafba25f41aca3986726f9",
		SizeBytes: 135,
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("golden digest (-want, +got):\n%s", diff)
	}

	// The digest must also not depend on marshal-order luck: recomputing
	// from a structurally equal document lands on the same address.
	got2, err := workflowv1alpha1.ContentDigest(&workflowv1alpha1.Workflow{
		Name: "golden",
		Jobs: map[string]*workflowv1alpha1.Job{
			"test": {
				Needs: []string{"build"},
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"sh", "-c", "go test ./..."}}},
			},
			"lint": {
				Steps: []*workflowv1alpha1.Step{{Cmd: []string{"sh", "-c", "golangci-lint run"}}},
			},
			"build": {
				Steps: []*workflowv1alpha1.Step{
					{Name: "compile", Cmd: []string{"sh", "-c", "go build ./..."}},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("ContentDigest (again): %v", err)
	}
	if diff := cmp.Diff(got2, got, protocmp.Transform()); diff != "" {
		t.Errorf("recomputed digest (-want, +got):\n%s", diff)
	}
}

// TestPlanContentDigestGolden pins the content address of a document whose
// plan names no resources. It was computed with a schema that has no
// Plan.resources, so it holds the field to costing such a document nothing.
func TestPlanContentDigestGolden(t *testing.T) {
	got, err := workflowv1alpha1.ContentDigest(&workflowv1alpha1.Workflow{
		Name:      "golden",
		Resources: "large",
		Plans: map[string]*workflowv1alpha1.Plan{
			"shards": {
				Environment: &workflowv1alpha1.Environment{Packages: []string{"go"}},
				Cmd:         []string{"go", "run", "./plan"},
				Caches:      &workflowv1alpha1.Caches{Builtins: []string{"gobuild"}},
			},
		},
		Jobs: map[string]*workflowv1alpha1.Job{
			"test": {
				Foreach: &workflowv1alpha1.Foreach{Plan: new("shards")},
				Steps:   []*workflowv1alpha1.Step{{Cmd: []string{"go", "test", "./..."}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("ContentDigest: %v", err)
	}
	want := &digestv1alpha1.Digest{
		Hash:      "e8abc9ee4a05e0cd03f807afa8ffc15cd2406dedcedc1eff2ff988b9c4f2df5c",
		SizeBytes: 100,
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("golden digest (-want, +got):\n%s", diff)
	}
}
