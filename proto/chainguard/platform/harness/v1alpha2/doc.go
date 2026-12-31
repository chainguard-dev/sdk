/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

//go:generate protoc -I ../../../.. -I ../../../../.. --go_out=../../../.. --go_opt=paths=source_relative --go-grpc_out=../../../.. --go-grpc_opt=paths=source_relative --grpc-gateway_out=../../../.. --grpc-gateway_opt logtostderr=true --grpc-gateway_opt paths=source_relative --grpc-gateway_opt generate_unbound_methods=true --grpc-gateway_opt omit_package_doc=true --openapiv2_out=. --openapiv2_opt use_allof_for_refs=true,preserve_rpc_order=true,openapi_naming_strategy=fqn,enable_rpc_deprecation=true chainguard/platform/harness/v1alpha2/uploads.proto chainguard/platform/harness/v1alpha2/reports.proto chainguard/platform/harness/v1alpha2/hunts.proto chainguard/platform/harness/v1alpha2/sources.proto chainguard/platform/harness/v1alpha2/security_reports.proto chainguard/platform/harness/v1alpha2/security_policies.proto chainguard/platform/harness/v1alpha2/security_findings.proto

// Package v1alpha2 contains the harness platform services: the Uploads API
// behind `chainctl harness upload`, which records sealed source bundles; the
// Hunts API, which requests a hunt over uploads, GitHub repositories, or both,
// and follows it as a long-running operation; the Reports API, which serves a
// hunt's released report set, sealed to the customer's own key; the
// SecurityReports API, which checks the private security reports an open source
// maintainer received; the SecurityPolicies API, which says how the security
// review of pull requests treats an organization's repositories; and the
// SecurityFindings API, which says what that review found.
package v1alpha2
