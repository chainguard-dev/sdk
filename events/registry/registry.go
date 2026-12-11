/*
Copyright 2023 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package registry

import (
	"chainguard.dev/sdk/civil"
	"chainguard.dev/sdk/events/policies"
)

const (
	// PulledEventType is the cloudevents event type for registry pulls
	PulledEventType = "dev.chainguard.registry.pull.v1"

	// PushedEventType is the cloudevents event type for registry pushes
	PushedEventType = "dev.chainguard.registry.push.v1"

	// RepoCreatedEventType is the cloudevents event type for registry repo created
	RepoCreatedEventType = "dev.chainguard.api.platform.registry.repo.created.v1"

	// RepoUpdatedEventType is the cloudevents event type for registry repo updated
	RepoUpdatedEventType = "dev.chainguard.api.platform.registry.repo.updated.v1"

	// OverlayUpdatedEventType is the cloudevents event type for registry
	// overlay updated
	OverlayUpdatedEventType = "dev.chainguard.api.platform.registry.overlay.updated.v1"

	// OverlayBindingCreatedEventType is the cloudevents event type for registry
	// overlay binding created
	OverlayBindingCreatedEventType = "dev.chainguard.api.platform.registry.overlay_binding.created.v1"

	// OverlayBindingUpdatedEventType is the cloudevents event type for registry
	// overlay binding updated
	OverlayBindingUpdatedEventType = "dev.chainguard.api.platform.registry.overlay_binding.updated.v1"

	// OverlayBindingDeletedEventType is the cloudevents event type for registry
	// overlay binding deleted
	OverlayBindingDeletedEventType = "dev.chainguard.api.platform.registry.overlay_binding.deleted.v1"
)

// PullEvent describes an item being pulled from the registry.
type PullEvent struct {
	// Repository identifies the repository being pulled
	Repository string `json:"repository"`

	// RepoID identifies the UIDP of the repository being pulled
	RepoID string `json:"repo_id"`

	// Subdomain holds the registry subdomain the request arrived on, if any
	// (e.g. "skills" for skills.cgr.dev); empty for ordinary cgr.dev requests.
	// The subdomain is injected as a folder between the org and repo during
	// resolution (so the stored repo is "<org>/<subdomain>/<name>"), but
	// Repository above reflects the caller-provided path without it. This field
	// surfaces that namespace so subdomain traffic is attributable in analytics.
	Subdomain string `json:"subdomain,omitempty"`

	// Tag holds the tag being pulled, if there is one.
	Tag string `json:"tag,omitempty"`

	// Digest holds the digest being pulled.
	// Digest will hold the sha256 of the content being fetched, whether that is
	// a blob or a manifest.
	Digest string `json:"digest"`

	// ArtifactID identifies the image a manifest pull fetched, as
	// "<repository path>@<Digest>". The repository path is the stored one:
	// "<org>/<name>", or "<org>/<subdomain>/<name>" for a request that
	// arrived on a registry subdomain, or the repository UIDP when the
	// request named the repository by UIDP. It leaves out the host. Empty
	// for blob pulls and for manifest pulls with no digest.
	ArtifactID string `json:"artifact_id,omitempty"`

	// Method holds the HTTP method of the request.  For pulls, this should be
	// one of HEAD (digest resolution or existence check), or GET to actually
	// fetch the content.
	Method string `json:"method"`

	// Type determines whether the object being fetched is a manifest or blob.
	Type string `json:"type"`

	// Size holds the size in bytes of the manifest or blob a successful GET
	// fetched. It is the object's size, not the bytes transferred: blob
	// content is served from storage after a redirect, and a range request
	// still records the whole blob. Zero, and omitted, for HEAD requests and
	// errors.
	Size int64 `json:"size,omitempty"`

	// PullID identifies this request. It is 128 random bits generated per
	// request, written as 32 lowercase hex characters, and is set on every
	// pull event, including HEAD requests and errors. It exists so that
	// records made elsewhere for the same request, such as the log of the bytes
	// delivered for a redirected blob, can be joined to this event.
	PullID string `json:"pull_id,omitempty"`

	// BlobToken is true when a blob GET or HEAD was redirected with a
	// download token the registry signed for this pull, rather than to a
	// presigned storage URL. False, and omitted, for every other request.
	BlobToken bool `json:"blob_token,omitempty"`

	// MediaType holds the media type of the manifest a manifest pull
	// served, as the Content-Type header carried it. Empty, and omitted, for
	// blob pulls, for manifest pulls that served nothing, and when the value
	// is longer than 255 bytes.
	MediaType string `json:"media_type,omitempty"`

	// ArtifactType holds the OCI artifact type of the manifest a manifest
	// pull served, resolved the way the registry's Referrers API reports it:
	// the manifest's artifactType, else its config media type, else its
	// media type. An image index with no artifactType so reports its media
	// type, where the OCI 1.1 Referrers API would omit it. Empty, and
	// omitted, for blob pulls, for manifest pulls that served nothing, and
	// when the value is longer than 255 bytes.
	ArtifactType string `json:"artifact_type,omitempty"`

	// SubjectDigest holds the digest of the OCI subject of the manifest a
	// manifest pull served, when the manifest has one. A manifest with a
	// subject is a referrer (a sigstore bundle, signature, attestation or
	// SBOM attached to an image), fetched by digest when a client verifies
	// the image, rather than an image pull. Empty, and omitted, for a
	// manifest with no subject, for blob pulls and for manifest pulls that
	// served nothing.
	SubjectDigest string `json:"subject_digest,omitempty"`

	// When holds when the pull occurred.
	When civil.DateTime `json:"when"`

	// Location holds the detected approximate location of the client who pulled.
	// For example, "ColumbusOHUS" or "Minato City13JP".
	Location string `json:"location"`

	// RemoteAddress holds the address of the client who pulled.
	RemoteAddress string `json:"remote_address"`

	// UserAgent holds the user-agent of the client who pulled.
	UserAgent string `json:"user_agent"`

	Error *Error `json:"error,omitempty"`

	// PolicyResults holds the results of policy checks, if any were evaluated.
	PolicyResults []PolicyCheckResult `json:"policy_results,omitempty"`
}

// PolicyCheckResult is an alias of [policies.CheckResult].
type PolicyCheckResult = policies.CheckResult

// PushEvent describes an item being pushed to the registry.
type PushEvent struct {
	// Repository identifies the repository being pushed. This is the value
	// from the request path — it may be a human-readable name (e.g.,
	// "chainguard/nginx") or a UIDP when the push is from an internal service.
	Repository string `json:"repository"`

	// RepoID identifies the UIDP of the repository being pushed.
	RepoID string `json:"repo_id"`

	// Subdomain holds the registry subdomain the request arrived on, if any
	// (e.g. "skills" for skills.cgr.dev); empty for ordinary cgr.dev requests.
	// The subdomain is injected as a folder between the org and repo during
	// resolution (so the stored repo is "<org>/<subdomain>/<name>"), but
	// Repository above reflects the caller-provided path without it. This field
	// surfaces that namespace so subdomain traffic is attributable in analytics.
	Subdomain string `json:"subdomain,omitempty"`

	// DisplayName is the human-readable name of the repository (e.g., "nginx").
	// Always populated regardless of how the push was initiated.
	DisplayName string `json:"display_name,omitempty"`

	// Tag holds the tag being pushed, if there is one.
	Tag string `json:"tag,omitempty"`

	// TagPreviousDigest holds the previous digest of the tag being pushed, if any.
	TagPreviousDigest string `json:"tag_previous_digest,omitempty"`

	// Digest holds the digest being pushed.
	// Digest will hold the sha256 of the content being pushed, whether that is
	// a blob or a manifest.
	Digest string `json:"digest"`

	// Type determines whether the object being pushed is a manifest or blob.
	Type string `json:"type"`

	// When holds when the push occurred.
	When civil.DateTime `json:"when"`

	// Location holds the detected approximate location of the client who pushed.
	// For example, "ColumbusOHUS" or "Minato City13JP".
	Location string `json:"location"`

	// RemoteAddress holds the address of the client who pushed.
	RemoteAddress string `json:"remote_address"`

	// UserAgent holds the user-agent of the client who pushed.
	UserAgent string `json:"user_agent"`

	Error *Error `json:"error,omitempty"`
}

type Error struct {
	Status  int    `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
