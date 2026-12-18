/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1

import (
	"slices"
	"testing"
	"time"

	"chainguard.dev/sdk/events"
	cgannotations "chainguard.dev/sdk/proto/annotations"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBinding_CloudEventsExtension(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		key    string
		want   string
		wantOk bool
	}{
		{
			name:   "group extension returns parent UIDP",
			id:     "abc123/def456/binding789",
			key:    "group",
			want:   "abc123/def456",
			wantOk: true,
		},
		{
			name:   "unknown extension returns false",
			id:     "abc123/def456/binding789",
			key:    "unknown",
			want:   "",
			wantOk: false,
		},
		{
			name:   "group extension with empty id",
			id:     "",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
		{
			name:   "group extension with single segment id",
			id:     "abc123",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Binding{Id: tt.id}
			got, ok := b.CloudEventsExtension(tt.key)
			if ok != tt.wantOk {
				t.Errorf("CloudEventsExtension() ok = %v, want = %v", ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("CloudEventsExtension() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestBinding_CloudEventsSubject(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "non-empty id",
			id:   "abc123/def456/binding789",
			want: "abc123/def456/binding789",
		},
		{
			name: "empty id",
			id:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Binding{Id: tt.id}
			if got := b.CloudEventsSubject(); got != tt.want {
				t.Errorf("CloudEventsSubject() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestOverride_CloudEventsExtension(t *testing.T) {
	o := &Override{Id: "abc123/def456/override789"}

	got, ok := o.CloudEventsExtension("group")
	if !ok {
		t.Error("CloudEventsExtension(group) ok = false, want = true")
	}
	if want := "abc123/def456"; got != want {
		t.Errorf("CloudEventsExtension(group) = %q, want = %q", got, want)
	}

	if _, ok := o.CloudEventsExtension("unknown"); ok {
		t.Error("CloudEventsExtension(unknown) ok = true, want = false")
	}

	if got, want := o.CloudEventsSubject(), "abc123/def456/override789"; got != want {
		t.Errorf("CloudEventsSubject() = %q, want = %q", got, want)
	}
}

func TestDeleteOverrideRequest_CloudEventsExtension(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		key    string
		want   string
		wantOk bool
	}{
		{
			name:   "group extension returns parent UIDP",
			id:     "abc123/def456/override789",
			key:    "group",
			want:   "abc123/def456",
			wantOk: true,
		},
		{
			name:   "unknown extension returns false",
			id:     "abc123/def456/override789",
			key:    "unknown",
			want:   "",
			wantOk: false,
		},
		{
			name:   "group extension with empty id",
			id:     "",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
		{
			name:   "group extension with single segment id",
			id:     "abc123",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeleteOverrideRequest{Id: tt.id}
			got, ok := req.CloudEventsExtension(tt.key)
			if ok != tt.wantOk {
				t.Errorf("CloudEventsExtension() ok = %v, want = %v", ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("CloudEventsExtension() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestDeleteOverrideRequest_CloudEventsSubject(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "non-empty id",
			id:   "abc123/def456/override789",
			want: "abc123/def456/override789",
		},
		{
			name: "empty id",
			id:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeleteOverrideRequest{Id: tt.id}
			if got := req.CloudEventsSubject(); got != tt.want {
				t.Errorf("CloudEventsSubject() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestDeleteBindingRequest_CloudEventsExtension(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		key    string
		want   string
		wantOk bool
	}{
		{
			name:   "group extension returns parent UIDP",
			id:     "abc123/def456/binding789",
			key:    "group",
			want:   "abc123/def456",
			wantOk: true,
		},
		{
			name:   "unknown extension returns false",
			id:     "abc123/def456/binding789",
			key:    "unknown",
			want:   "",
			wantOk: false,
		},
		{
			name:   "group extension with empty id",
			id:     "",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
		{
			name:   "group extension with single segment id",
			id:     "abc123",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeleteBindingRequest{Id: tt.id}
			got, ok := req.CloudEventsExtension(tt.key)
			if ok != tt.wantOk {
				t.Errorf("CloudEventsExtension() ok = %v, want = %v", ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("CloudEventsExtension() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestDeleteBindingRequest_CloudEventsSubject(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "non-empty id",
			id:   "abc123/def456/binding789",
			want: "abc123/def456/binding789",
		},
		{
			name: "empty id",
			id:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeleteBindingRequest{Id: tt.id}
			if got := req.CloudEventsSubject(); got != tt.want {
				t.Errorf("CloudEventsSubject() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestPolicy_CloudEventsExtension(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		key    string
		want   string
		wantOk bool
	}{
		{
			name:   "group extension returns parent UIDP",
			id:     "abc123/def456/policy789",
			key:    "group",
			want:   "abc123/def456",
			wantOk: true,
		},
		{
			name:   "unknown extension returns false",
			id:     "abc123/def456/policy789",
			key:    "unknown",
			want:   "",
			wantOk: false,
		},
		{
			name:   "group extension with empty id",
			id:     "",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
		{
			name:   "group extension with single segment id",
			id:     "abc123",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Policy{Id: tt.id}
			got, ok := p.CloudEventsExtension(tt.key)
			if ok != tt.wantOk {
				t.Errorf("CloudEventsExtension() ok = %v, want = %v", ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("CloudEventsExtension() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestPolicy_CloudEventsSubject(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "non-empty id",
			id:   "abc123/def456/policy789",
			want: "abc123/def456/policy789",
		},
		{
			name: "empty id",
			id:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Policy{Id: tt.id}
			if got := p.CloudEventsSubject(); got != tt.want {
				t.Errorf("CloudEventsSubject() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestDeletePolicyRequest_CloudEventsExtension(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		key    string
		want   string
		wantOk bool
	}{
		{
			name:   "group extension returns parent UIDP",
			id:     "abc123/def456/policy789",
			key:    "group",
			want:   "abc123/def456",
			wantOk: true,
		},
		{
			name:   "unknown extension returns false",
			id:     "abc123/def456/policy789",
			key:    "unknown",
			want:   "",
			wantOk: false,
		},
		{
			name:   "group extension with empty id",
			id:     "",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
		{
			name:   "group extension with single segment id",
			id:     "abc123",
			key:    "group",
			want:   "/",
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeletePolicyRequest{Id: tt.id}
			got, ok := req.CloudEventsExtension(tt.key)
			if ok != tt.wantOk {
				t.Errorf("CloudEventsExtension() ok = %v, want = %v", ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("CloudEventsExtension() = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestDeletePolicyRequest_CloudEventsSubject(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "non-empty id",
			id:   "abc123/def456/policy789",
			want: "abc123/def456/policy789",
		},
		{
			name: "empty id",
			id:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &DeletePolicyRequest{Id: tt.id}
			if got := req.CloudEventsSubject(); got != tt.want {
				t.Errorf("CloudEventsSubject() = %q, want = %q", got, tt.want)
			}
		})
	}
}

// annotationTest defines a test case for verifying proto event annotations.
type annotationTest struct {
	method   string
	wantType string
	wantExts []string
}

// getEventAttributes extracts EventAttributes from a proto method descriptor,
// failing the test if the annotation is missing.
func getEventAttributes(t *testing.T, sd protoreflect.ServiceDescriptor, methodName string) *cgannotations.EventAttributes {
	t.Helper()
	md := sd.Methods().ByName(protoreflect.Name(methodName))
	if md == nil {
		t.Fatalf("method %s not found in service %s", methodName, sd.FullName())
	}
	opts, ok := md.Options().(*descriptorpb.MethodOptions)
	if !ok || opts == nil {
		t.Fatalf("method %s has no options", methodName)
	}
	ext, ok := proto.GetExtension(opts, cgannotations.E_Events).(*cgannotations.EventAttributes)
	if !ok || ext == nil {
		t.Fatalf("method %s is missing chainguard.annotations.events", methodName)
	}
	return ext
}

func runAnnotationTests(t *testing.T, sd protoreflect.ServiceDescriptor, tests []annotationTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			ea := getEventAttributes(t, sd, tt.method)
			if ea.GetType() != tt.wantType {
				t.Errorf("type = %q, want %q", ea.GetType(), tt.wantType)
			}
			if ea.GetAudience() != cgannotations.EventAttributes_CUSTOMER {
				t.Errorf("audience = %v, want CUSTOMER", ea.GetAudience())
			}
			if !slices.Equal(ea.GetExtensions(), tt.wantExts) {
				t.Errorf("extensions = %v, want %v", ea.GetExtensions(), tt.wantExts)
			}
		})
	}
}

// TestPoliciesEventAnnotations locks in the proto-level event annotations on
// the Policies service: each mutating RPC declares the right type string,
// CUSTOMER audience, and ["group"] extension. A regression that drops or
// renames one of these annotations would silently stop emitting audit
// events; this catches it at build time.
func TestPoliciesEventAnnotations(t *testing.T) {
	sd := File_policies_platform_proto.Services().ByName("Policies")
	if sd == nil {
		t.Fatal("Policies service not found")
	}
	runAnnotationTests(t, sd, []annotationTest{{
		method:   "CreatePolicy",
		wantType: "dev.chainguard.api.policies.policies.created.v1",
		wantExts: []string{"group"},
	}, {
		method:   "UpdatePolicy",
		wantType: "dev.chainguard.api.policies.policies.updated.v1",
		wantExts: []string{"group"},
	}, {
		method:   "DeletePolicy",
		wantType: "dev.chainguard.api.policies.policies.deleted.v1",
		wantExts: []string{"group"},
	}})
}

// TestBindingsEventAnnotations is the matching regression guard for the
// Bindings service. The annotations were added in PR #41069; this test
// pins them in place so a future rename or removal is caught here.
func TestBindingsEventAnnotations(t *testing.T) {
	sd := File_policies_platform_proto.Services().ByName("Bindings")
	if sd == nil {
		t.Fatal("Bindings service not found")
	}
	runAnnotationTests(t, sd, []annotationTest{{
		method:   "CreateBinding",
		wantType: "dev.chainguard.api.policies.bindings.created.v1",
		wantExts: []string{"group"},
	}, {
		method:   "UpdateBinding",
		wantType: "dev.chainguard.api.policies.bindings.updated.v1",
		wantExts: []string{"group"},
	}, {
		method:   "DeleteBinding",
		wantType: "dev.chainguard.api.policies.bindings.deleted.v1",
		wantExts: []string{"group"},
	}})
}

// TestOverridesEventAnnotations is the matching regression guard for the
// Overrides service: a waiver being granted, changed or revoked is a
// security-sensitive state change, so every mutating RPC must keep emitting
// audit events.
func TestOverridesEventAnnotations(t *testing.T) {
	sd := File_policies_platform_proto.Services().ByName("Overrides")
	if sd == nil {
		t.Fatal("Overrides service not found")
	}
	runAnnotationTests(t, sd, []annotationTest{{
		method:   "CreateOverride",
		wantType: "dev.chainguard.api.policies.overrides.created.v1",
		wantExts: []string{"group"},
	}, {
		method:   "UpdateOverride",
		wantType: "dev.chainguard.api.policies.overrides.updated.v1",
		wantExts: []string{"group"},
	}, {
		method:   "DeleteOverride",
		wantType: "dev.chainguard.api.policies.overrides.deleted.v1",
		wantExts: []string{"group"},
	}})
}

func TestWaiver_CloudEventsExtension(t *testing.T) {
	w := &Waiver{Id: "abc123/waiver789"}

	got, ok := w.CloudEventsExtension("group")
	if !ok {
		t.Error("CloudEventsExtension(group) ok = false, want = true")
	}
	if want := "abc123"; got != want {
		t.Errorf("CloudEventsExtension(group) = %q, want = %q", got, want)
	}

	if _, ok := w.CloudEventsExtension("unknown"); ok {
		t.Error("CloudEventsExtension(unknown) ok = true, want = false")
	}

	if got, want := w.CloudEventsSubject(), "abc123/waiver789"; got != want {
		t.Errorf("CloudEventsSubject() = %q, want = %q", got, want)
	}
}

// TestWaiver_CloudEventsRedact checks what a waiver's events carry: the
// waiver, its artifact and its state and times, and none of who asked, why,
// or what each approver decided, which only GetWaiver's readers may see.
func TestWaiver_CloudEventsRedact(t *testing.T) {
	full := &Waiver{
		Id:             "abc123/waiver789",
		ArtifactId:     "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		ResourceType:   "registry.chainguard.dev/Repo@v1",
		State:          WaiverState_WAIVER_STATE_APPROVED,
		Duration:       durationpb.New(7 * 24 * time.Hour),
		TicketRef:      "CHG-1234",
		Source:         WaiverSource_WAIVER_SOURCE_BLOCK_MESSAGE,
		CreatedBy:      "abc123/requester",
		CreatedAt:      timestamppb.New(time.Unix(1893456000, 0)),
		ReasonCategory: WaiverReasonCategory_WAIVER_REASON_CATEGORY_FALSE_POSITIVE,
		Reason:         "The finding is in a test fixture",
		TimeoutAt:      timestamppb.New(time.Unix(1894060800, 0)),
		ClosedAt:       timestamppb.New(time.Unix(1893460000, 0)),
		Policies: []*WaiverPolicy{{
			PolicyId:  "abc123/policy1",
			Decision:  WaiverDecision_WAIVER_DECISION_APPROVED,
			DecidedBy: "abc123/approver",
			Reason:    "Confirmed with the security team",
		}},
		RepositoryId:         "abc123/repo456",
		PlatformImageDigests: []string{"sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
	}
	// Every field is set, so whoever adds a field to Waiver also decides here
	// whether its events carry it.
	m := full.ProtoReflect()
	for i := range m.Descriptor().Fields().Len() {
		if fd := m.Descriptor().Fields().Get(i); !m.Has(fd) {
			t.Fatalf("the fixture leaves %s unset", fd.Name())
		}
	}

	redactable, ok := any(full).(events.Redactable)
	if !ok {
		t.Fatal("Waiver does not implement events.Redactable, so its events carry the whole waiver")
	}
	want := &Waiver{
		Id:           full.Id,
		ArtifactId:   full.ArtifactId,
		ResourceType: full.ResourceType,
		State:        full.State,
		CreatedAt:    full.CreatedAt,
		TimeoutAt:    full.TimeoutAt,
		ClosedAt:     full.ClosedAt,
	}
	if diff := cmp.Diff(want, redactable.CloudEventsRedact(), protocmp.Transform()); diff != "" {
		t.Errorf("CloudEventsRedact() (-want, +got):\n%s", diff)
	}
}

// TestWaiversEventAnnotations guards the Waivers service's audit
// events: each RPC that changes a waiver's state must keep emitting one, and
// Get and List must emit none.
func TestWaiversEventAnnotations(t *testing.T) {
	sd := File_policies_platform_proto.Services().ByName("Waivers")
	if sd == nil {
		t.Fatal("Waivers service not found")
	}
	runAnnotationTests(t, sd, []annotationTest{{
		method:   "CreateWaiver",
		wantType: "dev.chainguard.api.policies.waivers.created.v1",
		wantExts: []string{"group"},
	}, {
		method:   "CancelWaiver",
		wantType: "dev.chainguard.api.policies.waivers.cancelled.v1",
		wantExts: []string{"group"},
	}, {
		method:   "ApproveWaiver",
		wantType: "dev.chainguard.api.policies.waivers.approved.v1",
		wantExts: []string{"group"},
	}, {
		method:   "DenyWaiver",
		wantType: "dev.chainguard.api.policies.waivers.denied.v1",
		wantExts: []string{"group"},
	}})

	for _, method := range []protoreflect.Name{"GetWaiver", "ListWaivers"} {
		md := sd.Methods().ByName(method)
		if md == nil {
			t.Fatalf("method %s not found in service %s", method, sd.FullName())
		}
		opts, ok := md.Options().(*descriptorpb.MethodOptions)
		if !ok || opts == nil {
			t.Fatalf("method %s has no options", method)
		}
		if proto.HasExtension(opts, cgannotations.E_Events) {
			t.Errorf("%s has an events annotation, want none", method)
		}
	}
}

// TestWaiver_CloudEventsRedactActor checks that waiver events leave out the
// caller, who is the requester or the approver.
func TestWaiver_CloudEventsRedactActor(t *testing.T) {
	r, ok := any(&Waiver{}).(events.ActorRedactable)
	if !ok {
		t.Fatal("*Waiver does not implement events.ActorRedactable")
	}
	if !r.CloudEventsRedactActor() {
		t.Error("CloudEventsRedactActor(): got = false, want = true")
	}
}
