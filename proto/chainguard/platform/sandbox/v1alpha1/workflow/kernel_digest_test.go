/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowv1alpha1_test

import (
	"testing"

	environmentv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/environment"
	workflowv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/workflow"
)

func TestKernelModuleIdentity(t *testing.T) {
	selections := []*environmentv1alpha1.KernelModules{
		nil,
		{},
		{Modules: map[string]*environmentv1alpha1.KernelModuleConfig{}},
		{Loader: environmentv1alpha1.KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM},
		{Modules: map[string]*environmentv1alpha1.KernelModuleConfig{"dummy": {Params: "x"}, "tun": {}}},
		{Modules: map[string]*environmentv1alpha1.KernelModuleConfig{"tun": {}, "dummy": {Params: "x"}}},
		{Modules: map[string]*environmentv1alpha1.KernelModuleConfig{"dummy": {Params: "y"}, "tun": {}}},
		{Modules: map[string]*environmentv1alpha1.KernelModuleConfig{"dummy": {Params: "x"}, "ifb": {}}},
		{Loader: environmentv1alpha1.KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS},
	}
	for _, tc := range []struct {
		name string
		plan bool
	}{
		{name: "jobs"},
		{name: "plans", plan: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hashes := make([]string, 0, len(selections))
			for _, k := range selections {
				wf := &workflowv1alpha1.Workflow{Jobs: map[string]*workflowv1alpha1.Job{"check": {Environment: &workflowv1alpha1.Environment{KernelModules: k}}}}
				if tc.plan {
					wf.Plans = map[string]*workflowv1alpha1.Plan{"plan": {Environment: wf.Jobs["check"].Environment}}
					wf.Jobs = nil
				}
				d, err := workflowv1alpha1.ContentDigest(wf)
				if err != nil {
					t.Fatalf("ContentDigest(kernel=%v) returned %v, expected nil", k, err)
				}
				hashes = append(hashes, d.GetHash())
			}
			for _, pair := range [][2]int{{0, 1}, {0, 2}, {4, 5}} {
				if hashes[pair[0]] != hashes[pair[1]] {
					t.Errorf("ContentDigest(kernel=%v, %v) returned %q and %q, expected equal hashes", selections[pair[0]], selections[pair[1]], hashes[pair[0]], hashes[pair[1]])
				}
			}
			for _, pair := range [][2]int{{0, 3}, {0, 4}, {4, 6}, {4, 7}, {0, 8}, {3, 8}} {
				if hashes[pair[0]] == hashes[pair[1]] {
					t.Errorf("ContentDigest(kernel=%v, %v) returned %q and %q, expected different hashes", selections[pair[0]], selections[pair[1]], hashes[pair[0]], hashes[pair[1]])
				}
			}
		})
	}
}
