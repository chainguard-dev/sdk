/*
Copyright 2025 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package capabilities

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// Pulling gems must not grant write access or unrelated ecosystem capabilities.
func TestLibrariesRubyPullCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUBY_LIST,
	})
	if diff := cmp.Diff(want, LibrariesRubyPullCaps); diff != "" {
		t.Errorf("LibrariesRubyPullCaps (-want, +got): %s", diff)
	}
	if !slices.Contains(OwnerCaps, Capability_CAP_LIBRARIES_RUBY_LIST) {
		t.Error("OwnerCaps must include Ruby pull access")
	}
	if slices.Contains(ViewerCaps, Capability_CAP_LIBRARIES_RUBY_LIST) {
		t.Error("ViewerCaps must not implicitly grant Ruby pull access")
	}
}

// Pulling crates must not grant write access or unrelated ecosystem capabilities.
func TestLibrariesRustPullCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUST_LIST,
	})
	if diff := cmp.Diff(want, LibrariesRustPullCaps); diff != "" {
		t.Errorf("LibrariesRustPullCaps (-want, +got): %s", diff)
	}
	if !slices.Contains(OwnerCaps, Capability_CAP_LIBRARIES_RUST_LIST) {
		t.Error("OwnerCaps must include Rust pull access")
	}
	if slices.Contains(ViewerCaps, Capability_CAP_LIBRARIES_RUST_LIST) {
		t.Error("ViewerCaps must not implicitly grant Rust pull access")
	}
}

// Mirroring crates is a service's job, not a customer upload: the push bundle
// is Rust pull plus create, and no owner or publisher holds create.
func TestLibrariesRustPushCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_RUST_CREATE,
		Capability_CAP_LIBRARIES_RUST_LIST,
	})
	if diff := cmp.Diff(want, LibrariesRustPushCaps); diff != "" {
		t.Errorf("LibrariesRustPushCaps (-want, +got): %s", diff)
	}
	if slices.Contains(OwnerCaps, Capability_CAP_LIBRARIES_RUST_CREATE) {
		t.Error("OwnerCaps must not grant Rust mirroring")
	}
	if slices.Contains(RepositoryPublisherCaps, Capability_CAP_LIBRARIES_RUST_CREATE) {
		t.Error("RepositoryPublisherCaps must not grant Rust mirroring")
	}
}

// Publishing pushes and pulls in the five uploadable ecosystems and grants
// nothing else, so CI bound to it holds no IAM, registry or APK access.
func TestRepositoryPublisherCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_JAVA_CREATE,
		Capability_CAP_LIBRARIES_JAVA_LIST,
		Capability_CAP_LIBRARIES_JAVASCRIPT_CREATE,
		Capability_CAP_LIBRARIES_JAVASCRIPT_LIST,
		Capability_CAP_LIBRARIES_PYTHON_CREATE,
		Capability_CAP_LIBRARIES_PYTHON_LIST,
		Capability_CAP_LIBRARIES_DOTNET_CREATE,
		Capability_CAP_LIBRARIES_DOTNET_LIST,
		Capability_CAP_LIBRARIES_GO_CREATE,
		Capability_CAP_LIBRARIES_GO_LIST,
	})
	if diff := cmp.Diff(want, RepositoryPublisherCaps); diff != "" {
		t.Errorf("RepositoryPublisherCaps (-want, +got): %s", diff)
	}
	for _, c := range want {
		if !slices.Contains(OwnerCaps, c) {
			t.Errorf("OwnerCaps must include %s so an owner can bind the publisher role", c)
		}
	}
}

// Every ecosystem upload cap (libraries.<eco>.create) must be in the publisher
// bundle, or CI bound to repository.publisher is refused in that ecosystem and
// falls back to owner. A libraries.<x>.create that is not an upload goes in
// notUpload.
func TestRepositoryPublisherCoversEveryUpload(t *testing.T) {
	notUpload := map[string]struct{}{
		"libraries.entitlements.create":      {},
		"libraries.remote_registries.create": {},
		"libraries.policy.create":            {},
		// Mirrors a crate from crates.io; customers do not upload crates.
		"libraries.rust.create": {},
	}
	for i := range Capability_name {
		c := Capability(i)
		if c == Capability_UNKNOWN {
			continue
		}
		name, err := Stringify(c)
		if err != nil {
			t.Fatalf("Stringify(%v): %v", c, err)
		}
		parts := strings.Split(name, ".")
		if _, skip := notUpload[name]; skip || len(parts) != 3 || parts[0] != "libraries" || parts[2] != "create" {
			continue
		}
		if !slices.Contains(RepositoryPublisherCaps, c) {
			t.Errorf("RepositoryPublisherCaps is missing %s; add that ecosystem's push bundle", name)
		}
	}
}

// Owners can delete the org's own uploads in every ecosystem the publisher
// role uploads to, and the publisher role cannot: a leaked CI token must not
// be able to remove versions clients pin.
func TestLibrariesDeleteCaps(t *testing.T) {
	var uploads int
	for _, push := range RepositoryPublisherCaps {
		name, err := Stringify(push)
		if err != nil {
			t.Fatalf("Stringify(%v): %v", push, err)
		}
		eco, ok := strings.CutPrefix(name, "libraries.")
		if !ok {
			continue
		}
		if eco, ok = strings.CutSuffix(eco, ".create"); !ok {
			continue
		}
		uploads++
		c, err := Parse("libraries." + eco + ".delete")
		if err != nil || c == Capability_UNKNOWN {
			t.Errorf("%s has no libraries.%s.delete (err = %v)", name, eco, err)
			continue
		}
		if !slices.Contains(OwnerCaps, c) {
			t.Errorf("OwnerCaps must include %s", c)
		}
		if slices.Contains(RepositoryPublisherCaps, c) {
			t.Errorf("RepositoryPublisherCaps must not include %s", c)
		}
		if InternalOnly(c) {
			t.Errorf("%s must not be (internal_only): owners hold it", c)
		}
	}
	if want := 5; uploads != want {
		t.Errorf("upload ecosystems in RepositoryPublisherCaps: got = %d, want = %d", uploads, want)
	}
}

// Pulling Composer packages must not grant write access or unrelated ecosystem
// capabilities.
func TestLibrariesPHPPullCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_PHP_LIST,
	})
	if diff := cmp.Diff(want, LibrariesPHPPullCaps); diff != "" {
		t.Errorf("LibrariesPHPPullCaps (-want, +got): %s", diff)
	}
	if !slices.Contains(OwnerCaps, Capability_CAP_LIBRARIES_PHP_LIST) {
		t.Error("OwnerCaps must include PHP pull access")
	}
	if slices.Contains(ViewerCaps, Capability_CAP_LIBRARIES_PHP_LIST) {
		t.Error("ViewerCaps must not implicitly grant PHP pull access")
	}
}

// Pulling Swift packages must not grant write access or unrelated ecosystem
// capabilities.
func TestLibrariesSwiftPullCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_LIBRARIES_ENTITLEMENTS_LIST,
		Capability_CAP_LIBRARIES_SWIFT_LIST,
	})
	if diff := cmp.Diff(want, LibrariesSwiftPullCaps); diff != "" {
		t.Errorf("LibrariesSwiftPullCaps (-want, +got): %s", diff)
	}
	if !slices.Contains(OwnerCaps, Capability_CAP_LIBRARIES_SWIFT_LIST) {
		t.Error("OwnerCaps must include Swift pull access")
	}
	if slices.Contains(ViewerCaps, Capability_CAP_LIBRARIES_SWIFT_LIST) {
		t.Error("ViewerCaps must not implicitly grant Swift pull access")
	}
}

// Owners hold the hunt caps, cancel included; Viewers and Editors don't.
func TestHarnessHuntCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_HARNESS_HUNTS_CREATE,
		Capability_CAP_HARNESS_HUNTS_LIST,
		Capability_CAP_HARNESS_HUNTS_CANCEL,
	})
	if diff := cmp.Diff(want, HarnessHuntCaps); diff != "" {
		t.Errorf("HarnessHuntCaps (-want, +got): %s", diff)
	}
	for _, c := range want {
		if !slices.Contains(OwnerCaps, c) {
			t.Errorf("OwnerCaps must include %v", c)
		}
		if slices.Contains(ViewerCaps, c) || slices.Contains(EditorCaps, c) {
			t.Errorf("only Owners may hold %v", c)
		}
	}
}

// Owners hold the upload caps, and the upload bundle carries no hunt caps:
// uploading must not let a holder start hunts or read their operations. An
// upload does list its hunts' ids, names and phases (Upload.hunts).
func TestHarnessUploadCaps(t *testing.T) {
	want := SortCaps([]Capability{
		Capability_CAP_HARNESS_UPLOADS_CREATE,
		Capability_CAP_HARNESS_UPLOADS_LIST,
		Capability_CAP_HARNESS_UPLOADS_DELETE,
	})
	if diff := cmp.Diff(want, HarnessUploadCaps); diff != "" {
		t.Errorf("HarnessUploadCaps (-want, +got): %s", diff)
	}
	for _, c := range want {
		if !slices.Contains(OwnerCaps, c) {
			t.Errorf("OwnerCaps must include %v", c)
		}
		if slices.Contains(ViewerCaps, c) || slices.Contains(EditorCaps, c) {
			t.Errorf("only Owners may hold %v", c)
		}
	}
}

// TestSkillsPublishCaps pins the bundle's membership so a regression that
// drops CAP_TERMS_LIST (which chainctl pre-flight needs to read acceptance
// state) won't silently leave skills publishers unable to push.
func TestSkillsPublishCaps(t *testing.T) {
	required := map[Capability]struct{}{
		Capability_CAP_SKILLS_PUBLISH:           {},
		Capability_CAP_SKILLS_ENTITLEMENTS_LIST: {},
		Capability_CAP_TERMS_LIST:               {},
	}
	got := make(map[Capability]struct{}, len(SkillsPublishCaps))
	for _, c := range SkillsPublishCaps {
		got[c] = struct{}{}
	}
	for c := range required {
		if _, ok := got[c]; !ok {
			t.Errorf("SkillsPublishCaps missing %v", c)
		}
	}
}

// TestGuardenerAdminCaps pins the admin bundle's membership so a regression
// can't silently drop the capability that gates self-service GitHub org
// linking, and confirms admins retain the full user capability set.
func TestGuardenerAdminCaps(t *testing.T) {
	required := map[Capability]struct{}{
		Capability_CAP_GUARDENER_ASSOCIATION_MANAGE: {},
		Capability_CAP_GUARDENER_ASSOCIATION_LIST:   {},
		Capability_CAP_TERMS_ACCEPT:                 {},
		Capability_CAP_GUARDENER_DFC_CONVERT:        {},
	}
	got := make(map[Capability]struct{}, len(GuardenerAdminCaps))
	for _, c := range GuardenerAdminCaps {
		got[c] = struct{}{}
	}
	for c := range required {
		if _, ok := got[c]; !ok {
			t.Errorf("GuardenerAdminCaps missing %v", c)
		}
	}
}

// TestConsoleViewerCapsGuardenerEntitlement pins that reading a group's
// guardener entitlement is a viewer capability, so a regression can't silently
// make it require the support-only manage capability.
func TestConsoleViewerCapsGuardenerEntitlement(t *testing.T) {
	got := make(map[Capability]struct{}, len(ConsoleViewerCaps))
	for _, c := range ConsoleViewerCaps {
		got[c] = struct{}{}
	}
	if _, ok := got[Capability_CAP_GUARDENER_ENTITLEMENT_LIST]; !ok {
		t.Errorf("ConsoleViewerCaps missing %v", Capability_CAP_GUARDENER_ENTITLEMENT_LIST)
	}
}

// TestTelemetryContainersListFollowsGuardenerScanList pins that a role set
// can list the container images telemetry derives from a group's guardener
// scans exactly when it can list those scans, so a regression can't silently
// leave the telemetry read ungranted or grant it on its own.
func TestTelemetryContainersListFollowsGuardenerScanList(t *testing.T) {
	tests := []struct {
		name     string
		caps     []Capability
		wantScan bool
	}{
		{name: "ConsoleViewerCaps", caps: ConsoleViewerCaps, wantScan: true},
		{name: "ViewerCaps", caps: ViewerCaps, wantScan: true},
		{name: "EditorCaps", caps: EditorCaps, wantScan: true},
		{name: "OwnerCaps", caps: OwnerCaps, wantScan: true},
		{name: "GuardenerUserCaps", caps: GuardenerUserCaps, wantScan: true},
		{name: "GuardenerAdminCaps", caps: GuardenerAdminCaps, wantScan: true},
		{name: "RegistryPullCaps", caps: RegistryPullCaps},
		{name: "RegistryEditorCaps", caps: RegistryEditorCaps},
		{name: "AdvisoriesViewerCaps", caps: AdvisoriesViewerCaps},
		{name: "ActionsViewerCaps", caps: ActionsViewerCaps},
		{name: "SkillsPublishCaps", caps: SkillsPublishCaps},
		{name: "MCPToolUserCaps", caps: MCPToolUserCaps},
		{name: "SandboxUserCaps", caps: SandboxUserCaps},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scan := slices.Contains(tt.caps, Capability_CAP_GUARDENER_SCAN_LIST)
			telemetry := slices.Contains(tt.caps, Capability_CAP_TELEMETRY_CONTAINERS_LIST)
			if scan != tt.wantScan {
				t.Errorf("%v present = %t, want %t", Capability_CAP_GUARDENER_SCAN_LIST, scan, tt.wantScan)
			}
			if telemetry != scan {
				t.Errorf("%v present = %t, want %t (matching %v)", Capability_CAP_TELEMETRY_CONTAINERS_LIST, telemetry, scan, Capability_CAP_GUARDENER_SCAN_LIST)
			}
		})
	}
}

// TestScimCaps pins that SCIM administration, the list of provisioned users and
// the list of provisioned groups are held together and only by owner: whoever
// can see a group is whoever can map roles to it.
func TestScimCaps(t *testing.T) {
	scimCaps := []Capability{
		Capability_CAP_IAM_SCIM_MANAGE,
		Capability_CAP_IAM_SCIM_USERS_LIST,
		Capability_CAP_IAM_SCIM_GROUPS_LIST,
	}
	for _, tt := range []struct {
		name string
		caps []Capability
		want bool
	}{
		{name: "OwnerCaps", caps: OwnerCaps, want: true},
		{name: "EditorCaps", caps: EditorCaps, want: false},
		{name: "ViewerCaps", caps: ViewerCaps, want: false},
		{name: "ConsoleViewerCaps", caps: ConsoleViewerCaps, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, c := range scimCaps {
				if got := slices.Contains(tt.caps, c); got != tt.want {
					t.Errorf("%s holds %v: got = %v, want = %v", tt.name, c, got, tt.want)
				}
			}
		})
	}
}

// TestPolicyOverrideCaps checks that a role that can grant an override can also
// edit and revoke it.
func TestPolicyOverrideCaps(t *testing.T) {
	writeCaps := []Capability{
		Capability_CAP_POLICIES_OVERRIDE_CREATE,
		Capability_CAP_POLICIES_OVERRIDE_UPDATE,
		Capability_CAP_POLICIES_OVERRIDE_DELETE,
	}
	for _, tt := range []struct {
		name string
		caps []Capability
		want bool
	}{
		{name: "OwnerCaps", caps: OwnerCaps, want: true},
		{name: "EditorCaps", caps: EditorCaps, want: false},
		{name: "ViewerCaps", caps: ViewerCaps, want: false},
		{name: "ConsoleViewerCaps", caps: ConsoleViewerCaps, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, c := range writeCaps {
				if got := slices.Contains(tt.caps, c); got != tt.want {
					t.Errorf("%s holds %v: got = %v, want = %v", tt.name, c, got, tt.want)
				}
			}
		})
	}
}

func TestCustomerRegistryCaps(t *testing.T) {
	for _, tt := range []struct {
		name              string
		caps              []Capability
		wantUse           bool
		wantList          bool
		wantPull          bool
		wantRepoWrite     bool
		wantRegistryWrite bool
	}{
		{name: "console viewer", caps: ConsoleViewerCaps, wantUse: true, wantList: true},
		{name: "viewer", caps: ViewerCaps, wantUse: true, wantList: true, wantPull: true},
		{name: "editor", caps: EditorCaps, wantUse: true, wantList: true, wantPull: true, wantRepoWrite: true, wantRegistryWrite: true},
		{name: "owner", caps: OwnerCaps, wantUse: true, wantList: true, wantPull: true, wantRepoWrite: true, wantRegistryWrite: true},
		{name: "registry pull", caps: RegistryPullCaps, wantPull: true},
		{name: "registry private pull", caps: RegistryPrivatePullCaps, wantUse: true, wantPull: true},
		{name: "registry editor", caps: RegistryEditorCaps, wantPull: true, wantRepoWrite: true},
		{name: "registry repo admin", caps: RegistryRepoAdminCaps, wantPull: true, wantRepoWrite: true},
		{name: "registry push", caps: RegistryPushCaps, wantPull: true, wantRepoWrite: true},
		{name: "registry pull token creator", caps: RegistryPullTokenCreatorCaps, wantPull: true},
		{name: "guardener user", caps: GuardenerUserCaps, wantPull: true},
		{name: "APK pull", caps: APKPullCaps},
		{name: "pull token creator", caps: PullTokenCreatorCaps},
		{name: "skills publisher", caps: SkillsPublishCaps},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := slices.Contains(tt.caps, Capability_CAP_REGISTRY_USE); got != tt.wantUse {
				t.Errorf("role holds CAP_REGISTRY_USE: got = %v, want = %v", got, tt.wantUse)
			}
			if got := slices.Contains(tt.caps, Capability_CAP_REGISTRY_LIST); got != tt.wantList {
				t.Errorf("role holds CAP_REGISTRY_LIST: got = %v, want = %v", got, tt.wantList)
			}
			if got := slices.Contains(tt.caps, Capability_CAP_REPO_BLOBS_GET); got != tt.wantPull {
				t.Errorf("role holds repo.blobs.get: got = %v, want = %v", got, tt.wantPull)
			}
			if got := slices.Contains(tt.caps, Capability_CAP_REGISTRY_WRITE); got != tt.wantRegistryWrite {
				t.Errorf("role holds CAP_REGISTRY_WRITE: got = %v, want = %v", got, tt.wantRegistryWrite)
			}
			for _, c := range []Capability{Capability_CAP_REPO_CREATE, Capability_CAP_REPO_UPDATE, Capability_CAP_REPO_DELETE} {
				if got := slices.Contains(tt.caps, c); got != tt.wantRepoWrite {
					t.Errorf("role holds %v: got = %v, want = %v", c, got, tt.wantRepoWrite)
				}
			}
		})
	}
}

func TestRepositoriesCaps(t *testing.T) {
	for _, tt := range []struct {
		name       string
		caps       []Capability
		wantList   bool
		wantManage bool
	}{{
		name:     "console viewer",
		caps:     ConsoleViewerCaps,
		wantList: true,
	}, {
		name:     "viewer",
		caps:     ViewerCaps,
		wantList: true,
	}, {
		name:     "editor",
		caps:     EditorCaps,
		wantList: true,
	}, {
		name:       "owner",
		caps:       OwnerCaps,
		wantList:   true,
		wantManage: true,
	}, {
		name: "libraries javascript pull",
		caps: LibrariesJavascriptPullCaps,
	}, {
		name: "pull token creator",
		caps: PullTokenCreatorCaps,
	}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := slices.Contains(tt.caps, Capability_CAP_REPOSITORIES_LIST); got != tt.wantList {
				t.Errorf("role holds repositories.list: got = %v, want = %v", got, tt.wantList)
			}
			for _, c := range []Capability{Capability_CAP_REPOSITORIES_CREATE, Capability_CAP_REPOSITORIES_UPDATE, Capability_CAP_REPOSITORIES_DELETE} {
				if got := slices.Contains(tt.caps, c); got != tt.wantManage {
					t.Errorf("role holds %v: got = %v, want = %v", c, got, tt.wantManage)
				}
			}
		})
	}
}

func TestSortCaps(t *testing.T) {
	tests := []struct {
		name      string
		capsLists [][]Capability
		want      []Capability
	}{{
		name:      "empty",
		capsLists: [][]Capability{},
		want:      []Capability{},
	}, {
		name: "single slice",
		capsLists: [][]Capability{
			{Capability_CAP_IAM_GROUPS_LIST, Capability_CAP_REPO_LIST, Capability_CAP_IAM_GROUPS_LIST},
		},
		want: []Capability{Capability_CAP_IAM_GROUPS_LIST, Capability_CAP_REPO_LIST},
	}, {
		name: "multiple slices",
		capsLists: [][]Capability{
			{Capability_CAP_IAM_GROUPS_LIST, Capability_CAP_REPO_LIST, Capability_CAP_IAM_GROUPS_LIST},
			{Capability_CAP_IAM_GROUPS_LIST, Capability_CAP_APK_LIST, Capability_CAP_IAM_ROLES_LIST, Capability_CAP_REPO_LIST},
		},
		want: []Capability{Capability_CAP_IAM_GROUPS_LIST, Capability_CAP_IAM_ROLES_LIST, Capability_CAP_REPO_LIST, Capability_CAP_APK_LIST},
	}}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := SortCaps(test.capsLists...)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("(-want, +got) = %s", diff)
			}
		})
	}
}

// Only Owners can fetch reports, and neither the hunt nor the upload bundle
// carries the report cap: reading findings is a separate grant.
func TestHarnessReportCaps(t *testing.T) {
	want := []Capability{Capability_CAP_HARNESS_REPORTS_READ}
	if diff := cmp.Diff(want, HarnessReportCaps); diff != "" {
		t.Errorf("HarnessReportCaps (-want, +got): %s", diff)
	}
	if !slices.Contains(OwnerCaps, Capability_CAP_HARNESS_REPORTS_READ) {
		t.Error("OwnerCaps must include CAP_HARNESS_REPORTS_READ")
	}
	for name, caps := range map[string][]Capability{
		"ViewerCaps":        ViewerCaps,
		"EditorCaps":        EditorCaps,
		"HarnessHuntCaps":   HarnessHuntCaps,
		"HarnessUploadCaps": HarnessUploadCaps,
	} {
		if slices.Contains(caps, Capability_CAP_HARNESS_REPORTS_READ) {
			t.Errorf("%s must not include CAP_HARNESS_REPORTS_READ", name)
		}
	}
}

// A security review policy limits the people who write the code it covers, so
// only Owners hold it by default.
func TestHarnessSecurityPolicyCaps(t *testing.T) {
	want := []Capability{Capability_CAP_HARNESS_SECURITY_POLICIES_LIST, Capability_CAP_HARNESS_SECURITY_POLICIES_MANAGE,
		Capability_CAP_HARNESS_SECURITY_FINDINGS_LIST, Capability_CAP_HARNESS_SECURITY_FINDINGS_LABEL}
	if diff := cmp.Diff(want, HarnessSecurityPolicyCaps); diff != "" {
		t.Errorf("HarnessSecurityPolicyCaps (-want, +got): %s", diff)
	}
	for _, c := range want {
		if !slices.Contains(OwnerCaps, c) {
			t.Errorf("OwnerCaps holds %v: got = false, want = true", c)
		}
		for name, caps := range map[string][]Capability{
			"ViewerCaps":        ViewerCaps,
			"ConsoleViewerCaps": ConsoleViewerCaps,
			"EditorCaps":        EditorCaps,
			"HarnessHuntCaps":   HarnessHuntCaps,
			"HarnessUploadCaps": HarnessUploadCaps,
		} {
			if slices.Contains(caps, c) {
				t.Errorf("%s holds %v: got = true, want = false", name, c)
			}
		}
	}
}

func TestPolicyWaiverCaps(t *testing.T) {
	create := Capability_CAP_POLICIES_WAIVER_CREATE
	list := Capability_CAP_POLICIES_WAIVER_LIST
	for _, tt := range []struct {
		name       string
		caps       []Capability
		wantCreate bool
		wantList   bool
	}{
		{name: "ConsoleViewerCaps", caps: ConsoleViewerCaps},
		{name: "ViewerCaps", caps: ViewerCaps, wantCreate: true},
		{name: "EditorCaps", caps: EditorCaps, wantCreate: true},
		{name: "OwnerCaps", caps: OwnerCaps, wantCreate: true, wantList: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := slices.Contains(tt.caps, create); got != tt.wantCreate {
				t.Errorf("%s carries %s: got = %v, want = %v", tt.name, create, got, tt.wantCreate)
			}
			if got := slices.Contains(tt.caps, list); got != tt.wantList {
				t.Errorf("%s carries %s: got = %v, want = %v", tt.name, list, got, tt.wantList)
			}
		})
	}
	for _, c := range []Capability{create, list} {
		if InternalOnly(c) {
			t.Errorf("%s must not be (internal_only): customer roles grant it", c)
		}
	}
}
