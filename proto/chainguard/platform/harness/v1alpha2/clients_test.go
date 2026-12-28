/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1alpha2

import (
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// TestNewClientsFromConnection pins that every service client is wired. A
// grpc.NewClient doesn't dial, so the target is a placeholder.
func TestNewClientsFromConnection(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///unused", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	c := NewClientsFromConnection(conn)
	for _, tc := range []struct {
		name   string
		client any
	}{
		{"Uploads", c.Uploads()},
		{"Reports", c.Reports()},
		{"Hunts", c.Hunts()},
		{"SecurityReports", c.SecurityReports()},
		{"SecurityPolicies", c.SecurityPolicies()},
		{"SecurityFindings", c.SecurityFindings()},
	} {
		if tc.client == nil {
			t.Errorf("%s() = nil, want a client over conn", tc.name)
		}
	}
}
