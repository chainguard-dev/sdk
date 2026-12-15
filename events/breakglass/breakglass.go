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

// UsedEventType is the cloudevents event type for a change to how an
// organization is signed in to that is let through only because the caller
// is one of the organization's break-glass administrators, made in a session
// the organization's break-glass designation admitted: the session came
// neither through the organization's identity provider nor from Chainguard.
const UsedEventType = "dev.chainguard.api.iam.break_glass.used.v1"

// Values of Used.Action, one per change the break-glass path can make.
const (
	// ActionUpdateAuthPolicy is an update to the organization's sign-in
	// policy that turns sso_only on.
	ActionUpdateAuthPolicy = "update_auth_policy"
	// ActionSetBreakGlassAdmins is a change to who the organization's
	// break-glass administrators are.
	ActionSetBreakGlassAdmins = "set_break_glass_admins"
	// ActionStartValidation is the start of an identity provider or
	// break-glass validation.
	ActionStartValidation = "start_validation"
	// ActionUpdateIdentityProvider is an update to the organization's
	// validated identity provider.
	ActionUpdateIdentityProvider = "update_identity_provider"
	// ActionDeleteIdentityProvider is a delete of the organization's
	// validated identity provider.
	ActionDeleteIdentityProvider = "delete_identity_provider"
	// ActionResetCorrelationRule is a reset of the validated identity
	// provider's correlation rule.
	ActionResetCorrelationRule = "reset_correlation_rule"
	// ActionDeleteOrganization is a request to delete the organization. It is
	// sent before anything is deleted: the identity providers go first, unless
	// the organization enforces sso_only through one, and the organization is
	// not deleted while it has an event subscription.
	ActionDeleteOrganization = "delete_organization"
)

// Used is the body of UsedEventType. It is sent when the change is let
// through, before it is made, so a change that then fails still has one. Like
// SignedIn, it does not name the administrator, and it is sent only to an
// organization whose subscriptions get no actor on the change's other customer
// events either, so they can't line the two up to name them. An
// organization's deletion is the one change whose event, group.deleted, keeps
// the actor: it is routed to the organization's parent, not the organization,
// and an organization with an event subscription can't be deleted.
type Used struct {
	// Organization is the UIDP of the organization whose sign-in is changing.
	Organization string `json:"organization"`

	// Action is the change, one of the Action values.
	Action string `json:"action"`

	// When holds when the change was let through, in UTC.
	When civil.DateTime `json:"when"`
}

// CloudEventsSubject implements chainguard.dev/sdk/events.Eventable.
func (u Used) CloudEventsSubject() string {
	return u.Organization
}
