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

	registry "chainguard.dev/sdk/proto/chainguard/platform/registry/v2"
	"chainguard.dev/sdk/proto/chainguard/platform/test"
)

var _ registry.ShieldsServiceClient = (*MockShieldsServiceClient)(nil)

type MockShieldsServiceClient struct {
	registry.ShieldsServiceClient
	T *testing.T

	OnListShields []test.On[*registry.ListShieldsRequest, *registry.ListShieldsResponse]
	OnGetShield   []test.On[*registry.GetShieldRequest, *registry.Shield]
}

func (m MockShieldsServiceClient) ListShields(_ context.Context, given *registry.ListShieldsRequest, _ ...grpc.CallOption) (*registry.ListShieldsResponse, error) {
	return test.Match(m.T, m.OnListShields, given, "list-shields", protocmp.Transform())
}

func (m MockShieldsServiceClient) GetShield(_ context.Context, given *registry.GetShieldRequest, _ ...grpc.CallOption) (*registry.Shield, error) {
	return test.Match(m.T, m.OnGetShield, given, "get-shield", protocmp.Transform())
}
