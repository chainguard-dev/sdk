/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../../.. -I ../../../../../.. --go_out=../../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../../.. --grpc-gateway_opt=paths=source_relative --openapiv2_out=. --openapiv2_opt=use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true,expand_slashed_path_patterns=true chainguard/platform/sandbox/v1alpha1/verdict/verdict.proto

// Package verdictv1alpha1 defines the verdict: the signed-result contract
// run_ci(environment digest, change digest) → signed per-check results,
// designed to travel as the predicate of an in-toto statement in a DSSE
// envelope signed by the hosted platform identity.
package verdictv1alpha1
