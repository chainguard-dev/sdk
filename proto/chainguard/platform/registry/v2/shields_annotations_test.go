/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v2

import (
	"testing"

	cgannotations "chainguard.dev/sdk/proto/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func Test_Shields_Annotations(t *testing.T) {
	sd := File_chainguard_platform_registry_v2_shields_proto.Services().ByName("ShieldsService")
	if sd == nil {
		t.Fatal("ShieldsService not found")
	}
	for _, name := range []protoreflect.Name{"ListShields", "GetShield"} {
		t.Run(string(name), func(t *testing.T) {
			md := sd.Methods().ByName(name)
			if md == nil {
				t.Fatalf("method %s not found", name)
			}
			opts, ok := md.Options().(*descriptorpb.MethodOptions)
			if !ok || opts == nil {
				t.Fatalf("method %s has no options", name)
			}
			iam, ok := proto.GetExtension(opts, cgannotations.E_Iam).(*cgannotations.IAM)
			if !ok || iam.GetDisabled() == nil {
				t.Fatalf("method %s expected disabled IAM annotation, got %v", name, iam)
			}
			mcp, ok := proto.GetExtension(opts, cgannotations.E_Mcp).(*cgannotations.MCP)
			if !ok {
				t.Fatalf("method %s missing MCP annotation", name)
			}
			if !mcp.GetReadOnly() {
				t.Errorf("method %s expected MCP read_only=true", name)
			}
		})
	}
}
