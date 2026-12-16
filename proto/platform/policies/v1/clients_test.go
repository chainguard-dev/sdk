/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1

import (
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// TestClientsWaivers calls the Waivers service through the client each
// constructor builds, against a server that serves it with no handlers.
func TestClientsWaivers(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	srv := grpc.NewServer()
	RegisterWaiversServer(srv, UnimplementedWaiversServer{})
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(lis) }()
	t.Cleanup(func() { srv.Stop(); <-done })

	dialed, err := NewClients(t.Context(), "http://"+lis.Addr().String(), "token")
	if err != nil {
		t.Fatalf("NewClients: %v", err)
	}
	t.Cleanup(func() { _ = dialed.Close() })

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	for _, tc := range []struct {
		name    string
		clients Clients
	}{
		{name: "NewClients", clients: dialed},
		{name: "NewClientsFromConnection", clients: NewClientsFromConnection(conn)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			waivers := tc.clients.Waivers()
			if waivers == nil {
				t.Fatal("Waivers() = nil")
			}
			_, err := waivers.CreateWaiver(t.Context(), &CreateWaiverRequest{})
			if got := status.Code(err); got != codes.Unimplemented {
				t.Errorf("CreateWaiver: got = %v, want = %v", got, codes.Unimplemented)
			}
		})
	}
}
