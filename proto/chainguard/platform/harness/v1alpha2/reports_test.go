/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1alpha2

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	cgannotations "chainguard.dev/sdk/proto/annotations"
	"chainguard.dev/sdk/proto/capabilities"
)

// GetReport is gated on its own capability, not a hunt one, routes under
// reports/ so it can't collide with the Uploads routes, and is hidden
// from MCP.
func TestGetReportAnnotations(t *testing.T) {
	md := File_chainguard_platform_harness_v1alpha2_reports_proto.Services().ByName("Reports").Methods().ByName("GetReport")
	if md == nil {
		t.Fatal("Reports.GetReport not found")
	}
	opts := md.Options().(*descriptorpb.MethodOptions)

	iam, ok := proto.GetExtension(opts, cgannotations.E_Iam).(*cgannotations.IAM)
	if !ok || iam == nil {
		t.Fatal("Reports.GetReport has no iam annotation")
	}
	if diff := cmp.Diff([]capabilities.Capability{capabilities.Capability_CAP_HARNESS_REPORTS_READ}, iam.GetEnabled().GetCapabilities()); diff != "" {
		t.Errorf("Reports.GetReport capabilities (-want, +got):\n%s", diff)
	}

	rule, ok := proto.GetExtension(opts, annotations.E_Http).(*annotations.HttpRule)
	if !ok || rule == nil {
		t.Fatal("Reports.GetReport has no http annotation")
	}
	if got, want := rule.GetGet(), "/harness/v1alpha2/reports/{id=**}"; got != want {
		t.Errorf("Reports.GetReport route: got %q, want %q", got, want)
	}

	if mcp, ok := proto.GetExtension(opts, cgannotations.E_Mcp).(*cgannotations.MCP); !ok || !mcp.GetHidden() {
		t.Error("Reports.GetReport is not hidden from MCP")
	}
}
