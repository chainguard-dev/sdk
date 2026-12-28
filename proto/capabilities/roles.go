/*
Copyright 2022 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package capabilities

import (
	"slices"

	"golang.org/x/exp/maps"
)

var (
	// ConsoleViewerCaps are read-only API capabilities that do not affect state,
	// and cannot pull artifacts from registries.
	ConsoleViewerCaps = SortCaps([]Capability{
		Capability_CAP_ENTITLEMENTS_GET,
		Capability_CAP_EVENTS_SUBSCRIPTION_LIST,

		Capability_CAP_IAM_ACCOUNT_ASSOCIATIONS_LIST,
		Capability_CAP_IAM_GROUP_INVITES_LIST,
		Capability_CAP_IAM_GROUPS_LIST,
		Capability_CAP_IAM_ROLE_BINDINGS_LIST,
		Capability_CAP_IAM_ROLES_LIST,
		Capability_CAP_IAM_IDENTITY_LIST,
		Capability_CAP_IAM_IDENTITY_PROVIDERS_LIST,
		// Reading an organization's sign-in policy reveals whether SSO is
		// enforced and nothing else to a viewer: the readiness that says
		// whether a break-glass path is designated and validated is returned
		// only to callers holding auth_policies.update (api-impl withholds it
		// otherwise), and the break-glass designation on the same policy is
		// shown only to holders of auth_policies.break_glass.update, so the
		// flag can follow identity_providers.list into every role without
		// disclosing emergency-access posture.
		Capability_CAP_IAM_AUTH_POLICIES_LIST,

		Capability_CAP_REPO_LIST,
		Capability_CAP_MANIFEST_LIST,
		Capability_CAP_REFERRERS_LIST,
		Capability_CAP_TAG_LIST,
		Capability_CAP_MANIFEST_METADATA_LIST,
		Capability_CAP_APK_LIST,

		Capability_CAP_TENANT_RECORD_SIGNATURES_LIST,
		Capability_CAP_TENANT_SBOMS_LIST,
		Capability_CAP_TENANT_VULN_REPORTS_LIST,

		Capability_CAP_VERSION_LIST,

		Capability_CAP_VULN_REPORT_LIST,

		Capability_CAP_BUILD_REPORT_LIST,

		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_ARTIFACTS_LIST,
		Capability_CAP_LIBRARIES_CACHE_LIST,

		// Reading an org's library build requests changes nothing, so every member
		// can see what has been asked for and where it stands. One capability covers
		// all of those reads — the groups, their items, and the per-library view —
		// matching how a Get reuses its List capability elsewhere in this file.
		// Creating and submitting requests are separate, in the editor and owner sets.
		Capability_CAP_LIBRARIES_REQUEST_GROUPS_LIST,

		Capability_CAP_SKILLS_ENTITLEMENTS_LIST,
		Capability_CAP_SKILLS_LIST,

		Capability_CAP_REGISTRY_ENTITLEMENTS_LIST,
		Capability_CAP_REGISTRY_DEPLOYMENTS_LIST,

		Capability_CAP_REGISTRY_SETTINGS_LIST,
		Capability_CAP_REGISTRY_LIST,
		Capability_CAP_REGISTRY_USE,

		Capability_CAP_REGISTRY_OVERLAYS_LIST,

		Capability_CAP_POLICIES_POLICY_LIST,
		Capability_CAP_POLICIES_BINDING_LIST,
		Capability_CAP_POLICIES_DECISION_LIST,
		Capability_CAP_POLICIES_OVERRIDE_LIST,

		Capability_CAP_LIBRARIES_POLICY_LIST,
		Capability_CAP_LIBRARIES_POLICY_BINDING_LIST,
		Capability_CAP_LIBRARIES_POLICY_BLOCK_EVENT_LIST,

		Capability_CAP_REPOSITORIES_LIST,

		Capability_CAP_LIBRARIES_AWS_MARKETPLACE_SUBSCRIPTIONS_LIST,

		Capability_CAP_PACKAGES_ENTITLEMENTS_LIST,
		Capability_CAP_ADVISORIES_LIST,

		Capability_CAP_ACTIONS_LIST,

		Capability_CAP_GUARDENER_ENTITLEMENT_LIST,
		Capability_CAP_GUARDENER_SCAN_LIST,
		Capability_CAP_GUARDENER_SCAN_GET,

		Capability_CAP_TELEMETRY_CONTAINERS_LIST,
	})

	// ViewerCaps are read-only capabilities that do not affect state,
	// but are allowed to pull from container and apk registries.
	ViewerCaps = SortCaps(ConsoleViewerCaps,
		// Any additional capabilities needed to specifically pull from
		// the container or apk registries.
		RegistryPullCaps, APKPullCaps,
		// Viewers can also run guardener (DFC) sessions.
		GuardenerUserCaps,
		// Viewers can call Chainguard's MCP servers. mcp.tool.call only
		// admits the caller to a server; each server decides what its tools
		// may read or do for that caller.
		MCPToolUserCaps,
		// Viewers can file policy waivers. console_viewer can't, so this stays
		// out of ConsoleViewerCaps.
		[]Capability{Capability_CAP_POLICIES_WAIVER_CREATE})

	// EditorCaps can modify state, but not grant roles/permissions.
	EditorCaps = SortCaps([]Capability{
		Capability_CAP_EVENTS_SUBSCRIPTION_CREATE,
		Capability_CAP_EVENTS_SUBSCRIPTION_DELETE,
		Capability_CAP_EVENTS_SUBSCRIPTION_UPDATE,
		Capability_CAP_REGISTRY_WRITE,
	}, RegistryEditorCaps, ViewerCaps)

	// SkillsPublishCaps is the capability set required to publish skill artifacts
	// to skills.cgr.dev. Included in OwnerCaps so org owners can push after
	// provisioning a skills entitlement. Can also be granted explicitly to a
	// service principal or non-owner member via chainctl iam role-bindings create.
	//
	// CAP_TERMS_LIST lets chainctl's pre-flight read the org's accepted-docs
	// list so it knows whether to prompt with the TUI before remote.Write.
	//
	// The skills.{write,delete} catalog-write caps are internal_only and
	// deliberately NOT here: this bundle is customer-grantable, and the catalog
	// is written by the Chainguard publish pipeline via a CAP_INTERNAL role, not
	// by customer skills publishers.
	//
	// The skills.harden.{read,write,cancel} caps are customer-facing: they let a
	// skills-entitled publisher submit, track, and cancel harden jobs. They do
	// NOT write the hardened output — publishing the hardened artifact and
	// recording the job result is done by internal identities (skills.write is
	// internal_only; the record-result RPC is gated on CAP_INTERNAL), so this
	// bundle stays customer-safe.
	SkillsPublishCaps = SortCaps([]Capability{
		Capability_CAP_SKILLS_PUBLISH,
		Capability_CAP_SKILLS_ENTITLEMENTS_LIST,
		Capability_CAP_SKILLS_HARDEN_READ,
		Capability_CAP_SKILLS_HARDEN_WRITE,
		Capability_CAP_SKILLS_HARDEN_CANCEL,
		Capability_CAP_TERMS_LIST,
	})

	// OwnerCaps includes all capabilities possible by a user.
	OwnerCaps = SortCaps([]Capability{
		Capability_CAP_IAM_ACCOUNT_ASSOCIATIONS_CREATE,
		Capability_CAP_IAM_ACCOUNT_ASSOCIATIONS_DELETE,
		Capability_CAP_IAM_ACCOUNT_ASSOCIATIONS_UPDATE,

		Capability_CAP_IAM_GROUP_INVITES_CREATE,
		Capability_CAP_IAM_GROUP_INVITES_DELETE,

		Capability_CAP_IAM_GROUPS_CREATE,
		Capability_CAP_IAM_GROUPS_DELETE,
		Capability_CAP_IAM_GROUPS_UPDATE,
		// Owners rename through groups.update. They also hold rename so that
		// OwnerCaps stays a superset of limited_owner, which binding or
		// inviting someone to a role requires.
		Capability_CAP_IAM_GROUPS_RENAME,

		Capability_CAP_IAM_IDENTITY_CREATE,
		Capability_CAP_IAM_IDENTITY_DELETE,
		Capability_CAP_IAM_IDENTITY_UPDATE,

		Capability_CAP_IAM_IDENTITY_PROVIDERS_CREATE,
		Capability_CAP_IAM_IDENTITY_PROVIDERS_DELETE,
		Capability_CAP_IAM_IDENTITY_PROVIDERS_UPDATE,
		// auth_policies.update turns sso_only on or off for the organization.
		// It travels with identity_providers.update: both decide how members
		// sign in, and both are owner-only.
		Capability_CAP_IAM_AUTH_POLICIES_UPDATE,
		// auth_policies.break_glass.update designates who keeps a way in when
		// sso_only is on and the identity provider is down. Owner-only among
		// the built-in roles; it is its own capability so a custom role can
		// carry it without the sso_only switch.
		Capability_CAP_IAM_AUTH_POLICIES_BREAK_GLASS_UPDATE,
		Capability_CAP_IAM_SCIM_MANAGE,
		// SCIM is admin-adjacent: listing an IdP's provisioned users is owner-only
		// for now, alongside scim.manage. It can move to a viewer-oriented role
		// later if a read-only need emerges.
		Capability_CAP_IAM_SCIM_USERS_LIST,
		// Listing the groups an IdP's SCIM connector has pushed follows users:
		// owner-only, alongside scim.manage, since whoever can see the groups is
		// whoever can map roles to them.
		Capability_CAP_IAM_SCIM_GROUPS_LIST,

		Capability_CAP_IAM_ROLE_BINDINGS_CREATE,
		Capability_CAP_IAM_ROLE_BINDINGS_DELETE,
		Capability_CAP_IAM_ROLE_BINDINGS_UPDATE,

		Capability_CAP_IAM_ROLES_CREATE,
		Capability_CAP_IAM_ROLES_DELETE,
		Capability_CAP_IAM_ROLES_UPDATE,

		Capability_CAP_VULN_CREATE,
		Capability_CAP_VULN_REPORT_CREATE,

		Capability_CAP_REGISTRY_ENTITLEMENTS_IMAGES_ADD,
		Capability_CAP_REGISTRY_ENTITLEMENTS_IMAGES_REMOVE,
		Capability_CAP_REGISTRY_ENTITLEMENTS_IMAGES_SWAP,
		// Owners already have broader permissions, but need these narrow
		// grants so OwnerCaps stays a superset of limited_owner.
		Capability_CAP_REGISTRY_CHARTS_ADD,
		Capability_CAP_REGISTRY_GUARDED_COMPONENTS_EDIT,

		Capability_CAP_LIBRARIES_ENTITLEMENTS_CREATE,
		Capability_CAP_LIBRARIES_ENTITLEMENTS_DELETE,

		Capability_CAP_SKILLS_ENTITLEMENTS_CREATE,
		Capability_CAP_SKILLS_ENTITLEMENTS_DELETE,

		// Starts a self-serve plan purchase and opens the hosted page that
		// manages the org's card. Limited owners hold it too, because a
		// Starter org's owner is a limited owner.
		Capability_CAP_BILLING_MANAGE,

		Capability_CAP_LIBRARIES_CACHE_INVALIDATE,
		Capability_CAP_REPO_CHECK_POLICIES,

		Capability_CAP_POLICIES_POLICY_CREATE,
		Capability_CAP_POLICIES_POLICY_UPDATE,
		Capability_CAP_POLICIES_POLICY_DELETE,
		Capability_CAP_POLICIES_BINDING_CREATE,
		Capability_CAP_POLICIES_BINDING_UPDATE,
		Capability_CAP_POLICIES_BINDING_DELETE,
		Capability_CAP_POLICIES_OVERRIDE_CREATE,
		Capability_CAP_POLICIES_OVERRIDE_UPDATE,
		Capability_CAP_POLICIES_OVERRIDE_DELETE,
		Capability_CAP_POLICIES_WAIVER_LIST,

		Capability_CAP_LIBRARIES_POLICY_CREATE,
		Capability_CAP_LIBRARIES_POLICY_UPDATE,
		Capability_CAP_LIBRARIES_POLICY_DELETE,
		Capability_CAP_LIBRARIES_POLICY_BINDING_CREATE,
		Capability_CAP_LIBRARIES_POLICY_BINDING_UPDATE,
		Capability_CAP_LIBRARIES_POLICY_BINDING_DELETE,

		// Owner-only: a repository is a folder under the org, and its upstream
		// list decides where its builds pull dependencies from.
		Capability_CAP_REPOSITORIES_CREATE,
		Capability_CAP_REPOSITORIES_UPDATE,
		Capability_CAP_REPOSITORIES_DELETE,

		// Owner-only: org-wide storage accounting for the org's own uploads.
		Capability_CAP_LIBRARIES_STORAGE_USAGE_GET,

		// Deleting the org's own uploaded versions. Not in
		// RepositoryPublisherCaps: CI that publishes does not need to delete, and
		// a leaked publisher token must not be able to remove versions clients pin.
		Capability_CAP_LIBRARIES_JAVA_DELETE,
		Capability_CAP_LIBRARIES_JAVASCRIPT_DELETE,
		Capability_CAP_LIBRARIES_PYTHON_DELETE,
		Capability_CAP_LIBRARIES_DOTNET_DELETE,
		Capability_CAP_LIBRARIES_GO_DELETE,

		Capability_CAP_TERMS_ACCEPT,
		Capability_CAP_TERMS_LIST,

		Capability_CAP_LIBRARIES_AWS_MARKETPLACE_SUBSCRIPTIONS_CREATE,
		Capability_CAP_LIBRARIES_AWS_MARKETPLACE_SUBSCRIPTIONS_UPDATE,

		Capability_CAP_MCP_TOOL_CALL,
	}, EditorCaps,
		// Owners can also push and delete OCI, APK Java, JavaScript, Python, and .NET artifacts, subject to the identity allowlist.
		RegistryPushCaps, APKPushCaps, LibrariesJavaPushCaps, LibrariesJavascriptPushCaps, LibrariesPythonPushCaps, LibrariesDotnetPushCaps, LibrariesGoPushCaps,
		// Owners can pull artifacts from ecosystem libraries and grant this role to others in their org.
		// NB: The org must also be entitled to the ecosystem to pull artifacts.
		LibrariesJavaPullCaps, LibrariesPythonPullCaps, LibrariesJavascriptPullCaps, LibrariesDotnetPullCaps, LibrariesGoPullCaps, LibrariesRubyPullCaps, LibrariesRustPullCaps, LibrariesPHPPullCaps, LibrariesSwiftPullCaps,
		// Owners can publish skill artifacts to skills.cgr.dev, subject to the org
		// having a skills entitlement. SkillsPublishCaps can also be granted
		// independently to a service principal or non-owner via role-bindings.
		SkillsPublishCaps,
		// Owners get the full guardener admin set, so they can self-service
		// link/unlink a GitHub org to the group in addition to running DFC sessions.
		GuardenerAdminCaps,
		// Owners can run, watch, and cancel workflow runs on the sandbox Runs
		// control plane and open develop sessions, and grant the same to
		// others via sandbox.user; they also see and manage every user's
		// develop sessions in the group.
		SandboxAdminCaps,
		// Owners can submit their own source for a harness hunt, read the
		// org's hunts and cancel one an operator hasn't started. Like SkillsPublishCaps, HarnessHuntCaps can be granted
		// independently to a service principal or non-owner via role-bindings,
		// which is how a CI identity submits hunts.
		HarnessHuntCaps,
		// Owners can upload their own source for the harness, and read,
		// rename and delete the org's uploads; grantable independently like
		// HarnessHuntCaps.
		HarnessUploadCaps,
		// Owners can fetch a hunt's released report set. Only Owners hold it
		// by default, since the set carries the hunt's findings.
		HarnessReportCaps,
		// Owners can read and change the org's security review policies, and
		// grant the same to its security team.
		HarnessSecurityPolicyCaps,
	)

	RegistryRepoAdminCaps = SortCaps(RegistryEditorCaps)

	RegistryEditorCaps = SortCaps([]Capability{
		Capability_CAP_REPO_CREATE,
		Capability_CAP_REPO_UPDATE,
		Capability_CAP_REPO_DELETE,

		// Tag-scoped Custom Assembly: whoever can edit overlays can also
		// list them.
		Capability_CAP_REGISTRY_OVERLAYS_LIST,
		Capability_CAP_REGISTRY_OVERLAYS_EDIT,
	}, RegistryPullCaps)

	RegistryPullCaps = SortCaps([]Capability{
		Capability_CAP_REPO_BLOBS_GET,

		Capability_CAP_IAM_GROUPS_LIST,

		Capability_CAP_REPO_LIST,
		Capability_CAP_MANIFEST_LIST,
		Capability_CAP_REFERRERS_LIST,
		Capability_CAP_TAG_LIST,
		Capability_CAP_MANIFEST_METADATA_LIST,

		Capability_CAP_TENANT_RECORD_SIGNATURES_LIST,
		Capability_CAP_TENANT_SBOMS_LIST,
		Capability_CAP_TENANT_VULN_REPORTS_LIST,
	})

	// RegistryPrivatePullCaps grants pull access to an organization's private
	// registered registry (cgruser.dev) without widening the shared
	// RegistryPullCaps bundle bound to internal service principals.
	RegistryPrivatePullCaps = SortCaps([]Capability{
		Capability_CAP_REGISTRY_USE,
	}, RegistryPullCaps)

	RegistryPushCaps = SortCaps([]Capability{
		Capability_CAP_REPO_CREATE,
		Capability_CAP_REPO_UPDATE,
		Capability_CAP_REPO_DELETE,

		Capability_CAP_MANIFEST_CREATE,
		Capability_CAP_MANIFEST_UPDATE,
		Capability_CAP_MANIFEST_DELETE,

		Capability_CAP_TAG_CREATE,
		Capability_CAP_TAG_UPDATE,
		Capability_CAP_TAG_DELETE,

		// To create nested groups as needed on push.
		Capability_CAP_IAM_GROUPS_CREATE,
	}, RegistryPullCaps)

	// PullTokenCreatorCaps is the minimal set of capabilities to create a pull token.
	PullTokenCreatorCaps = SortCaps([]Capability{
		// To create the token (identity + role binding)
		Capability_CAP_IAM_ROLE_BINDINGS_CREATE,
		Capability_CAP_IAM_IDENTITY_CREATE,
		// To validate the role of the token.
		Capability_CAP_IAM_ROLES_LIST,
		// To validate the parent group the token will attach to.
		Capability_CAP_IAM_GROUPS_LIST,
	})

	RegistryPullTokenCreatorCaps = SortCaps(PullTokenCreatorCaps, RegistryPullCaps, APKPullCaps)

	APKPullCaps = SortCaps([]Capability{
		Capability_CAP_APK_BLOBS_GET,
		Capability_CAP_IAM_GROUPS_LIST,
		Capability_CAP_APK_LIST,
	})

	APKPushCaps = SortCaps([]Capability{
		Capability_CAP_IAM_GROUPS_LIST,
		Capability_CAP_APK_CREATE,
		Capability_CAP_APK_DELETE,
	}, APKPullCaps)

	AdvisoriesViewerCaps = SortCaps([]Capability{
		Capability_CAP_ADVISORIES_LIST,
	})

	// ActionsViewerCaps is the minimal capability set for reading the
	// Chainguard Actions catalog. It backs the actions.viewer role, granted to
	// the public-puller identity so the catalog is readable without org
	// membership.
	ActionsViewerCaps = SortCaps([]Capability{
		Capability_CAP_ACTIONS_LIST,
	})

	// ActionsDependencyWriterCaps is the capability set for the hardening pipeline,
	// the entire audience for the dependency graph. Both caps are internal only,
	// since reads are fenced to the caller's own groups. CAP_INTERNAL is required.
	ActionsDependencyWriterCaps = SortCaps([]Capability{
		Capability_CAP_INTERNAL,
		Capability_CAP_ACTIONS_DEPENDENCIES_LIST,
		Capability_CAP_ACTIONS_DEPENDENCIES_UPDATE,
	})

	AdvisoriesCreatorCaps = SortCaps([]Capability{
		Capability_CAP_ADVISORIES_CREATE,
		Capability_CAP_ADVISORIES_UPDATE,
	}, AdvisoriesViewerCaps)

	AdvisoriesApproverCaps = SortCaps([]Capability{
		Capability_CAP_ADVISORIES_APPROVE,
	}, AdvisoriesCreatorCaps)

	AdvisoriesAdminCaps = SortCaps([]Capability{
		Capability_CAP_ADVISORIES_DELETE,
	}, AdvisoriesApproverCaps)

	LibrariesJavaPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_JAVA_LIST,
	})

	LibrariesJavaPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_JAVA_CREATE,
	}, LibrariesJavaPullCaps)

	LibrariesPythonPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_PYTHON_LIST,
	})

	LibrariesPythonPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_PYTHON_CREATE,
	}, LibrariesPythonPullCaps)

	LibrariesJavascriptPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_JAVASCRIPT_LIST,
	})

	LibrariesJavascriptPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_JAVASCRIPT_CREATE,
	}, LibrariesJavascriptPullCaps)

	LibrariesDotnetPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_DOTNET_LIST,
	})

	LibrariesDotnetPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_DOTNET_CREATE,
	}, LibrariesDotnetPullCaps)

	LibrariesGoPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_GO_LIST,
	})

	LibrariesGoPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_GO_CREATE,
	}, LibrariesGoPullCaps)

	// RepositoryPublisherCaps are the push capabilities of every library
	// ecosystem an org can upload to, for CI and release automation that
	// should not be bound to owner. Each push bundle carries its ecosystem's
	// pull caps, because publishers read before they write (`mvn deploy`
	// fetches maven-metadata.xml).
	RepositoryPublisherCaps = SortCaps(
		LibrariesJavaPushCaps,
		LibrariesJavascriptPushCaps,
		LibrariesPythonPushCaps,
		LibrariesDotnetPushCaps,
		LibrariesGoPushCaps,
	)

	LibrariesRubyPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUBY_LIST,
	})

	LibrariesRustPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUST_LIST,
	})

	// LibrariesRustPushCaps let a mirroring service ask serve-rust to mirror a
	// crate from crates.io. Unlike the other push bundles they are in neither
	// OwnerCaps nor RepositoryPublisherCaps, because no customer uploads crates.
	LibrariesRustPushCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUST_CREATE,
	}, LibrariesRustPullCaps)

	LibrariesPHPPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_PHP_LIST,
	})

	LibrariesSwiftPullCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_SWIFT_LIST,
	})

	LibrariesPipelineTrackingSubmitterCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_PIPELINE_TRACKING_SUBMIT,
		Capability_CAP_INTERNAL,
	})

	LibrariesPipelineTrackingReaderCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_PIPELINE_TRACKING_READ,
		Capability_CAP_INTERNAL,
	})

	// LibrariesHotSeatArgosOperatorCaps grants the HotSeat operator verbs on the
	// argos deployment's rebuilder-api. It excludes the public HotSeat pair
	// (CAP_LIBRARIES_HOTSEAT_READ and CAP_LIBRARIES_HOTSEAT_WRITE), and no other
	// bundle carries the argos pair. CAP_INTERNAL is here because the pair is
	// internal_only; code that checks CAP_INTERNAL on its own gives a holder
	// more than the pair at the binding's scope, so that effect belongs in the
	// review of the role's first bindings.
	LibrariesHotSeatArgosOperatorCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_HOTSEAT_ARGOS_READ,
		Capability_CAP_LIBRARIES_HOTSEAT_ARGOS_WRITE,
		Capability_CAP_INTERNAL,
	})

	// The rebuilder capabilities are all (internal_only), so every rebuilder
	// bundle must also grant CAP_INTERNAL — the internal-only validation enforces
	// that pairing, which keeps these capabilities off customer-grantable roles.
	LibrariesRebuilderRequestsCreateCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_CREATE,
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_LIST,
		Capability_CAP_INTERNAL,
	})

	LibrariesRebuilderViewerCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_REMEDIATED_ARTIFACTS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_LIST,
		Capability_CAP_LIBRARIES_REBUILDER_NEW_VERSIONS_READ,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderBuildsViewerCaps is for an automated reader that needs
	// builds.read and none of the other reads in LibrariesRebuilderViewerCaps.
	LibrariesRebuilderBuildsViewerCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_READ,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderTrustedCaps is for the trusted SA (e.g. prepare phase) that
	// can fetch build-scoped JWT tokens.
	LibrariesRebuilderTrustedCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_TOKENS_FETCH,
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_READ,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderUntrustedCaps is for untrusted build/test pods. They combine
	// this Chainguard identity check with a per-build JWT token for defence in depth.
	// The read-only malware-status capability lets the build pipeline (e.g. the
	// prepare phase) gate which package versions enter the build matrix; it is
	// read-only and low-risk, so it lives on the untrusted role rather than
	// requiring a separate trusted service account.
	LibrariesRebuilderUntrustedCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_UNTRUSTED,
		Capability_CAP_LIBRARIES_REBUILDER_MALWARE_STATUS_READ,
		Capability_CAP_INTERNAL,
	})

	LibrariesRebuilderAdminCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_CREATE,
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_LIST,
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_CANCEL,
		Capability_CAP_LIBRARIES_REBUILDER_REQUESTS_GROUP_UPDATE,
		Capability_CAP_LIBRARIES_REBUILDER_ARTIFACTS_INVALIDATE,
		Capability_CAP_LIBRARIES_REBUILDER_EXCLUSIONS_MANAGE,
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_TOKENS_FETCH,
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_UNTRUSTED,
		Capability_CAP_LIBRARIES_REBUILDER_REMEDIATED_ARTIFACTS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_NEW_VERSIONS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_NEW_VERSIONS_REFRESH,
		Capability_CAP_LIBRARIES_REBUILDER_MALWARE_STATUS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_CVE_REMEDIATIONS_LIST,
		Capability_CAP_LIBRARIES_REBUILDER_CVE_REMEDIATIONS_UPDATE,
		// source_coordinates.resolve lets a staff operator enqueue on-demand source
		// resolution (DESIGN-rebuilder-api-integration.md §5.1: "exercised by cg and
		// tests until a first driver is chosen"). Admin already holds
		// artifacts.invalidate / exclusions.manage, so enqueueing a resolve is no
		// privilege escalation here. Note source_coordinates.write is deliberately
		// NOT in this bundle — persisting canonical coordinates is reconciler-only
		// (LibrariesRebuilderSourceResolverCaps), and admin must not be able to
		// forge resolved rows.
		Capability_CAP_LIBRARIES_REBUILDER_SOURCE_COORDINATES_RESOLVE,
		// Staff operators need the same source-priority facts as automated readers
		// without a second role binding. Admin already grants the broader CVE reads.
		Capability_CAP_LIBRARIES_REBUILDER_SOURCE_PRIORITY_READ,
		// HotSeat operator verbs, proxied by rebuilder-api: read for ls, show,
		// seat files and demand without -open; write for open and report. Staff
		// operators hold them through this role. Which group holds the role is
		// decided outside this bundle.
		Capability_CAP_LIBRARIES_HOTSEAT_READ,
		Capability_CAP_LIBRARIES_HOTSEAT_WRITE,
		// This bundle grants (internal_only) capabilities, so it must also grant
		// CAP_INTERNAL; the internal-only validation enforces that pairing, which
		// keeps these capabilities off customer-grantable roles.
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderCVERemediationsViewerCaps is the write-free counterpart to
	// the CVE_REMEDIATIONS_LIST capability bundled in LibrariesRebuilderAdminCaps:
	// an automated reader (e.g. a selector service) should not also inherit admin's
	// UPDATE capability or its request-groups escape hatches. Binding such a reader
	// to admin would be a privilege grant, not a convenience.
	//
	// CVE_REMEDIATIONS_LIST reaches wider than its name. In rebuilder-api it gates
	// the patch-run reads, the cross-tenant demand aggregate and the fork-line
	// state read as well as the cve-remediation list — all GETs, no write path.
	LibrariesRebuilderCVERemediationsViewerCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_CVE_REMEDIATIONS_LIST,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderSourcePriorityViewerCaps excludes the general CVE-list
	// capability because it also authorizes demand, patch-run and fork-line reads.
	LibrariesRebuilderSourcePriorityViewerCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_SOURCE_PRIORITY_READ,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderSourceResolverCaps is for the source-coordinate reconciler's
	// identity (the source-resolver-reconciler service): it reads build and source data
	// (builds.read) and writes resolved source coordinates back
	// (source_coordinates.write). Least-privilege: only those two, plus CAP_INTERNAL for
	// the internal-only pairing.
	LibrariesRebuilderSourceResolverCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_BUILDS_READ,
		Capability_CAP_LIBRARIES_REBUILDER_SOURCE_COORDINATES_WRITE,
		Capability_CAP_INTERNAL,
	})

	// LibrariesRebuilderResolveCaps is the enqueue-only counterpart to the
	// reconciler's write bundle above: it lets a caller request on-demand source
	// resolution via rebuilder-api's :resolve endpoint (source_coordinates.resolve),
	// and nothing more. It deliberately excludes source_coordinates.write —
	// enqueueing a resolve must not confer the ability to write canonical
	// coordinates (that stays reconciler-only, LibrariesRebuilderSourceResolverCaps).
	// Granting this rather than the broad admin bundle (which also carries resolve)
	// gives staff / libraries engineers a least-privilege way to drive resolution.
	// CAP_INTERNAL is required because source_coordinates.resolve is (internal_only).
	LibrariesRebuilderResolveCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_REBUILDER_SOURCE_COORDINATES_RESOLVE,
		Capability_CAP_INTERNAL,
	})

	// LibrariesMalwareStatusWriterCaps is for the backfiller identities that
	// stamp per-version scan results on serve-v2's upstream rows and write the
	// global malware block-list. serve-v2 requires it alongside the ecosystem
	// push capabilities on those routes. It must stay off every
	// customer-grantable role: whoever holds it can mark an unscanned upstream
	// version as scanned and clean, or unblock a package for every tenant.
	// CAP_INTERNAL is required because malware_status.update is (internal_only).
	LibrariesMalwareStatusWriterCaps = SortCaps([]Capability{
		Capability_CAP_LIBRARIES_MALWARE_STATUS_UPDATE,
		Capability_CAP_INTERNAL,
	})

	// GuardenerUserCaps is the minimum capability set required to run
	// guardener (DFC) sessions against a group. terms.list is required
	// because the DFC server checks the group's terms-of-service
	// acceptance with the caller's credentials before starting a session.
	// Registry pull caps are included so users can fetch the base images
	// the DFC session converts to. association.list is the read-only
	// counterpart to association.manage, so users can see which GitHub orgs
	// are linked to the group, and the repositories (private ones included)
	// each linked installation reaches, without being able to link or unlink
	// them. Viewers hold it: they have view access to their organization.
	// actions.migrate and images.migrate let users enqueue the repository's
	// configured migrations in the group. scan.list/scan.get let
	// users read the dependency scans guardener builds for the group's
	// repositories. telemetry.containers.list lets users read the container
	// images telemetry derives from those scans.
	GuardenerUserCaps = SortCaps([]Capability{
		Capability_CAP_GUARDENER_DFC_CONVERT,
		Capability_CAP_GUARDENER_ASSOCIATION_LIST,
		Capability_CAP_GUARDENER_ACTIONS_MIGRATE,
		Capability_CAP_GUARDENER_IMAGES_MIGRATE,
		Capability_CAP_GUARDENER_SCAN_LIST,
		Capability_CAP_GUARDENER_SCAN_GET,
		Capability_CAP_TELEMETRY_CONTAINERS_LIST,
		Capability_CAP_TERMS_LIST,
	}, RegistryPullCaps)

	// GuardenerAdminCaps extends GuardenerUserCaps with terms.accept so
	// admins can record acceptance of the legal documents that the DFC
	// server requires before sessions can start, and association.manage so
	// admins can self-service link/unlink a GitHub org to the group.
	GuardenerAdminCaps = SortCaps([]Capability{
		Capability_CAP_TERMS_ACCEPT,
		Capability_CAP_GUARDENER_ASSOCIATION_MANAGE,
	}, GuardenerUserCaps)

	MCPToolUserCaps = SortCaps([]Capability{
		Capability_CAP_MCP_TOOL_CALL,
	})

	// SandboxUserCaps is the capability set for using the ACID sandbox: on the
	// Runs control plane (the WorkflowRuns API), submitting workflow runs,
	// reading them and their operations, and cancelling them; on the Sessions
	// API, opening develop sessions and seeing and managing one's own. All are
	// scoped to the caller's own instance (group). It backs the sandbox.user
	// role and is included in OwnerCaps. It deliberately omits
	// sandbox.session.list, which reaches every user's sessions
	// (SandboxAdminCaps). It includes sandbox.identity.create, so a user can
	// define personal identities for their own sessions; defining one grants
	// nothing until the customer's cloud trusts its subject. It omits
	// sandbox.identity.use (SandboxIdentityUserCaps): sandbox.user is usually
	// bound at the organization root, and use is checked at a shared
	// identity's groups, so carrying it here would admit every sandbox user to
	// every shared identity. It carries iam.groups.list so a user can resolve
	// group names to IDs when addressing their instance, and apk.list, which
	// reads the group's APK repository indexes and signing keys.
	SandboxUserCaps = SortCaps([]Capability{
		Capability_CAP_IAM_GROUPS_LIST,
		Capability_CAP_SANDBOX_RUN_CREATE,
		Capability_CAP_SANDBOX_RUN_LIST,
		Capability_CAP_SANDBOX_RUN_CANCEL,
		Capability_CAP_SANDBOX_SESSION_CREATE,
		Capability_CAP_SANDBOX_IDENTITY_CREATE,
		Capability_CAP_APK_LIST,
	})

	// SandboxIdentityUserCaps is sandbox.identity.use: consenting a shared
	// develop-session identity into one's own session. It backs the
	// sandbox.identity.user role, which an owner binds at the groups a shared
	// identity names; holding it at one of them is what admits a user.
	SandboxIdentityUserCaps = SortCaps([]Capability{
		Capability_CAP_SANDBOX_IDENTITY_USE,
	})

	// SandboxAdminCaps extends SandboxUserCaps with sandbox.session.list: seeing
	// and managing (renaming, deleting) every user's develop sessions in the
	// instance, not only one's own. Deleting a session destroys its sealed
	// snapshot, so this is an administrative power; it is included in
	// OwnerCaps and in no customer-grantable role below Owner. It also carries
	// sandbox.identity.admin (defining shared identities) and
	// sandbox.identity.use.
	SandboxAdminCaps = SortCaps([]Capability{
		Capability_CAP_SANDBOX_SESSION_LIST,
		Capability_CAP_SANDBOX_IDENTITY_ADMIN,
	}, SandboxUserCaps, SandboxIdentityUserCaps)

	// ArgosOperatorCaps is the capability set for managing argos
	// (client-side-encrypted document) records.
	ArgosOperatorCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_DOCUMENTS_CREATE,
		Capability_CAP_ARGOS_DOCUMENTS_DELETE,
		Capability_CAP_ARGOS_DOCUMENTS_LIST,
		Capability_CAP_ARGOS_DOCUMENTATION_READ,
	})

	// ArgosDocumentationReaderCaps is the capability set for reading Argos API
	// documentation. Granted to orgs or identities that need documentation
	// access without full operator privileges.
	ArgosDocumentationReaderCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_DOCUMENTATION_READ,
	})

	// ArgosOSVReaderCaps is the capability set for reading the shared,
	// customer-blind Private OSV corpus. It is kept separate from
	// ArgosOperatorCaps (document management) and is granted to participating
	// orgs via the dedicated argos.osv.reader role, never to staff or org
	// owners by default.
	ArgosOSVReaderCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_OSV_READ,
	})

	// ArgosOSVDumperCaps is the capability set for bulk-exporting the shared
	// Private OSV corpus via the Dump RPC. The Dump RPC requires
	// CAP_ARGOS_OSV_DUMP.
	ArgosOSVDumperCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_OSV_DUMP,
	})

	// ArgosCoalitionMemberCaps marks an identity as an Athena coalition member.
	ArgosCoalitionMemberCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_COALITION_MEMBER,
	})

	// ArgosMitigationPartnerCaps marks an identity as a mitigation partner,
	// whose CGP visibility is limited to its approved capabilities.
	ArgosMitigationPartnerCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_MITIGATION_PARTNER,
	})

	// ArgosMitigationPartnerCapabilityRequesterCaps lets a mitigation partner
	// submit its capabilities and interests for approval.
	ArgosMitigationPartnerCapabilityRequesterCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_PARTNER_CAPABILITY_REQUEST,
	})

	// ArgosMitigationReporterCaps lets a mitigation partner submit, edit and
	// withdraw its mitigation reports.
	ArgosMitigationReporterCaps = SortCaps([]Capability{
		Capability_CAP_ARGOS_MITIGATION_REPORT,
	})

	// HarnessHuntCaps is the capability set for `chainctl harness hunt`:
	// submitting a source bundle to be hunted, reading the org's hunts and
	// cancelling one an operator hasn't started. It is customer-facing and
	// included in OwnerCaps.
	//
	// It carries neither the submitted source nor the findings. The bundle is
	// sealed client-side under the org's public key, which only the fetch
	// service can unwrap, so a holder of these caps can start a hunt, watch its
	// status and cancel it before an operator starts it, and nothing more.
	HarnessHuntCaps = SortCaps([]Capability{
		Capability_CAP_HARNESS_HUNTS_CREATE,
		Capability_CAP_HARNESS_HUNTS_LIST,
		Capability_CAP_HARNESS_HUNTS_CANCEL,
	})

	// HarnessUploadCaps is the capability set for `chainctl harness upload`:
	// sealing and uploading a source bundle, and reading, renaming and
	// deleting the org's uploads. It is customer-facing and included in OwnerCaps.
	//
	// Like HarnessHuntCaps it carries neither the submitted source nor any
	// findings, and uploading starts no hunt.
	HarnessUploadCaps = SortCaps([]Capability{
		Capability_CAP_HARNESS_UPLOADS_CREATE,
		Capability_CAP_HARNESS_UPLOADS_LIST,
		Capability_CAP_HARNESS_UPLOADS_DELETE,
	})

	// HarnessReportCaps is the capability set for fetching a hunt's released
	// report set. It is customer-facing and included in OwnerCaps only.
	HarnessReportCaps = SortCaps([]Capability{
		Capability_CAP_HARNESS_REPORTS_READ,
	})

	// HarnessSecurityPolicyCaps is the capability set for an organization's
	// security review: reading its policies and their history, changing them,
	// reading what the review found, and labeling it. It is customer-facing and included in OwnerCaps. Editors don't
	// hold it: a policy limits the people who write the code it covers.
	HarnessSecurityPolicyCaps = SortCaps([]Capability{
		Capability_CAP_HARNESS_SECURITY_POLICIES_LIST,
		Capability_CAP_HARNESS_SECURITY_POLICIES_MANAGE,
		Capability_CAP_HARNESS_SECURITY_FINDINGS_LIST,
		Capability_CAP_HARNESS_SECURITY_FINDINGS_LABEL,
	})
)

func SortCaps(caps ...[]Capability) []Capability {
	uniq := map[Capability]struct{}{}
	for _, cs := range caps {
		for _, c := range cs {
			uniq[c] = struct{}{}
		}
	}
	out := maps.Keys(uniq)
	slices.Sort(out) // Sort by enum value, not string name.
	return out
}
