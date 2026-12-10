/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../../.. -I ../../../../../.. --go_out=../../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../../.. --grpc-gateway_opt=paths=source_relative --openapiv2_out=. --openapiv2_opt=use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true,expand_slashed_path_patterns=true chainguard/platform/sandbox/v1alpha1/workflowrun/exectree.proto chainguard/platform/sandbox/v1alpha1/workflowrun/runevent.proto chainguard/platform/sandbox/v1alpha1/workflowrun/workflowrun.proto

// Package workflowrunv1alpha1 is the run control plane API: it models the live
// execution of a workflow's job DAG against a change. A WorkflowRun is
// created from a content-addressed Workflow document and an input tree
// digest; the run resolves the DAG, executes each job respecting `needs`
// edges, and folds the results into a signed Verdict once terminal. The
// package also exposes the Workflows store — the instance-scoped CAS that
// maps content digests to Workflow documents.
//
// RunEvent describes diagnostic observations in attempt events streams.
// Separate starts and finishes support live timelines; these records do not
// decide outcomes. The run-wide append/read/seal API is not implemented here.
package workflowrunv1alpha1
