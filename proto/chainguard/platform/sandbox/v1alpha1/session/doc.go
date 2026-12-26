/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../../.. -I ../../../../../.. --go_out=../../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../../.. --grpc-gateway_opt=paths=source_relative --openapiv2_out=. --openapiv2_opt=use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true,expand_slashed_path_patterns=true chainguard/platform/sandbox/v1alpha1/session/session.proto chainguard/platform/sandbox/v1alpha1/session/identity.proto

// Package sessionv1alpha1 defines the Sessions control plane: the develop-session
// resource (instances/{instance}/sessions/{session}), its config/status split,
// its lifecycle Phase ladder (CREATING → ATTACHED ⇄ IDLE → PARKED → REAPED),
// and the Sessions service that creates, reads, renames, heartbeats, and
// deletes it. Deletion is recorded as intent (delete_requested) and carried
// out by the reconciler; a heartbeat extends attached_until and stands in for
// the interactive attach stream, which is reserved and lands with its
// transport.
//
// It also defines the Identity resource (instances/{instance}/identities/{identity}),
// a workload identity an owner may consent into a session.
package sessionv1alpha1
