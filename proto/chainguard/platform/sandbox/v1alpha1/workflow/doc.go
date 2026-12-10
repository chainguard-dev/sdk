/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../../.. -I ../../../../../.. --go_out=../../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../../.. --grpc-gateway_opt=paths=source_relative --openapiv2_out=. --openapiv2_opt=use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true,expand_slashed_path_patterns=true chainguard/platform/sandbox/v1alpha1/workflow/workflow.proto

// Package workflowv1alpha1 is the user-facing CI configuration format: a declared
// environment, jobs forming a DAG, and content-addressed assets passed into
// jobs. It is deliberately unfrozen — an environment compiler lowers a
// Workflow into the staged RunConfig the run control plane (package runv1)
// accepts, so nothing here reaches the execution wire. There is no expression
// language on the authored surface: the only dynamic mechanism is Foreach,
// evaluated sealed at plan time.
package workflowv1alpha1
