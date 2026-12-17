/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package breakglass

import "chainguard.dev/sdk/civil"

// SignedInEventType is the cloudevents event type for a sign-in to an
// organization that requires its identity provider, admitted only because
// the identity is one of the organization's break-glass administrators.
const SignedInEventType = "dev.chainguard.oidc.sso_only.break_glass.signed_in.v1"

// SignedIn is the body of SignedInEventType. It does not name the
// administrator: the break-glass designation is shown only to those who may
// change it, and event subscriptions can be registered by others.
type SignedIn struct {
	// Organization is the UIDP of the organization signed in to.
	Organization string `json:"organization"`

	// When holds when the sign-in was admitted, in UTC.
	When civil.DateTime `json:"when"`
}

// CloudEventsSubject implements chainguard.dev/sdk/events.Eventable.
func (s SignedIn) CloudEventsSubject() string {
	return s.Organization
}
