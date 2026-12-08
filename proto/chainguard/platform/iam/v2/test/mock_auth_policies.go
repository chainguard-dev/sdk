/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/testing/protocmp"

	iam "chainguard.dev/sdk/proto/chainguard/platform/iam/v2"
	"chainguard.dev/sdk/proto/chainguard/platform/test"
)

var _ iam.AuthPoliciesServiceClient = (*MockAuthPoliciesServiceClient)(nil)

type MockAuthPoliciesServiceClient struct {
	iam.AuthPoliciesServiceClient
	T *testing.T

	OnGetAuthPolicy       []test.On[*iam.GetAuthPolicyRequest, *iam.AuthPolicy]
	OnUpdateAuthPolicy    []test.On[*iam.UpdateAuthPolicyRequest, *iam.AuthPolicy]
	OnSetBreakGlassAdmins []test.On[*iam.SetBreakGlassAdminsRequest, *iam.AuthPolicy]
	OnStartValidation     []test.On[*iam.StartValidationRequest, *iam.Validation]
	OnGetValidationStatus []test.On[*iam.GetValidationStatusRequest, *iam.Validation]
}

func (m MockAuthPoliciesServiceClient) GetAuthPolicy(_ context.Context, given *iam.GetAuthPolicyRequest, _ ...grpc.CallOption) (*iam.AuthPolicy, error) {
	return test.Match(m.T, m.OnGetAuthPolicy, given, "get-auth-policy", protocmp.Transform())
}

func (m MockAuthPoliciesServiceClient) UpdateAuthPolicy(_ context.Context, given *iam.UpdateAuthPolicyRequest, _ ...grpc.CallOption) (*iam.AuthPolicy, error) {
	return test.Match(m.T, m.OnUpdateAuthPolicy, given, "update-auth-policy", protocmp.Transform())
}

func (m MockAuthPoliciesServiceClient) SetBreakGlassAdmins(_ context.Context, given *iam.SetBreakGlassAdminsRequest, _ ...grpc.CallOption) (*iam.AuthPolicy, error) {
	return test.Match(m.T, m.OnSetBreakGlassAdmins, given, "set-break-glass-admins", protocmp.Transform())
}

func (m MockAuthPoliciesServiceClient) StartValidation(_ context.Context, given *iam.StartValidationRequest, _ ...grpc.CallOption) (*iam.Validation, error) {
	return test.Match(m.T, m.OnStartValidation, given, "start-validation", protocmp.Transform())
}

func (m MockAuthPoliciesServiceClient) GetValidationStatus(_ context.Context, given *iam.GetValidationStatusRequest, _ ...grpc.CallOption) (*iam.Validation, error) {
	return test.Match(m.T, m.OnGetValidationStatus, given, "get-validation-status", protocmp.Transform())
}
