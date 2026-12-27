/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1alpha2

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"

	cgannotations "chainguard.dev/sdk/proto/annotations"
	"chainguard.dev/sdk/proto/capabilities"
)

// Every method is scoped to the organization in parent_id. No method publishes
// an event, and all are hidden from MCP.
func TestSecurityPoliciesAnnotations(t *testing.T) {
	const (
		list   = capabilities.Capability_CAP_HARNESS_SECURITY_POLICIES_LIST
		manage = capabilities.Capability_CAP_HARNESS_SECURITY_POLICIES_MANAGE
	)
	want := map[string]capabilities.Capability{
		"ListSecurityPolicies":      list,
		"GetSecurityPolicy":         list,
		"CreateSecurityPolicy":      manage,
		"UpdateSecurityPolicy":      manage,
		"DeleteSecurityPolicy":      manage,
		"ListSecurityPolicyChanges": list,
	}
	methods := File_chainguard_platform_harness_v1alpha2_security_policies_proto.Services().ByName("SecurityPolicies").Methods()
	if got := methods.Len(); got != len(want) {
		t.Errorf("methods: got = %d, want = %d", got, len(want))
	}
	for i := range methods.Len() {
		md := methods.Get(i)
		t.Run(string(md.Name()), func(t *testing.T) {
			capability, ok := want[string(md.Name())]
			if !ok {
				t.Fatal("no capability is pinned for this method")
			}
			opts := md.Options().(*descriptorpb.MethodOptions)
			iam := &cgannotations.IAM{Mode: &cgannotations.IAM_Enabled{Enabled: &cgannotations.IAM_Rules{
				Capabilities: []capabilities.Capability{capability},
			}}}
			if diff := cmp.Diff(iam, proto.GetExtension(opts, cgannotations.E_Iam), protocmp.Transform()); diff != "" {
				t.Errorf("iam (-want, +got):\n%s", diff)
			}
			if mcp, ok := proto.GetExtension(opts, cgannotations.E_Mcp).(*cgannotations.MCP); !ok || !mcp.GetHidden() {
				t.Error("not hidden from MCP")
			}
			if proto.HasExtension(opts, cgannotations.E_Events) {
				t.Error("has an events annotation")
			}
			parent := md.Input().Fields().ByName("parent_id")
			if parent == nil || !proto.GetExtension(parent.Options(), cgannotations.E_IamScope).(bool) {
				t.Error("parent_id is not the IAM scope")
			}
		})
	}
}
