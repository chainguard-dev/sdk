/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1

import "chainguard.dev/sdk/uidp"

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
// "group" returns the binding's parent UIDP so audit consumers can filter
// events by IAM scope.
func (x *Binding) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *Binding) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
// "group" returns the override's parent UIDP so audit consumers can filter
// events by IAM scope.
func (x *Override) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *Override) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
// "group" returns the deleted override's parent UIDP so audit consumers can
// filter events by IAM scope.
func (x *DeleteOverrideRequest) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *DeleteOverrideRequest) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
// "group" returns the waiver's organization so audit consumers can filter
// events by IAM scope.
func (x *Waiver) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *Waiver) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsRedact implements chainguard.dev/sdk/events/Redactable.CloudEventsRedact.
// A waiver's events reach every subscriber in its organization, but only the
// requester and holders of policies.waiver.list may read the waiver. So the
// event names the waiver, its artifact and where it stands, and leaves out
// who asked, why, and what each approver decided. A subscriber reads those
// with GetWaiver, which applies that check. CloudEventsRedactActor keeps the
// caller out of the event too.
func (x *Waiver) CloudEventsRedact() any {
	return &Waiver{
		Id:           x.GetId(),
		ArtifactId:   x.GetArtifactId(),
		ResourceType: x.GetResourceType(),
		State:        x.GetState(),
		CreatedAt:    x.GetCreatedAt(),
		TimeoutAt:    x.GetTimeoutAt(),
		ClosedAt:     x.GetClosedAt(),
	}
}

// CloudEventsRedactActor implements chainguard.dev/sdk/events/ActorRedactable.CloudEventsRedactActor.
// The caller is the requester on created and cancelled, and the approver on
// approved and denied, where the state shows what they decided. The events
// share the waiver's id as subject, so naming the caller would also link each
// requester to their approver.
func (x *Waiver) CloudEventsRedactActor() bool {
	return true
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
func (x *DeleteBindingRequest) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *DeleteBindingRequest) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
// "group" returns the policy's parent UIDP so audit consumers can filter
// events by IAM scope.
func (x *Policy) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *Policy) CloudEventsSubject() string {
	return x.GetId()
}

// CloudEventsExtension implements chainguard.dev/sdk/events/Extendable.CloudEventsExtension.
func (x *DeletePolicyRequest) CloudEventsExtension(key string) (string, bool) {
	switch key {
	case "group":
		return uidp.Parent(x.GetId()), true
	default:
		return "", false
	}
}

// CloudEventsSubject implements chainguard.dev/sdk/events/Eventable.CloudEventsSubject.
func (x *DeletePolicyRequest) CloudEventsSubject() string {
	return x.GetId()
}
