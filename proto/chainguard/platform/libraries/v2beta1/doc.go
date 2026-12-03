/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../.. -I ../../../../.. --go_out=../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../.. --grpc-gateway_opt logtostderr=true --grpc-gateway_opt paths=source_relative --grpc-gateway_opt generate_unbound_methods=true --grpc-gateway_opt omit_package_doc=true --openapiv2_out=. --openapiv2_opt use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true chainguard/platform/libraries/v2beta1/artifacts.proto chainguard/platform/libraries/v2beta1/libraries_usage.proto chainguard/platform/libraries/v2beta1/request_groups.proto chainguard/platform/libraries/v2beta1/storage_usage.proto

// Package v2beta1 contains the v2beta1 Libraries API protos and SDK clients:
// artifact metadata, the libraries an organization pulled and their CVEs,
// library build/coverage request groups together with the per-library view of
// an organization's requests, and storage usage.
package v2beta1
