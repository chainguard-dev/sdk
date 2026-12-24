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
)

// Every method takes a valid token and no capability, since its callers have no
// organization. Every method is hidden from MCP and publishes no event, since
// both would carry an undisclosed report elsewhere.
func TestSecurityReportsAnnotations(t *testing.T) {
	methods := File_chainguard_platform_harness_v1alpha2_security_reports_proto.Services().ByName("SecurityReports").Methods()
	if methods.Len() == 0 {
		t.Fatal("SecurityReports has no methods")
	}
	for i := range methods.Len() {
		md := methods.Get(i)
		t.Run(string(md.Name()), func(t *testing.T) {
			opts := md.Options().(*descriptorpb.MethodOptions)
			want := &cgannotations.IAM{Mode: &cgannotations.IAM_Enabled{Enabled: &cgannotations.IAM_Rules{Unscoped: true}}}
			if diff := cmp.Diff(want, proto.GetExtension(opts, cgannotations.E_Iam), protocmp.Transform()); diff != "" {
				t.Errorf("iam (-want, +got):\n%s", diff)
			}
			if mcp, ok := proto.GetExtension(opts, cgannotations.E_Mcp).(*cgannotations.MCP); !ok || !mcp.GetHidden() {
				t.Error("not hidden from MCP")
			}
			if proto.HasExtension(opts, cgannotations.E_Events) {
				t.Error("has an events annotation")
			}
		})
	}
}
