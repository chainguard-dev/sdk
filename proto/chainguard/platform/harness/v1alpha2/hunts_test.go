/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1alpha2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/google/go-cmp/cmp"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"

	cgannotations "chainguard.dev/sdk/proto/annotations"
	"chainguard.dev/sdk/proto/capabilities"
)

func huntsService() protoreflect.ServiceDescriptor {
	return File_chainguard_platform_harness_v1alpha2_hunts_proto.Services().ByName("Hunts")
}

func huntsMethodOptions(t *testing.T, method protoreflect.Name) *descriptorpb.MethodOptions {
	t.Helper()
	md := huntsService().Methods().ByName(method)
	if md == nil {
		t.Fatalf("Hunts.%s not found", method)
	}
	return md.Options().(*descriptorpb.MethodOptions)
}

// Every request carries the organization the identity interceptor authorizes
// against. GetHuntOperation is routed by name, which does not carry it.
func TestHuntsRequestsHaveIAMScope(t *testing.T) {
	sd := huntsService()
	for i := range sd.Methods().Len() {
		md := sd.Methods().Get(i)
		t.Run(string(md.Name()), func(t *testing.T) {
			f := md.Input().Fields().ByName("parent_id")
			if f == nil {
				t.Fatalf("%s has no parent_id", md.Input().Name())
			}
			if !proto.GetExtension(f.Options(), cgannotations.E_IamScope).(bool) {
				t.Errorf("%s.parent_id is not the iam_scope", md.Input().Name())
			}
		})
	}
}

func TestHuntsMethods(t *testing.T) {
	create, list, cancel := capabilities.Capability_CAP_HARNESS_HUNTS_CREATE, capabilities.Capability_CAP_HARNESS_HUNTS_LIST, capabilities.Capability_CAP_HARNESS_HUNTS_CANCEL
	readOnly := &cgannotations.MCP{ReadOnly: true, Destructive: new(false), Idempotent: true, OpenWorld: new(false)}
	tests := []struct {
		method    protoreflect.Name
		wantCap   capabilities.Capability
		wantRoute *annotations.HttpRule
		wantMCP   *cgannotations.MCP
	}{{
		method:  "CreateHunt",
		wantCap: create,
		wantRoute: &annotations.HttpRule{
			Pattern: &annotations.HttpRule_Post{Post: "/harness/v1alpha2/hunts/{parent_id=**}"},
			Body:    "*",
		},
		// Every hunt takes an operator's time, and nothing confirms a
		// request before it is recorded.
		wantMCP: &cgannotations.MCP{Hidden: true},
	}, {
		method:    "GetHuntOperation",
		wantCap:   list,
		wantRoute: &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/harness/v1alpha2/{name=hunts/*/**}"}},
		wantMCP:   readOnly,
	}, {
		method:    "ListHuntOperations",
		wantCap:   list,
		wantRoute: &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/harness/v1alpha2/hunts"}},
		wantMCP:   readOnly,
	}, {
		method:  "CancelHuntOperation",
		wantCap: cancel,
		wantRoute: &annotations.HttpRule{
			Pattern: &annotations.HttpRule_Post{Post: "/harness/v1alpha2/{name=hunts/*/**}:cancel"},
			Body:    "*",
		},
		// A cancelled hunt can't be resumed, and nothing confirms the
		// request before it applies.
		wantMCP: &cgannotations.MCP{Hidden: true},
	}, {
		method:    "GetReportPublicKey",
		wantCap:   create,
		wantRoute: &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/harness/v1alpha2/orgs/{parent_id=**}/reportPublicKey"}},
		wantMCP:   readOnly,
	}, {
		method:    "ListHuntModels",
		wantCap:   create,
		wantRoute: &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/harness/v1alpha2/huntModels"}},
		wantMCP:   readOnly,
	}}
	if got, want := huntsService().Methods().Len(), len(tests); got != want {
		t.Errorf("Hunts methods: got = %d, want = %d", got, want)
	}
	for _, tc := range tests {
		t.Run(string(tc.method), func(t *testing.T) {
			opts := huntsMethodOptions(t, tc.method)

			wantIAM := &cgannotations.IAM{Mode: &cgannotations.IAM_Enabled{Enabled: &cgannotations.IAM_Rules{
				Capabilities: []capabilities.Capability{tc.wantCap},
			}}}
			iam := proto.GetExtension(opts, cgannotations.E_Iam).(*cgannotations.IAM)
			if diff := cmp.Diff(wantIAM, iam, protocmp.Transform()); diff != "" {
				t.Errorf("iam (-want, +got):\n%s", diff)
			}

			rule := proto.GetExtension(opts, annotations.E_Http).(*annotations.HttpRule)
			if diff := cmp.Diff(tc.wantRoute, rule, protocmp.Transform()); diff != "" {
				t.Errorf("route (-want, +got):\n%s", diff)
			}
			// A route outside /harness/v1alpha2/ could collide with a v1alpha1
			// route on the shared gateway.
			if route := rule.GetGet() + rule.GetPost(); !strings.HasPrefix(route, "/harness/v1alpha2/") {
				t.Errorf("route %q is outside /harness/v1alpha2/", route)
			}

			mcp := proto.GetExtension(opts, cgannotations.E_Mcp).(*cgannotations.MCP)
			if diff := cmp.Diff(tc.wantMCP, mcp, protocmp.Transform(), protocmp.IgnoreFields(&cgannotations.MCP{}, "description")); diff != "" {
				t.Errorf("mcp (-want, +got):\n%s", diff)
			}
		})
	}
}

// A client unpacks Operation.metadata and Operation.response by the names
// operation_info declares, so each must name a message in this file.
func TestCreateHuntOperationInfo(t *testing.T) {
	got := proto.GetExtension(huntsMethodOptions(t, "CreateHunt"), longrunningpb.E_OperationInfo).(*longrunningpb.OperationInfo)
	want := &longrunningpb.OperationInfo{
		ResponseType: string((&HuntResult{}).ProtoReflect().Descriptor().FullName()),
		MetadataType: string((&HuntMetadata{}).ProtoReflect().Descriptor().FullName()),
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("operation_info (-want, +got):\n%s", diff)
	}
}

// What an operator sets when starting a hunt, and the identifiers the
// pipeline knows a hunt by, stay off the customer's API.
func TestHuntsCarryNoOperatorFields(t *testing.T) {
	fd := File_chainguard_platform_harness_v1alpha2_hunts_proto
	for _, f := range []struct{ msg, field protoreflect.Name }{
		{"CreateHuntRequest", "prompt"},
		{"CreateHuntRequest", "objective"},
		{"CreateHuntRequest", "fix_mode"},
		{"HuntMetadata", "fix_mode"},
		{"HuntMetadata", "hunt_uuid"},
		{"HuntMetadata", "actor"},
	} {
		if fd.Messages().ByName(f.msg).Fields().ByName(f.field) != nil {
			t.Errorf("%s.%s exists", f.msg, f.field)
		}
	}
}

// huntsRecorder answers every Hunts RPC by recording the request the gateway
// decoded. Each RPC takes its own request type, so the request names the RPC.
type huntsRecorder struct {
	UnimplementedHuntsServer

	req proto.Message
}

func (r *huntsRecorder) CreateHunt(_ context.Context, req *CreateHuntRequest) (*longrunningpb.Operation, error) {
	r.req = req
	return &longrunningpb.Operation{}, nil
}

func (r *huntsRecorder) GetHuntOperation(_ context.Context, req *GetHuntOperationRequest) (*longrunningpb.Operation, error) {
	r.req = req
	return &longrunningpb.Operation{}, nil
}

func (r *huntsRecorder) CancelHuntOperation(_ context.Context, req *CancelHuntOperationRequest) (*longrunningpb.Operation, error) {
	r.req = req
	return &longrunningpb.Operation{}, nil
}

func (r *huntsRecorder) ListHuntOperations(_ context.Context, req *ListHuntOperationsRequest) (*ListHuntOperationsResponse, error) {
	r.req = req
	return &ListHuntOperationsResponse{}, nil
}

func (r *huntsRecorder) GetReportPublicKey(_ context.Context, req *GetReportPublicKeyRequest) (*ReportPublicKey, error) {
	r.req = req
	return &ReportPublicKey{}, nil
}

func (r *huntsRecorder) ListHuntModels(_ context.Context, req *ListHuntModelsRequest) (*ListHuntModelsResponse, error) {
	r.req = req
	return &ListHuntModelsResponse{}, nil
}

// TestHuntsHTTPRoutesReachTheirRPC pins which RPC answers each route, and what
// it decodes. The get route sits under the list route's path, so a looser
// pattern would take the list route's requests.
func TestHuntsHTTPRoutesReachTheirRPC(t *testing.T) {
	const org, hunt = "4f2ac81d", "4f2ac81d/9c1e7b02a4d3f518"
	for _, tc := range []struct {
		name, method, target, body string
		// wantReq is the request the answering RPC decodes, or nil when no
		// route may match.
		wantReq proto.Message
	}{{
		name:   "create",
		method: http.MethodPost, target: "/harness/v1alpha2/hunts/" + org,
		body: `{"uploads":{"upload_ids":["` + org + `/u1"]},"model":"mythos"}`,
		wantReq: &CreateHuntRequest{
			ParentId: org,
			Target:   &CreateHuntRequest_Uploads{Uploads: &UploadSet{UploadIds: []string{org + "/u1"}}},
			Models:   &CreateHuntRequest_Model{Model: "mythos"},
		},
	}, {
		name:   "create over a repository and an upload",
		method: http.MethodPost, target: "/harness/v1alpha2/hunts/" + org,
		body: `{"sources":{"sources":[{"github":{"installationId":"42","repository":"my-service"}},{"uploadId":"` + org + `/u1"}]}}`,
		wantReq: &CreateHuntRequest{
			ParentId: org,
			Target: &CreateHuntRequest_Sources{Sources: &SourceSet{Sources: []*Source{
				{Type: &Source_Github{Github: &GitHubSource{InstallationId: 42, Repository: "my-service"}}},
				{Type: &Source_UploadId{UploadId: org + "/u1"}},
			}}},
		},
	}, {
		name:   "get by operation name",
		method: http.MethodGet, target: "/harness/v1alpha2/hunts/" + hunt + "?parent_id=" + org,
		wantReq: &GetHuntOperationRequest{ParentId: org, Name: "hunts/" + hunt},
	}, {
		name:   "list",
		method: http.MethodGet, target: "/harness/v1alpha2/hunts?parent_id=" + org + "&phase=HUNT_PHASE_RUNNING&upload_id=" + org + "/u1",
		wantReq: &ListHuntOperationsRequest{ParentId: org, Phase: HuntPhase_HUNT_PHASE_RUNNING, UploadId: org + "/u1"},
	}, {
		// The create route's parent_id takes any path, so it must not take
		// a cancel.
		name:   "cancel",
		method: http.MethodPost, target: "/harness/v1alpha2/hunts/" + hunt + ":cancel",
		body:    `{"parent_id":"` + org + `"}`,
		wantReq: &CancelHuntOperationRequest{ParentId: org, Name: "hunts/" + hunt},
	}, {
		// The route lets malformed names through, so GetHuntOperation
		// itself must refuse them.
		name:   "a trailing slash reaches get with a malformed name",
		method: http.MethodGet, target: "/harness/v1alpha2/hunts/?parent_id=" + org,
		wantReq: &GetHuntOperationRequest{ParentId: org, Name: "hunts//"},
	}, {
		name:   "report public key",
		method: http.MethodGet, target: "/harness/v1alpha2/orgs/" + org + "/reportPublicKey",
		wantReq: &GetReportPublicKeyRequest{ParentId: org},
	}, {
		name:   "hunt models",
		method: http.MethodGet, target: "/harness/v1alpha2/huntModels?parent_id=" + org,
		wantReq: &ListHuntModelsRequest{ParentId: org},
	}, {
		// Uploads.GetOrgPublicKey's route, which only the Uploads handlers
		// answer.
		name:   "no route for the org key",
		method: http.MethodGet, target: "/harness/v1alpha2/orgs/" + org + "/publicKey",
	}, {
		name:   "no route for the bare prefix",
		method: http.MethodGet, target: "/harness/v1alpha2/?parent_id=" + org,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &huntsRecorder{}
			mux := runtime.NewServeMux()
			if err := RegisterHuntsHandlerServer(t.Context(), mux, recorder); err != nil {
				t.Fatalf("registering the handlers: %v", err)
			}
			resp := httptest.NewRecorder()
			mux.ServeHTTP(resp, httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body)))

			if diff := cmp.Diff(tc.wantReq, recorder.req, protocmp.Transform()); diff != "" {
				t.Errorf("%s %s decoded (-want, +got) (status %d, body %s):\n%s",
					tc.method, tc.target, resp.Code, strings.TrimSpace(resp.Body.String()), diff)
			}
			if tc.wantReq == nil && resp.Code < http.StatusBadRequest {
				t.Errorf("%s %s answered %d, want an error", tc.method, tc.target, resp.Code)
			}
		})
	}
}
