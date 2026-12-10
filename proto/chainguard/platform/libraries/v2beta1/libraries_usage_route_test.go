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

	v2beta1 "chainguard.dev/sdk/proto/chainguard/platform/libraries/v2beta1"
)

// usageRecorder answers every RPC on LibrariesUsageService by recording which
// one the gateway dispatched to and the request it decoded, so a test can
// assert the routing and the query binding rather than the behaviour.
type usageRecorder struct {
	v2beta1.UnimplementedLibrariesUsageServiceServer

	called string
	req    proto.Message
}

func (r *usageRecorder) ListUsedLibraries(_ context.Context, req *v2beta1.ListUsedLibrariesRequest) (*v2beta1.ListUsedLibrariesResponse, error) {
	r.called, r.req = "ListUsedLibraries", req
	return &v2beta1.ListUsedLibrariesResponse{}, nil
}

func (r *usageRecorder) ListUsedLibraryVersions(_ context.Context, req *v2beta1.ListUsedLibraryVersionsRequest) (*v2beta1.ListUsedLibraryVersionsResponse, error) {
	r.called, r.req = "ListUsedLibraryVersions", req
	return &v2beta1.ListUsedLibraryVersionsResponse{}, nil
}

func (r *usageRecorder) ListUsedLibraryVersionCves(_ context.Context, req *v2beta1.ListUsedLibraryVersionCvesRequest) (*v2beta1.ListUsedLibraryVersionCvesResponse, error) {
	r.called, r.req = "ListUsedLibraryVersionCves", req
	return &v2beta1.ListUsedLibraryVersionCvesResponse{}, nil
}

func (r *usageRecorder) ListPatchLines(_ context.Context, req *v2beta1.ListPatchLinesRequest) (*v2beta1.ListPatchLinesResponse, error) {
	r.called, r.req = "ListPatchLines", req
	return &v2beta1.ListPatchLinesResponse{}, nil
}

func (r *usageRecorder) ListPatchLineLibraries(_ context.Context, req *v2beta1.ListPatchLineLibrariesRequest) (*v2beta1.ListPatchLineLibrariesResponse, error) {
	r.called, r.req = "ListPatchLineLibraries", req
	return &v2beta1.ListPatchLineLibrariesResponse{}, nil
}

func (r *usageRecorder) ListPublishedSubversions(_ context.Context, req *v2beta1.ListPublishedSubversionsRequest) (*v2beta1.ListPublishedSubversionsResponse, error) {
	r.called, r.req = "ListPublishedSubversions", req
	return &v2beta1.ListPublishedSubversionsResponse{}, nil
}

// serveUsage sends one request through a gateway mux that has only
// LibrariesUsageService registered, and returns what reached the server.
func serveUsage(t *testing.T, method, target string) (*usageRecorder, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := &usageRecorder{}
	mux := runtime.NewServeMux()
	if err := v2beta1.RegisterLibrariesUsageServiceHandlerServer(t.Context(), mux, recorder); err != nil {
		t.Fatalf("registering the handlers: %v", err)
	}
	req := httptest.NewRequest(method, target, nil)
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	return recorder, resp
}

// Test_LibrariesUsage_HTTPRoutesReachTheirRPC pins which RPC answers each HTTP
// route. The three usage routes share one collection path that only the verb
// suffix tells apart, and runtime.ServeMux.Handle prepends, so a route
// registered later is matched earlier.
func Test_LibrariesUsage_HTTPRoutesReachTheirRPC(t *testing.T) {
	const (
		libs        = "/libraries/v2beta1/usedLibraries"
		patchLines  = "/libraries/v2beta1/patchLines"
		patchLibsRt = "/libraries/v2beta1/patchLineLibraries"
		publishedRt = "/libraries/v2beta1/publishedSubversions"
	)

	for _, tt := range []struct {
		name   string
		method string
		path   string
		// want is the RPC that must answer, or "" when no route may match.
		want string
	}{{
		name:   "the used-libraries collection",
		method: http.MethodGet, path: libs, want: "ListUsedLibraries",
	}, {
		name:   "used-library versions",
		method: http.MethodGet, path: libs + ":listUsedLibraryVersions",
		want: "ListUsedLibraryVersions",
	}, {
		name:   "used-library version CVEs",
		method: http.MethodGet, path: libs + ":listUsedLibraryVersionCves",
		want: "ListUsedLibraryVersionCves",
	}, {
		name:   "Patch Lines of named libraries",
		method: http.MethodGet, path: patchLines, want: "ListPatchLines",
	}, {
		name:   "libraries with a Patch Line",
		method: http.MethodGet, path: patchLibsRt, want: "ListPatchLineLibraries",
	}, {
		name:   "published subversions of named versions",
		method: http.MethodGet, path: publishedRt, want: "ListPublishedSubversions",
	}, {
		name:   "no published-subversions route takes a path segment",
		method: http.MethodGet, path: publishedRt + "/1.4.197-0.cgr.3", want: "",
	}, {
		name:   "no Patch Line route takes a path segment",
		method: http.MethodGet, path: patchLines + "/org.yaml:snakeyaml", want: "",
	}, {
		name:   "no route takes a path segment",
		method: http.MethodGet, path: libs + "/org.yaml:snakeyaml", want: "",
	}, {
		name:   "an unknown verb",
		method: http.MethodGet, path: libs + ":getUsedLibrary", want: "",
	}, {
		name:   "no write route",
		method: http.MethodPost, path: libs, want: "",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			recorder, resp := serveUsage(t, tt.method, tt.path)
			if recorder.called != tt.want {
				t.Errorf("%s %s reached %q, want %q (status %d, body %s)",
					tt.method, tt.path, recorder.called, tt.want, resp.Code, strings.TrimSpace(resp.Body.String()))
			}
			// The gateway answers an unknown path 404 and a known path under
			// another method 501; either way the request must fail.
			if tt.want == "" && resp.Code < http.StatusBadRequest {
				t.Errorf("%s %s answered %d, want an error for a route that does not exist", tt.method, tt.path, resp.Code)
			}
		})
	}
}

// Test_LibrariesUsage_QueryBinding pins that each request field a client sets
// arrives as a query parameter, including the repeated enum filters and the
// subversion handle, which is how the CVE read names a subversion.
func Test_LibrariesUsage_QueryBinding(t *testing.T) {
	const (
		libs   = "/libraries/v2beta1/usedLibraries"
		org    = "f7d31f768c62310afac57b60fb89324ef4410ce1"
		handle = "AQ3q0sbKzvP2b4m4l8qQfSx9Y1w0tq6Yc0bJ1pVt2zHk"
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
			"query":                {"yaml"},
			"package_name":         {"org.yaml:snakeyaml"},
			"build_filter":         {"LIBRARY_BUILD_FILTER_HAS_SUBVERSIONS"},
			"remediation_statuses": {"REMEDIATION_STATUS_OPEN_CVES", "REMEDIATION_STATUS_NOT_BUILT"},
			"package_names":        {"org.yaml:snakeyaml", "com.h2database:h2"},
			"last_pull_after":      {"2026-11-01T00:00:00Z"},
			"patch_lines_only":     {"true"},
			"page_size":            {"25"},
			"page_token":           {"token"},
			"order_by":             {"package_name"},
			"skip":                 {"5"},
		},
		want: &v2beta1.ListUsedLibrariesRequest{
			Parent:      org,
			Ecosystem:   v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			Query:       "yaml",
			PackageName: "org.yaml:snakeyaml",
			BuildFilter: v2beta1.LibraryBuildFilter_LIBRARY_BUILD_FILTER_HAS_SUBVERSIONS,
			RemediationStatuses: []v2beta1.RemediationStatus{
				v2beta1.RemediationStatus_REMEDIATION_STATUS_OPEN_CVES,
				v2beta1.RemediationStatus_REMEDIATION_STATUS_NOT_BUILT,
			},
			PackageNames:   []string{"org.yaml:snakeyaml", "com.h2database:h2"},
			LastPullAfter:  timestamppb.New(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)),
			PatchLinesOnly: true,
			PageSize:       25,
			PageToken:      "token",
			OrderBy:        "package_name",
			Skip:           5,
		},
	}, {
		name: "versions",
		path: libs + ":listUsedLibraryVersions",
		query: url.Values{
			"parent":       {org},
			"package_name": {"org.yaml:snakeyaml"},
			"ecosystem":    {"ECOSYSTEM_JAVA"},
			"query":        {"2."},
			"build_filter": {"VERSION_BUILD_FILTER_CHAINGUARD_BUILT"},
			"cve_filter":   {"CVE_SEVERITY_FILTER_CRITICAL"},
			"versions":     {"2.2", "2.10"},
			"page_size":    {"50"},
			"page_token":   {"versions-token"},
			"order_by":     {"last_pull_time desc"},
			"skip":         {"7"},
		},
		want: &v2beta1.ListUsedLibraryVersionsRequest{
			Parent:      org,
			PackageName: "org.yaml:snakeyaml",
			Ecosystem:   v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			Query:       "2.",
			BuildFilter: v2beta1.VersionBuildFilter_VERSION_BUILD_FILTER_CHAINGUARD_BUILT,
			CveFilter:   v2beta1.CveSeverityFilter_CVE_SEVERITY_FILTER_CRITICAL,
			Versions:    []string{"2.2", "2.10"},
			PageSize:    50,
			PageToken:   "versions-token",
			OrderBy:     "last_pull_time desc",
			Skip:        7,
		},
	}, {
		name: "CVEs of a subversion",
		path: libs + ":listUsedLibraryVersionCves",
		query: url.Values{
			"parent":            {org},
			"package_name":      {"org.yaml:snakeyaml"},
			"ecosystem":         {"ECOSYSTEM_JAVA"},
			"version":           {"2.2"},
			"subversion_handle": {handle},
			"severities":        {"SEVERITY_CRITICAL", "SEVERITY_UNRATED"},
			"page_size":         {"10"},
			"page_token":        {"cves-token"},
			"skip":              {"3"},
		},
		want: &v2beta1.ListUsedLibraryVersionCvesRequest{
			Parent:           org,
			PackageName:      "org.yaml:snakeyaml",
			Ecosystem:        v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			Version:          "2.2",
			SubversionHandle: handle,
			Severities: []v2beta1.Severity{
				v2beta1.Severity_SEVERITY_CRITICAL,
				v2beta1.Severity_SEVERITY_UNRATED,
			},
			PageSize:  10,
			PageToken: "cves-token",
			Skip:      3,
		},
	}, {
		name: "Patch Lines of named libraries",
		path: "/libraries/v2beta1/patchLines",
		query: url.Values{
			"parent":        {org},
			"ecosystem":     {"ECOSYSTEM_JAVA"},
			"package_names": {"org.yaml:snakeyaml", "com.h2database:h2"},
		},
		want: &v2beta1.ListPatchLinesRequest{
			Parent:       org,
			Ecosystem:    v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			PackageNames: []string{"org.yaml:snakeyaml", "com.h2database:h2"},
		},
	}, {
		name: "libraries with a Patch Line",
		path: "/libraries/v2beta1/patchLineLibraries",
		query: url.Values{
			"parent":               {org},
			"ecosystem":            {"ECOSYSTEM_PYTHON"},
			"query":                {"requests"},
			"remediation_statuses": {"REMEDIATION_STATUS_REMEDIATION_AVAILABLE"},
			"page_size":            {"20"},
			"page_token":           {"patch-token"},
		},
		want: &v2beta1.ListPatchLineLibrariesRequest{
			Parent:    org,
			Ecosystem: v2beta1.Ecosystem_ECOSYSTEM_PYTHON,
			Query:     "requests",
			RemediationStatuses: []v2beta1.RemediationStatus{
				v2beta1.RemediationStatus_REMEDIATION_STATUS_REMEDIATION_AVAILABLE,
			},
			PageSize:  20,
			PageToken: "patch-token",
		},
	}, {
		name: "published subversions of named versions",
		path: "/libraries/v2beta1/publishedSubversions",
		query: url.Values{
			"parent":       {org},
			"ecosystem":    {"ECOSYSTEM_JAVA"},
			"package_name": {"com.h2database:h2"},
			"versions":     {"1.4.197", "2.2.224"},
		},
		want: &v2beta1.ListPublishedSubversionsRequest{
			Parent:      org,
			Ecosystem:   v2beta1.Ecosystem_ECOSYSTEM_JAVA,
			PackageName: "com.h2database:h2",
			Versions:    []string{"1.4.197", "2.2.224"},
		},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			recorder, resp := serveUsage(t, http.MethodGet, tt.path+"?"+tt.query.Encode())
			if resp.Code != http.StatusOK {
				t.Fatalf("GET %s answered %d: %s", tt.path, resp.Code, strings.TrimSpace(resp.Body.String()))
			}
			if diff := cmp.Diff(tt.want, recorder.req, protocmp.Transform()); diff != "" {
				t.Errorf("decoded request (-want +got):\n%s", diff)
			}
		})
	}
}

// requestStringFields is every string field a LibrariesUsageService request
// may hold, keyed by full name. None of them takes a subversion string: a
// subversion travels only as its opaque handle. A new string field fails
// Test_LibrariesUsage_NoRequestTakesASubversionString until it is added here,
// so whoever adds one has to say what it carries.
var requestStringFields = map[protoreflect.FullName]string{
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.parent":        "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.query":         "library name substring",
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.package_name":  "library package name",
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.page_token":    "keyset token over base coordinates",
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.order_by":      "sort order",
	"chainguard.platform.libraries.v2beta1.ListUsedLibrariesRequest.package_names": "library package names",

	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.parent":       "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.package_name": "library package name",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.query":        "version substring",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.page_token":   "keyset token over base coordinates",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.order_by":     "sort order",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionsRequest.versions":     "catalog version strings, never a subversion",

	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionCvesRequest.parent":            "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionCvesRequest.package_name":      "library package name",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionCvesRequest.version":           "base version in use",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionCvesRequest.subversion_handle": "opaque subversion handle",
	"chainguard.platform.libraries.v2beta1.ListUsedLibraryVersionCvesRequest.page_token":        "keyset token over severity and CVE id",

	"chainguard.platform.libraries.v2beta1.ListPatchLinesRequest.parent":        "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListPatchLinesRequest.package_names": "library package names",

	"chainguard.platform.libraries.v2beta1.ListPatchLineLibrariesRequest.parent":     "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListPatchLineLibrariesRequest.query":      "library name substring",
	"chainguard.platform.libraries.v2beta1.ListPatchLineLibrariesRequest.page_token": "keyset token over lowercased name, ecosystem and name",

	"chainguard.platform.libraries.v2beta1.ListPublishedSubversionsRequest.parent":       "organization UIDP",
	"chainguard.platform.libraries.v2beta1.ListPublishedSubversionsRequest.package_name": "library package name",
	"chainguard.platform.libraries.v2beta1.ListPublishedSubversionsRequest.versions":     "base version strings, never a subversion",
}

// Test_LibrariesUsage_NoRequestTakesASubversionString pins the contract half
// of "no subversion string travels in a request": no HTTP binding of the
// service has a path variable or a body, so every request field is a query
// parameter, and every string field of every request message is one of the
// fields listed in requestStringFields.
func Test_LibrariesUsage_NoRequestTakesASubversionString(t *testing.T) {
	svc := v2beta1.File_chainguard_platform_libraries_v2beta1_libraries_usage_proto.Services().ByName("LibrariesUsageService")
	if svc == nil {
		t.Fatal("LibrariesUsageService is not in libraries_usage.proto")
	}
	if got := svc.Methods().Len(); got != 6 {
		t.Errorf("LibrariesUsageService has %d methods, want 6", got)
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

		walkStringFields(m.Input(), map[protoreflect.FullName]struct{}{}, func(f protoreflect.FieldDescriptor) {
			seen[f.FullName()] = struct{}{}
			if _, ok := requestStringFields[f.FullName()]; !ok {
				t.Errorf("%s: string field %s is not a reviewed request field; a subversion travels only as subversion_handle", m.Name(), f.FullName())
			}
			if strings.Contains(string(f.Name()), "subversion") && f.Name() != "subversion_handle" {
				t.Errorf("%s: field %s names a subversion without being its handle", m.Name(), f.FullName())
			}
		})
	}
	for name := range requestStringFields {
		if _, ok := seen[name]; !ok {
			t.Errorf("requestStringFields lists %s, which no request has", name)
		}
	}
}

// walkStringFields calls fn for every string field of md and of the messages
// it holds.
func walkStringFields(md protoreflect.MessageDescriptor, visited map[protoreflect.FullName]struct{}, fn func(protoreflect.FieldDescriptor)) {
	if _, ok := visited[md.FullName()]; ok {
		return
	}
	visited[md.FullName()] = struct{}{}
	for i := range md.Fields().Len() {
		f := md.Fields().Get(i)
		switch {
		case f.Kind() == protoreflect.StringKind || f.Kind() == protoreflect.BytesKind:
			fn(f)
		case f.Message() != nil:
			walkStringFields(f.Message(), visited, fn)
		}
	}
}
