/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package workflowv1alpha1

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"google.golang.org/protobuf/proto"

	digestv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/digest"
	environmentv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/environment"
)

// ContentDigest computes the workflow document's content address: the
// SHA-256 of its deterministic proto serialization. Every producer and
// consumer of [Run.workflow_digest] must derive digests through this one
// function — the workflow store keys documents by it, CreateRun references
// them by it, and the execution engine fetches by it — so the address can
// never depend on who serialized the document.
//
// One honest caveat: protobuf's Deterministic option guarantees stable
// output only within a single protobuf-go version — it is explicitly not a
// canonical serialization, and map-key ordering (Workflow.jobs) is an
// implementation detail. The platform therefore treats server-minted
// digests as the source of truth: CreateWorkflow returns the digest,
// clients carry it as an opaque value, and stores verify raw stored bytes
// rather than re-marshaling — so already-issued digests stay dereferenceable
// across upgrades. TestContentDigestGolden pins the current encoding; a
// protobuf upgrade that changes it fails that test, making the identity
// break a reviewed event instead of a silent one.
func ContentDigest(wf *Workflow) (*digestv1alpha1.Digest, error) {
	digest, _, err := Serialize(wf)
	return digest, err
}

// Serialize is ContentDigest plus the serialization it was computed over,
// for stores that persist the addressed bytes.
func Serialize(wf *Workflow) (*digestv1alpha1.Digest, []byte, error) {
	wf = proto.CloneOf(wf)
	for _, job := range wf.GetJobs() {
		if env := job.GetEnvironment(); env != nil {
			if err := env.GetKernelModules().Validate(); err != nil {
				return nil, nil, err
			}
			env.KernelModules = environmentv1alpha1.NormalizeKernelModules(env.KernelModules)
		}
	}
	for _, plan := range wf.GetPlans() {
		if env := plan.GetEnvironment(); env != nil {
			if err := env.GetKernelModules().Validate(); err != nil {
				return nil, nil, err
			}
			env.KernelModules = environmentv1alpha1.NormalizeKernelModules(env.KernelModules)
		}
	}
	data, err := proto.MarshalOptions{Deterministic: true}.Marshal(wf)
	if err != nil {
		return nil, nil, fmt.Errorf("marshaling workflow: %w", err)
	}
	sum := sha256.Sum256(data)
	return &digestv1alpha1.Digest{Hash: hex.EncodeToString(sum[:]), SizeBytes: int64(len(data))}, data, nil
}
