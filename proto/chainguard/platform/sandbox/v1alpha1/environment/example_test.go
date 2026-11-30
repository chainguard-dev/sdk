/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package environmentv1alpha1_test

import (
	"fmt"

	environmentv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/environment"
)

// ExampleEnvironment demonstrates a guest declared entirely as content:
// packages plus a narrowed egress allowlist.
func ExampleEnvironment() {
	env := &environmentv1alpha1.Environment{
		Packages:    []string{"curl", "go"},
		Network:     environmentv1alpha1.NetworkMode_NETWORK_MODE_EXTERNAL,
		EgressAllow: []string{"proxy.golang.org"},
	}
	fmt.Println(env.GetPackages())
	fmt.Println(env.GetNetwork())
	// Output:
	// [curl go]
	// NETWORK_MODE_EXTERNAL
}
