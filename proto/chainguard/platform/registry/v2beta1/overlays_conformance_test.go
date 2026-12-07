/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

// Spec-conformance harness for containers/openspec/specs/custom-assembly/
// overlay-api/spec.md.
// Test_Conformance_GatewayRouteOrder pins gateway dispatch: the
// /registry/v2beta1/overlayBindings/... routes are a distinct literal
// prefix from /registry/v2beta1/overlays/..., so the overlay routes'
// {uid=**}/{parent=**} wildcards can never swallow them regardless of
// registration order.
// Exercises the invariants deliverable at the SDK layer: the RPC surface
// (CRUD plus the mask-carrying update RPCs), the full custom-overlay
// payload shape (packages-only is enforced by server validation, not
// schema), the no-inline-content binding shape, and gateway dispatch.
package v2beta1

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/emptypb"
)

func overlaysService(t *testing.T) protoreflect.ServiceDescriptor {
	t.Helper()
	sd := File_chainguard_platform_registry_v2beta1_overlays_proto.Services().ByName("OverlaysService")
	if sd == nil {
		t.Fatal("OverlaysService not found")
	}
	return sd
}

func overlayBindingsService(t *testing.T) protoreflect.ServiceDescriptor {
	t.Helper()
	sd := File_chainguard_platform_registry_v2beta1_overlay_bindings_proto.Services().ByName("OverlayBindingsService")
	if sd == nil {
		t.Fatal("OverlayBindingsService not found")
	}
	return sd
}

// Requirement: Overlay lifecycle / Binding lifecycle / updates — each
// service's RPC set is exactly CRUD plus its update RPC, and each update
// request carries the resource plus an optional update_mask (AIP-134).
func Test_Conformance_RPCSurface(t *testing.T) {
	for _, tc := range []struct {
		sd   protoreflect.ServiceDescriptor
		want []string
	}{
		{overlaysService(t), []string{"CreateOverlay", "GetOverlay", "ListOverlays", "UpdateOverlay", "DeleteOverlay", "ListOverlayRevisions", "GetOverlayRevision", "RollbackOverlay"}},
		{overlayBindingsService(t), []string{"CreateOverlayBinding", "GetOverlayBinding", "ListOverlayBindings", "UpdateOverlayBinding", "DeleteOverlayBinding"}},
	} {
		t.Run(string(tc.sd.Name()), func(t *testing.T) {
			got := make([]string, 0, tc.sd.Methods().Len())
			for i := range tc.sd.Methods().Len() {
				got = append(got, string(tc.sd.Methods().Get(i).Name()))
			}
			want := slices.Clone(tc.want)
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(want, got) {
				t.Errorf("RPC surface: got = %v, want = %v", got, want)
			}
		})
	}

	for _, tc := range []struct {
		desc     string
		req      proto.Message
		resource protoreflect.Name
	}{
		{"UpdateOverlayRequest", &UpdateOverlayRequest{}, "overlay"},
		{"UpdateOverlayBindingRequest", &UpdateOverlayBindingRequest{}, "overlay_binding"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			fields := tc.req.ProtoReflect().Descriptor().Fields()
			if fields.ByName(tc.resource) == nil {
				t.Errorf("%s missing resource field %q", tc.desc, tc.resource)
			}
			mask := fields.ByName("update_mask")
			if mask == nil {
				t.Fatalf("%s missing update_mask", tc.desc)
			}
			if got, want := mask.Message().FullName(), protoreflect.FullName("google.protobuf.FieldMask"); got != want {
				t.Errorf("update_mask type: got = %v, want = %v", got, want)
			}
			if fb := proto.GetExtension(mask.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior); !slices.Contains(fb, annotations.FieldBehavior_OPTIONAL) {
				t.Errorf("update_mask field_behavior: got = %v, want OPTIONAL", fb)
			}
		})
	}
}

// Requirement: Full custom-overlay payload, packages-only by validation —
// the Overlay payload is a config field of exactly the CustomOverlay type
// Repo.custom_overlay uses (type identity is what makes a later
// relaxation a validation change, not a wire change). There is no binding
// reverse lookup on the overlay: attachments are found via
// ListOverlayBindings filtered to an overlay.
func Test_Conformance_PayloadShape(t *testing.T) {
	overlay := (&Overlay{}).ProtoReflect().Descriptor()
	fields := make([]string, 0, overlay.Fields().Len())
	for i := range overlay.Fields().Len() {
		fields = append(fields, string(overlay.Fields().Get(i).Name()))
	}
	slices.Sort(fields)
	if want := []string{"config", "name", "revision", "uid"}; !slices.Equal(fields, want) {
		t.Errorf("Overlay fields: got = %v, want = %v", fields, want)
	}

	config := overlay.Fields().ByName("config")
	if config == nil || config.Kind() != protoreflect.MessageKind {
		t.Fatal("Overlay.config must be a message field")
	}
	repoOverlay := (&Repo{}).ProtoReflect().Descriptor().Fields().ByName("custom_overlay")
	if got, want := config.Message().FullName(), repoOverlay.Message().FullName(); got != want {
		t.Errorf("Overlay.config type: got = %v, want = %v (the same shape as Repo.custom_overlay)", got, want)
	}
	if fb := proto.GetExtension(config.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior); !slices.Contains(fb, annotations.FieldBehavior_REQUIRED) {
		t.Errorf("Overlay.config field_behavior: got = %v, want REQUIRED", fb)
	}
}

// Requirement: Binding lifecycle — one repo per binding (or every repo
// in the organization when all_repos is set), overlay referenced by a
// plain string (UIDP or name), a tag_selector carrying the matching
// mode + payload, and no inline-content field of any kind.
func Test_Conformance_BindingShape(t *testing.T) {
	create := (&CreateOverlayBindingRequest{}).ProtoReflect().Descriptor()
	fields := make([]string, 0, create.Fields().Len())
	for i := range create.Fields().Len() {
		fields = append(fields, string(create.Fields().Get(i).Name()))
	}
	slices.Sort(fields)
	if want := []string{"all_repos", "overlay", "parent", "tag_selector"}; !slices.Equal(fields, want) {
		t.Errorf("CreateOverlayBindingRequest fields: got = %v, want = %v", fields, want)
	}
	if fd := create.Fields().ByName("overlay"); fd.Kind() != protoreflect.StringKind {
		t.Error("CreateOverlayBindingRequest.overlay must be a plain string reference — inline content is unrepresentable")
	}

	// Audit-complete shapes: binding embeds the overlay, its repo (or
	// the all_repos marker), and the tag_selector; the list request
	// narrows by scope and by overlay.
	att := (&OverlayBinding{}).ProtoReflect().Descriptor()
	attFields := make([]string, 0, att.Fields().Len())
	for i := range att.Fields().Len() {
		attFields = append(attFields, string(att.Fields().Get(i).Name()))
	}
	slices.Sort(attFields)
	if want := []string{"all_repos", "overlay", "repo", "tag_selector", "uid"}; !slices.Equal(attFields, want) {
		t.Errorf("OverlayBinding fields: got = %v, want = %v", attFields, want)
	}

	// TagSelector shape: three fields (kind, tags, variant_type) with
	// the KIND_UNSPECIFIED / VARIANT_TYPE_UNSPECIFIED zero values
	// required by AIP-126 for extensible enums.
	sel := (&TagSelector{}).ProtoReflect().Descriptor()
	selFields := make([]string, 0, sel.Fields().Len())
	for i := range sel.Fields().Len() {
		selFields = append(selFields, string(sel.Fields().Get(i).Name()))
	}
	slices.Sort(selFields)
	if want := []string{"kind", "tags", "variant_type"}; !slices.Equal(selFields, want) {
		t.Errorf("TagSelector fields: got = %v, want = %v", selFields, want)
	}

	list := (&ListOverlayBindingsRequest{}).ProtoReflect().Descriptor()
	for _, name := range []string{"uidp", "overlay"} {
		if list.Fields().ByName(protoreflect.Name(name)) == nil {
			t.Errorf("ListOverlayBindingsRequest missing field %q", name)
		}
	}
}

// routeRecorder records which RPC the gateway dispatched to.
type routeRecorder struct {
	UnimplementedOverlaysServiceServer
	UnimplementedOverlayBindingsServiceServer
	method string
	uid    string
}

func (r *routeRecorder) CreateOverlay(_ context.Context, req *CreateOverlayRequest) (*Overlay, error) {
	r.method, r.uid = "CreateOverlay", req.GetParent()
	return &Overlay{}, nil
}

func (r *routeRecorder) GetOverlay(_ context.Context, req *GetOverlayRequest) (*Overlay, error) {
	r.method, r.uid = "GetOverlay", req.GetUid()
	return &Overlay{}, nil
}

func (r *routeRecorder) ListOverlays(context.Context, *ListOverlaysRequest) (*ListOverlaysResponse, error) {
	r.method, r.uid = "ListOverlays", ""
	return &ListOverlaysResponse{}, nil
}

func (r *routeRecorder) UpdateOverlay(_ context.Context, req *UpdateOverlayRequest) (*Overlay, error) {
	r.method, r.uid = "UpdateOverlay", req.GetOverlay().GetUid()
	return &Overlay{}, nil
}

func (r *routeRecorder) DeleteOverlay(_ context.Context, req *DeleteOverlayRequest) (*emptypb.Empty, error) {
	r.method, r.uid = "DeleteOverlay", req.GetUid()
	return &emptypb.Empty{}, nil
}

func (r *routeRecorder) ListOverlayRevisions(_ context.Context, req *ListOverlayRevisionsRequest) (*ListOverlayRevisionsResponse, error) {
	r.method, r.uid = "ListOverlayRevisions", req.GetUid()
	return &ListOverlayRevisionsResponse{}, nil
}

func (r *routeRecorder) GetOverlayRevision(_ context.Context, req *GetOverlayRevisionRequest) (*OverlayRevision, error) {
	r.method, r.uid = "GetOverlayRevision", req.GetUid()
	return &OverlayRevision{}, nil
}

func (r *routeRecorder) RollbackOverlay(_ context.Context, req *RollbackOverlayRequest) (*Overlay, error) {
	r.method, r.uid = "RollbackOverlay", req.GetUid()
	return &Overlay{}, nil
}

func (r *routeRecorder) CreateOverlayBinding(_ context.Context, req *CreateOverlayBindingRequest) (*OverlayBinding, error) {
	r.method, r.uid = "CreateOverlayBinding", req.GetParent()
	return &OverlayBinding{}, nil
}

func (r *routeRecorder) GetOverlayBinding(_ context.Context, req *GetOverlayBindingRequest) (*OverlayBinding, error) {
	r.method, r.uid = "GetOverlayBinding", req.GetUid()
	return &OverlayBinding{}, nil
}

func (r *routeRecorder) ListOverlayBindings(context.Context, *ListOverlayBindingsRequest) (*ListOverlayBindingsResponse, error) {
	r.method, r.uid = "ListOverlayBindings", ""
	return &ListOverlayBindingsResponse{}, nil
}

func (r *routeRecorder) UpdateOverlayBinding(_ context.Context, req *UpdateOverlayBindingRequest) (*OverlayBinding, error) {
	r.method, r.uid = "UpdateOverlayBinding", req.GetOverlayBinding().GetUid()
	return &OverlayBinding{}, nil
}

func (r *routeRecorder) DeleteOverlayBinding(_ context.Context, req *DeleteOverlayBindingRequest) (*emptypb.Empty, error) {
	r.method, r.uid = "DeleteOverlayBinding", req.GetUid()
	return &emptypb.Empty{}, nil
}

// The gateway must route /overlayBindings/... to binding RPCs and
// /overlays/... to overlay RPCs; the distinct collection prefixes make
// dispatch independent of registration order.
func Test_Conformance_GatewayRouteOrder(t *testing.T) {
	rec := &routeRecorder{}
	mux := runtime.NewServeMux()
	// Registration order is the invariant: overlays first, bindings second.
	if err := RegisterOverlaysServiceHandlerServer(t.Context(), mux, rec); err != nil {
		t.Fatalf("RegisterOverlaysServiceHandlerServer: %v", err)
	}
	if err := RegisterOverlayBindingsServiceHandlerServer(t.Context(), mux, rec); err != nil {
		t.Fatalf("RegisterOverlayBindingsServiceHandlerServer: %v", err)
	}

	for _, tc := range []struct {
		verb, path, body string
		wantMethod       string
		wantUID          string
	}{
		{"GET", "/registry/v2beta1/overlayBindings", "", "ListOverlayBindings", ""},
		{"GET", "/registry/v2beta1/overlayBindings/org/repo/att", "", "GetOverlayBinding", "org/repo/att"},
		{"DELETE", "/registry/v2beta1/overlayBindings/org/repo/att", "", "DeleteOverlayBinding", "org/repo/att"},
		{"POST", "/registry/v2beta1/overlayBindings/org/repo", `{"overlay":"debug-tools","tags":["latest"]}`, "CreateOverlayBinding", "org/repo"},
		{"PATCH", "/registry/v2beta1/overlayBindings/org/repo/att", `{"tag_selector":{"kind":"KIND_ALL"}}`, "UpdateOverlayBinding", "org/repo/att"},
		{"GET", "/registry/v2beta1/overlays", "", "ListOverlays", ""},
		{"GET", "/registry/v2beta1/overlays/org/ovl", "", "GetOverlay", "org/ovl"},
		{"DELETE", "/registry/v2beta1/overlays/org/ovl", "", "DeleteOverlay", "org/ovl"},
		{"POST", "/registry/v2beta1/overlays/org", `{"name":"n"}`, "CreateOverlay", "org"},
		{"PATCH", "/registry/v2beta1/overlays/org/ovl", `{"name":"n"}`, "UpdateOverlay", "org/ovl"},
		// Custom verbs bind before the {uid=**} wildcard swallows them.
		{"GET", "/registry/v2beta1/overlays/org/ovl:listOverlayRevisions", "", "ListOverlayRevisions", "org/ovl"},
		{"GET", "/registry/v2beta1/overlays/org/ovl:getOverlayRevision?revision=2", "", "GetOverlayRevision", "org/ovl"},
		{"POST", "/registry/v2beta1/overlays/org/ovl:rollbackOverlay", `{"revision":2}`, "RollbackOverlay", "org/ovl"},
	} {
		t.Run(tc.verb+" "+tc.path, func(t *testing.T) {
			*rec = routeRecorder{}
			req := httptest.NewRequest(tc.verb, tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if rec.method != tc.wantMethod {
				t.Fatalf("routed to %q (status %d), want %q", rec.method, w.Code, tc.wantMethod)
			}
			if rec.uid != tc.wantUID {
				t.Errorf("bound uid: got = %q, want = %q", rec.uid, tc.wantUID)
			}
		})
	}
}
