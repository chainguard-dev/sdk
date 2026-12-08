/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1

import (
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

func TestLibraryPolicyServiceDeprecations(t *testing.T) {
	services := File_policy_gates_libraries_platform_proto.Services()
	want := map[string]bool{
		"LibraryPolicies":          true,
		"LibraryPolicyBindings":    true,
		"LibraryPolicyBlockEvents": false,
	}
	for i := range services.Len() {
		svc := services.Get(i)
		name := string(svc.Name())
		deprecated, ok := want[name]
		if !ok {
			continue
		}
		delete(want, name)
		if got := svc.Options().(*descriptorpb.ServiceOptions).GetDeprecated(); got != deprecated {
			t.Errorf("service %s: deprecated = %t, want %t", name, got, deprecated)
		}
		methods := svc.Methods()
		for j := range methods.Len() {
			m := methods.Get(j)
			if got := m.Options().(*descriptorpb.MethodOptions).GetDeprecated(); got != deprecated {
				t.Errorf("rpc %s.%s: deprecated = %t, want %t", name, m.Name(), got, deprecated)
			}
		}
	}
	for name := range want {
		t.Errorf("service %s: not in policy_gates.libraries.platform.proto", name)
	}
}
