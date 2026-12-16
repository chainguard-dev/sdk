/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package test

import (
	"context"
	"fmt"

	policies "chainguard.dev/sdk/proto/platform/policies/v1"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ policies.Clients = (*MockPoliciesClients)(nil)

type MockPoliciesClients struct {
	PoliciesOnClient  MockPoliciesClient
	BindingsOnClient  MockBindingsClient
	DecisionsOnClient MockDecisionsClient
	OverridesOnClient MockOverridesClient
	WaiversOnClient   MockWaiversClient

	OnClose error
}

func (m MockPoliciesClients) Policies() policies.PoliciesClient {
	return &m.PoliciesOnClient
}

func (m MockPoliciesClients) Bindings() policies.BindingsClient {
	return &m.BindingsOnClient
}

func (m MockPoliciesClients) Decisions() policies.DecisionsClient {
	return &m.DecisionsOnClient
}

func (m MockPoliciesClients) Overrides() policies.OverridesClient {
	return &m.OverridesOnClient
}

func (m MockPoliciesClients) Waivers() policies.WaiversClient {
	return &m.WaiversOnClient
}

func (m MockPoliciesClients) Close() error {
	return m.OnClose
}

// MockPoliciesClient mocks the Policies service.
var _ policies.PoliciesClient = (*MockPoliciesClient)(nil)

type MockPoliciesClient struct {
	policies.PoliciesClient

	OnCreatePolicy      []OnCreatePolicy
	OnUpdatePolicy      []OnUpdatePolicy
	OnListPolicies      []OnListPolicies
	OnDeletePolicy      []OnDeletePolicy
	OnValidatePolicy    []OnValidatePolicy
	OnCheck             []OnCheck
	OnListResourceTypes []OnListResourceTypes
}

type OnListResourceTypes struct {
	Given    *policies.ListResourceTypesRequest
	Response *policies.ListResourceTypesResponse
	Error    error
}

type OnCheck struct {
	Given    *policies.CheckRequest
	Response *policies.CheckResponse
	Error    error
}

type OnCreatePolicy struct {
	Given   *policies.CreatePolicyRequest
	Created *policies.Policy
	Error   error
}

type OnValidatePolicy struct {
	Given    *policies.ValidatePolicyRequest
	Response *policies.ValidatePolicyResponse
	Error    error
}

type OnUpdatePolicy struct {
	Given   *policies.Policy
	Updated *policies.Policy
	Error   error
}

type OnListPolicies struct {
	Given *policies.PolicyFilter
	List  *policies.PolicyList
	Error error
}

type OnDeletePolicy struct {
	Given *policies.DeletePolicyRequest
	Error error
}

func (m *MockPoliciesClient) CreatePolicy(_ context.Context, given *policies.CreatePolicyRequest, _ ...grpc.CallOption) (*policies.Policy, error) {
	for _, o := range m.OnCreatePolicy {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Created, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) UpdatePolicy(_ context.Context, given *policies.Policy, _ ...grpc.CallOption) (*policies.Policy, error) {
	for _, o := range m.OnUpdatePolicy {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Updated, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) ListPolicies(_ context.Context, given *policies.PolicyFilter, _ ...grpc.CallOption) (*policies.PolicyList, error) {
	for _, o := range m.OnListPolicies {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) DeletePolicy(_ context.Context, given *policies.DeletePolicyRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	for _, o := range m.OnDeletePolicy {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return &emptypb.Empty{}, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) ValidatePolicy(_ context.Context, given *policies.ValidatePolicyRequest, _ ...grpc.CallOption) (*policies.ValidatePolicyResponse, error) {
	for _, o := range m.OnValidatePolicy {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Response, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) Check(_ context.Context, given *policies.CheckRequest, _ ...grpc.CallOption) (*policies.CheckResponse, error) {
	for _, o := range m.OnCheck {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Response, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockPoliciesClient) ListResourceTypes(_ context.Context, given *policies.ListResourceTypesRequest, _ ...grpc.CallOption) (*policies.ListResourceTypesResponse, error) {
	for _, o := range m.OnListResourceTypes {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Response, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

// MockDecisionsClient mocks the Decisions service.
var _ policies.DecisionsClient = (*MockDecisionsClient)(nil)

type MockDecisionsClient struct {
	policies.DecisionsClient

	OnListDecisions []OnListDecisions
}

type OnListDecisions struct {
	Given *policies.DecisionFilter
	List  *policies.DecisionList
	Error error
}

func (m *MockDecisionsClient) ListDecisions(_ context.Context, given *policies.DecisionFilter, _ ...grpc.CallOption) (*policies.DecisionList, error) {
	for _, o := range m.OnListDecisions {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

// MockBindingsClient mocks the Bindings service.
var _ policies.BindingsClient = (*MockBindingsClient)(nil)

type MockBindingsClient struct {
	policies.BindingsClient

	OnCreateBinding []OnCreateBinding
	OnUpdateBinding []OnUpdateBinding
	OnListBindings  []OnListBindings
	OnCountBindings []OnCountBindings
	OnDeleteBinding []OnDeleteBinding
}

type OnCreateBinding struct {
	Given   *policies.CreateBindingRequest
	Created *policies.Binding
	Error   error
}

type OnUpdateBinding struct {
	Given   *policies.Binding
	Updated *policies.Binding
	Error   error
}

type OnListBindings struct {
	Given *policies.BindingFilter
	List  *policies.BindingList
	Error error
}

type OnCountBindings struct {
	Given *policies.BindingCountFilter
	List  *policies.BindingCountList
	Error error
}

type OnDeleteBinding struct {
	Given *policies.DeleteBindingRequest
	Error error
}

func (m *MockBindingsClient) CreateBinding(_ context.Context, given *policies.CreateBindingRequest, _ ...grpc.CallOption) (*policies.Binding, error) {
	for _, o := range m.OnCreateBinding {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Created, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockBindingsClient) UpdateBinding(_ context.Context, given *policies.Binding, _ ...grpc.CallOption) (*policies.Binding, error) {
	for _, o := range m.OnUpdateBinding {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Updated, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockBindingsClient) ListBindings(_ context.Context, given *policies.BindingFilter, _ ...grpc.CallOption) (*policies.BindingList, error) {
	for _, o := range m.OnListBindings {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockBindingsClient) CountBindings(_ context.Context, given *policies.BindingCountFilter, _ ...grpc.CallOption) (*policies.BindingCountList, error) {
	for _, o := range m.OnCountBindings {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockBindingsClient) DeleteBinding(_ context.Context, given *policies.DeleteBindingRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	for _, o := range m.OnDeleteBinding {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return &emptypb.Empty{}, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

// MockOverridesClient mocks the Overrides service.
var _ policies.OverridesClient = (*MockOverridesClient)(nil)

type MockOverridesClient struct {
	policies.OverridesClient

	OnCreateOverride []OnCreateOverride
	OnListOverrides  []OnListOverrides
	OnUpdateOverride []OnUpdateOverride
	OnDeleteOverride []OnDeleteOverride
}

type OnCreateOverride struct {
	Given   *policies.CreateOverrideRequest
	Created *policies.Override
	Error   error
}

type OnListOverrides struct {
	Given *policies.OverrideFilter
	List  *policies.OverrideList
	Error error
}

type OnUpdateOverride struct {
	Given   *policies.UpdateOverrideRequest
	Updated *policies.Override
	Error   error
}

type OnDeleteOverride struct {
	Given *policies.DeleteOverrideRequest
	Error error
}

func (m *MockOverridesClient) CreateOverride(_ context.Context, given *policies.CreateOverrideRequest, _ ...grpc.CallOption) (*policies.Override, error) {
	for _, o := range m.OnCreateOverride {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Created, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockOverridesClient) ListOverrides(_ context.Context, given *policies.OverrideFilter, _ ...grpc.CallOption) (*policies.OverrideList, error) {
	for _, o := range m.OnListOverrides {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockOverridesClient) UpdateOverride(_ context.Context, given *policies.UpdateOverrideRequest, _ ...grpc.CallOption) (*policies.Override, error) {
	for _, o := range m.OnUpdateOverride {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Updated, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockOverridesClient) DeleteOverride(_ context.Context, given *policies.DeleteOverrideRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	for _, o := range m.OnDeleteOverride {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return &emptypb.Empty{}, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

// MockWaiversClient mocks the Waivers service.
var _ policies.WaiversClient = (*MockWaiversClient)(nil)

type MockWaiversClient struct {
	policies.WaiversClient

	OnCreateWaiver  []OnCreateWaiver
	OnGetWaiver     []OnGetWaiver
	OnListWaivers   []OnListWaivers
	OnCancelWaiver  []OnCancelWaiver
	OnApproveWaiver []OnApproveWaiver
	OnDenyWaiver    []OnDenyWaiver
}

type OnCreateWaiver struct {
	Given   *policies.CreateWaiverRequest
	Created *policies.Waiver
	Error   error
}

type OnGetWaiver struct {
	Given  *policies.GetWaiverRequest
	Waiver *policies.Waiver
	Error  error
}

type OnListWaivers struct {
	Given *policies.WaiverFilter
	List  *policies.WaiverList
	Error error
}

type OnCancelWaiver struct {
	Given  *policies.CancelWaiverRequest
	Waiver *policies.Waiver
	Error  error
}

type OnApproveWaiver struct {
	Given  *policies.ApproveWaiverRequest
	Waiver *policies.Waiver
	Error  error
}

type OnDenyWaiver struct {
	Given  *policies.DenyWaiverRequest
	Waiver *policies.Waiver
	Error  error
}

func (m *MockWaiversClient) CreateWaiver(_ context.Context, given *policies.CreateWaiverRequest, _ ...grpc.CallOption) (*policies.Waiver, error) {
	for _, o := range m.OnCreateWaiver {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Created, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockWaiversClient) GetWaiver(_ context.Context, given *policies.GetWaiverRequest, _ ...grpc.CallOption) (*policies.Waiver, error) {
	for _, o := range m.OnGetWaiver {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Waiver, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockWaiversClient) ListWaivers(_ context.Context, given *policies.WaiverFilter, _ ...grpc.CallOption) (*policies.WaiverList, error) {
	for _, o := range m.OnListWaivers {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.List, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockWaiversClient) CancelWaiver(_ context.Context, given *policies.CancelWaiverRequest, _ ...grpc.CallOption) (*policies.Waiver, error) {
	for _, o := range m.OnCancelWaiver {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Waiver, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockWaiversClient) ApproveWaiver(_ context.Context, given *policies.ApproveWaiverRequest, _ ...grpc.CallOption) (*policies.Waiver, error) {
	for _, o := range m.OnApproveWaiver {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Waiver, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}

func (m *MockWaiversClient) DenyWaiver(_ context.Context, given *policies.DenyWaiverRequest, _ ...grpc.CallOption) (*policies.Waiver, error) {
	for _, o := range m.OnDenyWaiver {
		if cmp.Equal(o.Given, given, protocmp.Transform()) {
			return o.Waiver, o.Error
		}
	}
	return nil, fmt.Errorf("mock not found for %v", given)
}
