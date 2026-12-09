/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v2beta1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"

	annpb "chainguard.dev/sdk/proto/annotations"
	cappb "chainguard.dev/sdk/proto/capabilities"
	platform "chainguard.dev/sdk/proto/chainguard/platform/vulnerabilities/v2beta1"
)

// These tests pin SearchAdvisories at the SDK layer: what callers can ask
// for, how it is authorized and annotated, and how REST reaches it.

func searchAdvisoriesMethod(t *testing.T) protoreflect.MethodDescriptor {
	t.Helper()
	m := platform.File_chainguard_platform_vulnerabilities_v2beta1_advisories_proto.Services().
		ByName("AdvisoriesService").Methods().ByName("SearchAdvisories")
	if m == nil {
		t.Fatal("method SearchAdvisories not found")
	}
	return m
}

// Test_Advisories_Search_RequestFields enforces I2: no request field filters
// or sorts by identity, notes or free text. The request's field set is pinned
// exactly, so adding any field fails here and has to go through the design.
func Test_Advisories_Search_RequestFields(t *testing.T) {
	want := []protoreflect.Name{
		"aliases",
		"advisory_ids",
		"origin",
		"artifact_names",
		"artifact_types",
		"artifact_architectures",
		"page_size",
		"page_token",
	}
	fields := searchAdvisoriesMethod(t).Input().Fields()
	got := make([]protoreflect.Name, 0, fields.Len())
	for i := range fields.Len() {
		got = append(got, fields.Get(i).Name())
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SearchAdvisoriesRequest fields (-want +got):\n%s", diff)
	}
}

// Test_Advisories_Search_ReadOnly enforces I6: the RPC is HTTP GET, and its MCP
// annotation marks it read-only and not destructive.
func Test_Advisories_Search_ReadOnly(t *testing.T) {
	m := searchAdvisoriesMethod(t)

	rule, _ := proto.GetExtension(m.Options(), annotations.E_Http).(*annotations.HttpRule)
	if got, want := rule.GetGet(), "/vulnerabilities/v2beta1/advisories:searchAdvisories"; got != want {
		t.Errorf("http get: got = %q, want = %q (rule %v)", got, want, rule)
	}

	if !proto.HasExtension(m.Options(), annpb.E_Mcp) {
		t.Fatal("mcp annotation: missing")
	}
	mcp, _ := proto.GetExtension(m.Options(), annpb.E_Mcp).(*annpb.MCP)
	if !mcp.GetReadOnly() {
		t.Error("mcp read_only: got = false, want = true")
	}
	// destructive is optional, and unset means "assume destructive".
	if mcp.Destructive == nil || mcp.GetDestructive() {
		t.Errorf("mcp destructive: got = %v, want = set to false", mcp.Destructive)
	}
}

// Test_Advisories_Search_ToolDescription pins the MCP tool's exposure and the
// statements its description must make, from the Tool description section of
// docs/customer-platform/2026-11-advisory-search.md. The last one is the
// launch's safety wording: an agent must not read no results as not affected.
func Test_Advisories_Search_ToolDescription(t *testing.T) {
	mcp, _ := proto.GetExtension(searchAdvisoriesMethod(t).Options(), annpb.E_Mcp).(*annpb.MCP)
	if mcp.GetHidden() {
		t.Error("mcp hidden: got = true, want = false: the tool is exposed")
	}
	desc := mcp.GetDescription()
	for _, want := range []struct{ what, text string }{
		{"each status", "FIXED, fixed in fixed_version or patched_versions"},
		{"each status", "NOT_AFFECTED, the package is not affected"},
		{"each status", "PENDING_UPSTREAM, waiting on an upstream fix"},
		{"each status", "FIX_NOT_PLANNED, no fix is planned"},
		{"each status", "ANALYSIS_NOT_PLANNED, no analysis is planned"},
		{"each status", "UNDER_INVESTIGATION, a scanner flagged it"},
		{"each status", "AFFECTED, confirmed affected"},
		{"not an image scan", "It is not an image scan."},
		{"what package means", "origin matches an origin package and its subpackages, and artifact_names matches exact package names"},
		{"how to narrow a rejected query", "narrow it with origin or artifact_names, aliases or advisory_ids, or artifact_types or artifact_architectures"},
		{"take every update", "follow next_page_token until it is empty"},
		{"severity is context", "Severities are context, not a filter."},
		{"no results", "No results means Chainguard has no published status for this CVE and package. It does not mean the package is not affected."},
	} {
		if !strings.Contains(desc, want.text) {
			t.Errorf("mcp description must say %s (%q); got %q", want.what, want.text, desc)
		}
	}
}

// Test_Advisories_Search_Authorization pins the RPC to ListAdvisories'
// authorization: CAP_ADVISORIES_LIST, unscoped.
func Test_Advisories_Search_Authorization(t *testing.T) {
	iam, _ := proto.GetExtension(searchAdvisoriesMethod(t).Options(), annpb.E_Iam).(*annpb.IAM)
	rules := iam.GetEnabled()
	if rules == nil {
		t.Fatalf("iam annotation: got = %v, want = enabled", iam)
	}
	want := []cappb.Capability{cappb.Capability_CAP_ADVISORIES_LIST}
	if diff := cmp.Diff(want, rules.GetCapabilities()); diff != "" {
		t.Errorf("iam capabilities (-want +got):\n%s", diff)
	}
	if !rules.GetUnscoped() {
		t.Error("iam unscoped: got = false, want = true")
	}
}

// advisoriesRouteRecorder records which RPC the gateway dispatched to, and
// the request it bound.
type advisoriesRouteRecorder struct {
	platform.UnimplementedAdvisoriesServiceServer
	method string
	req    proto.Message
}

func (r *advisoriesRouteRecorder) GetAdvisory(_ context.Context, req *platform.GetAdvisoryRequest) (*platform.Advisory, error) {
	r.method, r.req = "GetAdvisory", req
	return &platform.Advisory{}, nil
}

func (r *advisoriesRouteRecorder) ListAdvisories(_ context.Context, req *platform.ListAdvisoriesRequest) (*platform.ListAdvisoriesResponse, error) {
	r.method, r.req = "ListAdvisories", req
	return &platform.ListAdvisoriesResponse{}, nil
}

func (r *advisoriesRouteRecorder) SearchAdvisories(_ context.Context, req *platform.SearchAdvisoriesRequest) (*platform.SearchAdvisoriesResponse, error) {
	r.method, r.req = "SearchAdvisories", req
	return &platform.SearchAdvisoriesResponse{}, nil
}

// Test_Advisories_Search_GatewayRoutes pins REST dispatch: ":searchAdvisories" reaches
// SearchAdvisories with its query parameters bound, and doesn't capture, or
// get captured by, the list and get routes beside it.
func Test_Advisories_Search_GatewayRoutes(t *testing.T) {
	rec := &advisoriesRouteRecorder{}
	mux := runtime.NewServeMux()
	if err := platform.RegisterAdvisoriesServiceHandlerServer(t.Context(), mux, rec); err != nil {
		t.Fatalf("RegisterAdvisoriesServiceHandlerServer: %v", err)
	}

	// A valid hex UIDP: an advisory under a group.
	const advisoryUID = "0123456789abcdef0123456789abcdef01234567/89abcdef01234567"
	origin := "openssl"
	for _, tc := range []struct {
		path       string
		wantMethod string
		wantReq    proto.Message
	}{{
		path:       "/vulnerabilities/v2beta1/advisories:searchAdvisories?aliases=CVE-2026-1&aliases=GHSA-aaaa-bbbb-cccc&origin=openssl&artifact_architectures=x86_64&page_size=5&page_token=tok",
		wantMethod: "SearchAdvisories",
		wantReq: &platform.SearchAdvisoriesRequest{
			Aliases:               []string{"CVE-2026-1", "GHSA-aaaa-bbbb-cccc"},
			Origin:                &origin,
			ArtifactArchitectures: []string{"x86_64"},
			PageSize:              5,
			PageToken:             "tok",
		},
	}, {
		path:       "/vulnerabilities/v2beta1/advisories:searchAdvisories?advisory_ids=CGA-xvgw-cvr7-9g2q&artifact_names=brotli",
		wantMethod: "SearchAdvisories",
		wantReq: &platform.SearchAdvisoriesRequest{
			AdvisoryIds:   []string{"CGA-xvgw-cvr7-9g2q"},
			ArtifactNames: []string{"brotli"},
		},
	}, {
		path:       "/vulnerabilities/v2beta1/advisories",
		wantMethod: "ListAdvisories",
		wantReq:    &platform.ListAdvisoriesRequest{},
	}, {
		path:       "/vulnerabilities/v2beta1/advisories/" + advisoryUID,
		wantMethod: "GetAdvisory",
		wantReq:    &platform.GetAdvisoryRequest{Uid: advisoryUID},
	}} {
		t.Run(tc.path, func(t *testing.T) {
			*rec = advisoriesRouteRecorder{}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.method != tc.wantMethod {
				t.Fatalf("routed to %q (status %d), want = %q", rec.method, w.Code, tc.wantMethod)
			}
			if diff := cmp.Diff(tc.wantReq, rec.req, protocmp.Transform()); diff != "" {
				t.Errorf("bound request (-want +got):\n%s", diff)
			}
		})
	}
}
