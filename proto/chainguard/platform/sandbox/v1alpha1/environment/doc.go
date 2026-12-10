/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../../.. -I ../../../../../.. --go_out=../../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../../.. --grpc-gateway_opt=paths=source_relative --openapiv2_out=. --openapiv2_opt=use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true,expand_slashed_path_patterns=true chainguard/platform/sandbox/v1alpha1/environment/environment.proto

// Package environmentv1alpha1 defines the content-addressed environment: the
// guest an action runs in — apk packages, locked closure, command
// environment, egress allowlist, and startup-gated services — declared
// entirely as content, so the environment fingerprint (its CAS digest) can
// be part of action identity.
package environmentv1alpha1
