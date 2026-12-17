/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
)

// routedWaivers records which RPC the gateway routed a request to, and the id
// or parent it parsed from the path.
type routedWaivers struct {
	UnimplementedWaiversServer

	method string
	id     string
}

func (r *routedWaivers) CreateWaiver(_ context.Context, req *CreateWaiverRequest) (*Waiver, error) {
	r.method, r.id = "CreateWaiver", req.GetParentId()
	return &Waiver{}, nil
}

func (r *routedWaivers) GetWaiver(_ context.Context, req *GetWaiverRequest) (*Waiver, error) {
	r.method, r.id = "GetWaiver", req.GetId()
	return &Waiver{}, nil
}

func (r *routedWaivers) ListWaivers(context.Context, *WaiverFilter) (*WaiverList, error) {
	r.method = "ListWaivers"
	return &WaiverList{}, nil
}

func (r *routedWaivers) CancelWaiver(_ context.Context, req *CancelWaiverRequest) (*Waiver, error) {
	r.method, r.id = "CancelWaiver", req.GetId()
	return &Waiver{}, nil
}

func (r *routedWaivers) ApproveWaiver(_ context.Context, req *ApproveWaiverRequest) (*Waiver, error) {
	r.method, r.id = "ApproveWaiver", req.GetId()
	return &Waiver{}, nil
}

func (r *routedWaivers) DenyWaiver(_ context.Context, req *DenyWaiverRequest) (*Waiver, error) {
	r.method, r.id = "DenyWaiver", req.GetId()
	return &Waiver{}, nil
}

// TestWaiversHTTPRoutes pins the REST routes. Create's
// POST /waivers/{parent_id=**} also matches a path ending in ":cancel", so a
// gateway that ignored the verb would file a waiver under a parent named
// "<org>/<waiver>:cancel" instead of cancelling one.
func TestWaiversHTTPRoutes(t *testing.T) {
	const (
		org    = "0123456789abcdef0123456789abcdef01234567"
		waiver = org + "/fedcba9876543210"
	)
	for _, tt := range []struct {
		name       string
		httpMethod string
		path       string
		wantMethod string
		wantID     string
	}{{
		name:       "create",
		httpMethod: http.MethodPost,
		path:       "/policies/v1/waivers/" + org,
		wantMethod: "CreateWaiver",
		wantID:     org,
	}, {
		name:       "get",
		httpMethod: http.MethodGet,
		path:       "/policies/v1/waivers/" + waiver,
		wantMethod: "GetWaiver",
		wantID:     waiver,
	}, {
		name:       "list",
		httpMethod: http.MethodGet,
		path:       "/policies/v1/waivers",
		wantMethod: "ListWaivers",
	}, {
		name:       "cancel",
		httpMethod: http.MethodPost,
		path:       "/policies/v1/waivers/" + waiver + ":cancel",
		wantMethod: "CancelWaiver",
		wantID:     waiver,
	}, {
		name:       "approve",
		httpMethod: http.MethodPost,
		path:       "/policies/v1/waivers/" + waiver + ":approve",
		wantMethod: "ApproveWaiver",
		wantID:     waiver,
	}, {
		name:       "deny",
		httpMethod: http.MethodPost,
		path:       "/policies/v1/waivers/" + waiver + ":deny",
		wantMethod: "DenyWaiver",
		wantID:     waiver,
	}} {
		t.Run(tt.name, func(t *testing.T) {
			srv := &routedWaivers{}
			mux := runtime.NewServeMux()
			if err := RegisterWaiversHandlerServer(t.Context(), mux, srv); err != nil {
				t.Fatalf("RegisterWaiversHandlerServer: %v", err)
			}

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tt.httpMethod, tt.path, strings.NewReader("{}")))

			if rec.Code != http.StatusOK {
				t.Fatalf("status: got = %d, want = %d; body: %s", rec.Code, http.StatusOK, rec.Body)
			}
			if srv.method != tt.wantMethod {
				t.Errorf("method: got = %q, want = %q", srv.method, tt.wantMethod)
			}
			if srv.id != tt.wantID {
				t.Errorf("id: got = %q, want = %q", srv.id, tt.wantID)
			}
		})
	}
}
