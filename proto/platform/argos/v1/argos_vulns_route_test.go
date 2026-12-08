/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/testing/protocmp"

	argosv1 "chainguard.dev/sdk/proto/platform/argos/v1"
)

type recordingVulns struct {
	argosv1.UnimplementedArgosVulnsServer
	got *argosv1.ListOrgVulnsRequest
}

func (s *recordingVulns) ListForOrg(_ context.Context, req *argosv1.ListOrgVulnsRequest) (*argosv1.VulnList, error) {
	s.got = req
	return &argosv1.VulnList{}, nil
}

// TestListForOrgPostCarriesEvents pins the POST binding: a REST client sends
// filter.events in the body, which the GET form's query string can't carry.
func TestListForOrgPostCarriesEvents(t *testing.T) {
	const parent = "720909c9eedf7fb2a1b2c3d4e5f6a7b8c9d0e1f2"
	srv := &recordingVulns{}
	mux := runtime.NewServeMux()
	if err := argosv1.RegisterArgosVulnsHandlerServer(t.Context(), mux, srv); err != nil {
		t.Fatalf("RegisterArgosVulnsHandlerServer: %v", err)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/argos/v1/orgs/"+parent+"/vulns:list",
		strings.NewReader(`{"filter":{"events":[{"eventType":"CGP_EVENT_TYPE_REMEDIATION_AVAILABLE"}]},"pageSize":1}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got = %d, want = %d (%s)", rec.Code, http.StatusOK, rec.Body)
	}
	want := &argosv1.ListOrgVulnsRequest{
		Parent:   parent,
		PageSize: 1,
		Filter: &argosv1.VulnFilter{Events: []*argosv1.EventCondition{{
			EventType: argosv1.CGPEventType_CGP_EVENT_TYPE_REMEDIATION_AVAILABLE,
		}}},
	}
	if diff := cmp.Diff(want, srv.got, protocmp.Transform()); diff != "" {
		t.Errorf("request (-want, +got):\n%s", diff)
	}
}
