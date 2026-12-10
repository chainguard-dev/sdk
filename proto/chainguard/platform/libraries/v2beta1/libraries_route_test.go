/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v2beta1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"

	authpb "chainguard.dev/sdk/proto/annotations"
	v2beta1 "chainguard.dev/sdk/proto/chainguard/platform/libraries/v2beta1"
)

// librariesRecorder answers every RPC on LibrariesService by recording which
// one the gateway dispatched to and the request it decoded.
type librariesRecorder struct {
	v2beta1.UnimplementedLibrariesServiceServer

	called string
	req    proto.Message
}

func (r *librariesRecorder) ListLibraries(_ context.Context, req *v2beta1.ListLibrariesRequest) (*v2beta1.ListLibrariesResponse, error) {
	r.called, r.req = "ListLibraries", req
	return &v2beta1.ListLibrariesResponse{}, nil
}

func (r *librariesRecorder) ListLibraryVersions(_ context.Context, req *v2beta1.ListLibraryVersionsRequest) (*v2beta1.ListLibraryVersionsResponse, error) {
	r.called, r.req = "ListLibraryVersions", req
	return &v2beta1.ListLibraryVersionsResponse{}, nil
}

// serveLibraries sends one request through a gateway mux that has only
// LibrariesService registered, and returns what reached the server.
func serveLibraries(t *testing.T, method, target string) (*librariesRecorder, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := &librariesRecorder{}
	mux := runtime.NewServeMux()
	if err := v2beta1.RegisterLibrariesServiceHandlerServer(t.Context(), mux, recorder); err != nil {
		t.Fatalf("registering the handlers: %v", err)
	}
	req := httptest.NewRequest(method, target, nil)
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	return recorder, resp
}

// Test_Libraries_HTTPRoutesReachTheirRPC pins which RPC answers each HTTP
// route. Both routes share one collection path that only the verb suffix
// tells apart.
func Test_Libraries_HTTPRoutesReachTheirRPC(t *testing.T) {
	const libs = "/libraries/v2beta1/libraries"

	for _, tt := range []struct {
		name   string
		method string
		path   string
		// want is the RPC that must answer, or "" when no route may match.
		want string
	}{{
		name:   "the libraries collection",
		method: http.MethodGet, path: libs, want: "ListLibraries",
	}, {
		name:   "library versions",
		method: http.MethodGet, path: libs + ":listLibraryVersions",
		want: "ListLibraryVersions",
	}, {
		name:   "no route takes a path segment",
		method: http.MethodGet, path: libs + "/org.yaml:snakeyaml", want: "",
	}, {
		name:   "an unknown verb",
		method: http.MethodGet, path: libs + ":getLibrary", want: "",
	}, {
		name:   "no write route",
		method: http.MethodPost, path: libs, want: "",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			recorder, resp := serveLibraries(t, tt.method, tt.path)
			if recorder.called != tt.want {
				t.Errorf("%s %s reached %q, want %q (status %d, body %s)",
					tt.method, tt.path, recorder.called, tt.want, resp.Code, strings.TrimSpace(resp.Body.String()))
			}
			if tt.want == "" && resp.Code < http.StatusBadRequest {
				t.Errorf("%s %s answered %d, want an error for a route that does not exist", tt.method, tt.path, resp.Code)
			}
		})
	}
}

// Test_Libraries_QueryBinding pins that each request field a client sets
// arrives as a query parameter, including both checkbox flags.
func Test_Libraries_QueryBinding(t *testing.T) {
	const (
		libs = "/libraries/v2beta1/libraries"
		org  = "f7d31f768c62310afac57b60fb89324ef4410ce1"
	)

	for _, tt := range []struct {
		name  string
		path  string
		query url.Values
		want  proto.Message
	}{{
		name: "libraries",
		path: libs,
		query: url.Values{
			"parent":               {org},
			"ecosystem":            {"ECOSYSTEM_JAVA"},
			"used_only":            {"true"},
			"patch_lines_only":     {"true"},
			"query":                {"yaml"},
			"remediation_statuses": {"REMEDIATION_STATUS_OPEN_CVES"},
			"last_pull_after":      {"2026-11-01T00:00:00Z"},
			"source_types":         {"SOURCE_TYPE_INTERNAL", "SOURCE_TYPE_UPSTREAM_REGISTRY"},
			"page_size":            {"100"},
			"page_token":           {"token"},
			"order_by":             {"package_name"},
			"skip":                 {"40"},
		},
		want: &v2beta1.ListLibrariesRequest{
			Parent:         org,
			Ecosystem:      v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			UsedOnly:       true,
			PatchLinesOnly: true,
			Query:          "yaml",
			RemediationStatuses: []v2beta1.RemediationStatus{
				v2beta1.RemediationStatus_REMEDIATION_STATUS_OPEN_CVES,
			},
			LastPullAfter: timestamppb.New(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)),
			SourceTypes: []v2beta1.SourceType{
				v2beta1.SourceType_SOURCE_TYPE_INTERNAL,
				v2beta1.SourceType_SOURCE_TYPE_UPSTREAM_REGISTRY,
			},
			PageSize:  100,
			PageToken: "token",
			OrderBy:   "package_name",
			Skip:      40,
		},
	}, {
		name: "versions",
		path: libs + ":listLibraryVersions",
		query: url.Values{
			"parent":       {org},
			"package_name": {"org.yaml:snakeyaml"},
			"ecosystem":    {"ECOSYSTEM_JAVA"},
			"used_only":    {"true"},
			"query":        {"2."},
			"build_filter": {"VERSION_BUILD_FILTER_CHAINGUARD_BUILT"},
			"cve_filter":   {"CVE_SEVERITY_FILTER_CRITICAL"},
			"source_types": {"SOURCE_TYPE_INTERNAL_REMEDIATED"},
			"page_size":    {"50"},
			"page_token":   {"versions-token"},
			"order_by":     {"last_pull_time desc"},
		},
		want: &v2beta1.ListLibraryVersionsRequest{
			Parent:      org,
			PackageName: "org.yaml:snakeyaml",
			Ecosystem:   v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			UsedOnly:    true,
			Query:       "2.",
			BuildFilter: v2beta1.VersionBuildFilter_VERSION_BUILD_FILTER_CHAINGUARD_BUILT,
			CveFilter:   v2beta1.CveSeverityFilter_CVE_SEVERITY_FILTER_CRITICAL,
			SourceTypes: []v2beta1.SourceType{v2beta1.SourceType_SOURCE_TYPE_INTERNAL_REMEDIATED},
			PageSize:    50,
			PageToken:   "versions-token",
			OrderBy:     "last_pull_time desc",
		},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			recorder, resp := serveLibraries(t, http.MethodGet, tt.path+"?"+tt.query.Encode())
			if resp.Code != http.StatusOK {
				t.Fatalf("GET %s answered %d: %s", tt.path, resp.Code, strings.TrimSpace(resp.Body.String()))
			}
			if diff := cmp.Diff(tt.want, recorder.req, protocmp.Transform()); diff != "" {
				t.Errorf("decoded request (-want +got):\n%s", diff)
			}
		})
	}
}

// librariesRequestStringFields is every string field a LibrariesService
// request may hold, keyed by full name. None of them takes a subversion
// string. A new string field fails Test_Libraries_RequestsAreScopedAndTakeNoSubversionString
// until it is added here, so whoever adds one has to say what it carries.
var librariesRequestStringFields = map[protoreflect.FullName]string{
	"chainguard.platform.libraries.v2beta1.ListLibrariesRequest.parent":     "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListLibrariesRequest.query":      "library name search",
	"chainguard.platform.libraries.v2beta1.ListLibrariesRequest.page_token": "offset or keyset token bound to the filters",
	"chainguard.platform.libraries.v2beta1.ListLibrariesRequest.order_by":   "sort order",

	"chainguard.platform.libraries.v2beta1.ListLibraryVersionsRequest.parent":       "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListLibraryVersionsRequest.package_name": "library package name",
	"chainguard.platform.libraries.v2beta1.ListLibraryVersionsRequest.query":        "version substring",
	"chainguard.platform.libraries.v2beta1.ListLibraryVersionsRequest.page_token":   "offset or keyset token bound to the filters",
	"chainguard.platform.libraries.v2beta1.ListLibraryVersionsRequest.order_by":     "sort order",
}

// Test_Libraries_RequestsAreScopedAndTakeNoSubversionString pins the contract
// of the organization-scoped catalog: every RPC is a GET with no path variable
// or body, scoped on parent (not unscoped, unlike the catalog RPCs), and no
// request string field can carry a subversion string.
func Test_Libraries_RequestsAreScopedAndTakeNoSubversionString(t *testing.T) {
	svc := v2beta1.File_chainguard_platform_libraries_v2beta1_libraries_proto.Services().ByName("LibrariesService")
	if svc == nil {
		t.Fatal("LibrariesService is not in libraries.proto")
	}
	if got := svc.Methods().Len(); got != 2 {
		t.Errorf("LibrariesService has %d methods, want 2", got)
	}

	seen := map[protoreflect.FullName]struct{}{}
	for i := range svc.Methods().Len() {
		m := svc.Methods().Get(i)

		rule, _ := proto.GetExtension(m.Options(), annotations.E_Http).(*annotations.HttpRule)
		get := rule.GetGet()
		switch {
		case get == "":
			t.Errorf("%s: want a GET binding, got %v", m.Name(), rule)
		case strings.ContainsAny(get, "{}"):
			t.Errorf("%s: binding %q has a path variable; request fields must stay query parameters", m.Name(), get)
		}
		if rule.GetBody() != "" || len(rule.GetAdditionalBindings()) > 0 {
			t.Errorf("%s: binding %v has a body or extra bindings", m.Name(), rule)
		}

		iam, _ := proto.GetExtension(m.Options(), authpb.E_Iam).(*authpb.IAM)
		enabled := iam.GetEnabled()
		if enabled == nil || enabled.GetUnscoped() {
			t.Errorf("%s: want a scoped IAM rule, got %v", m.Name(), iam)
		}
		if got := enabled.GetCapabilities(); len(got) != 1 || got[0].String() != "CAP_LIBRARIES_REQUEST_GROUPS_LIST" {
			t.Errorf("%s: capabilities %v, want [CAP_LIBRARIES_REQUEST_GROUPS_LIST]", m.Name(), got)
		}
		parent := m.Input().Fields().ByName("parent")
		if parent == nil || !proto.GetExtension(parent.Options(), authpb.E_IamScope).(bool) {
			t.Errorf("%s: parent is not the iam_scope field", m.Name())
		}

		walkStringFields(m.Input(), map[protoreflect.FullName]struct{}{}, func(f protoreflect.FieldDescriptor) {
			seen[f.FullName()] = struct{}{}
			if _, ok := librariesRequestStringFields[f.FullName()]; !ok {
				t.Errorf("%s: string field %s is not a reviewed request field", m.Name(), f.FullName())
			}
			if strings.Contains(string(f.Name()), "subversion") {
				t.Errorf("%s: field %s names a subversion", m.Name(), f.FullName())
			}
		})
	}
	for name := range librariesRequestStringFields {
		if _, ok := seen[name]; !ok {
			t.Errorf("librariesRequestStringFields lists %s, which no request has", name)
		}
	}
}
