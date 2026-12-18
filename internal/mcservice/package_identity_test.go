package mcservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// fakePackageWorkspace stands in for the package manager on one instance: List returns states
// (keyed by package id, as pkgmgr.ListPackageStates does) and every operation
// is recorded.
type fakePackageWorkspace struct {
	states     map[string]pkgmgr.PackageInstallState
	postStates map[string]pkgmgr.PackageInstallState // states after a successful operation, when set
	installErr []error                               // returned by successive Install calls
	updateErr  error
	updateErrs []error                 // returned by successive Update calls before updateErr
	planned    []pkgmgr.PlannedPackage // what a dry run (pkgPlanPackages) returns
	planErr    error
	calls      []string
	args       [][]string
}

func useFakePackageWorkspace(t *testing.T, ws *fakePackageWorkspace) {
	t.Helper()
	restorePackageQueryDeps(t)
	// The catalogue is unreachable unless a test gives details
	// (useFakeCatalogue).
	savedFetch, savedPlatform := pkgFetchDetail, pkgTargetPlatform
	t.Cleanup(func() { pkgFetchDetail, pkgTargetPlatform = savedFetch, savedPlatform })
	pkgTargetPlatform = "win-x64"
	pkgFetchDetail = func(ctx context.Context, packageID string) (*lipcatalog.Detail, error) {
		return nil, &lip.Error{Code: lip.CodeIndexUnavailable, Message: "unavailable"}
	}
	pkgResolveTargetDir = func(targetName string) (string, string) { return `C:\demo`, "" }
	pkgListPackageStates = func(ctx context.Context, workDir string) (map[string]pkgmgr.PackageInstallState, error) {
		return ws.states, nil
	}
	done := func() {
		if ws.postStates != nil {
			ws.states = ws.postStates
		}
	}
	pkgInstallPackages = func(ctx context.Context, workDir string, packages []string) error {
		ws.calls = append(ws.calls, "install")
		ws.args = append(ws.args, append([]string{}, packages...))
		if len(ws.installErr) > 0 {
			err := ws.installErr[0]
			ws.installErr = ws.installErr[1:]
			if err != nil {
				return err
			}
		}
		done()
		return nil
	}
	pkgUpdatePackages = func(ctx context.Context, workDir string, packages []string) error {
		ws.calls = append(ws.calls, "update")
		ws.args = append(ws.args, append([]string{}, packages...))
		if len(ws.updateErrs) > 0 {
			err := ws.updateErrs[0]
			ws.updateErrs = ws.updateErrs[1:]
			if err != nil {
				return err
			}
		}
		if ws.updateErr != nil {
			return ws.updateErr
		}
		done()
		return nil
	}
	pkgPlanPackages = func(ctx context.Context, workDir string, update bool, packages []string) ([]pkgmgr.PlannedPackage, error) {
		ws.calls = append(ws.calls, "plan")
		ws.args = append(ws.args, append([]string{}, packages...))
		return ws.planned, ws.planErr
	}
	pkgUninstallPackages = func(ctx context.Context, workDir string, packages []string, noDependencies bool) error {
		if noDependencies {
			t.Fatalf("uninstall must keep dependency handling")
		}
		ws.calls = append(ws.calls, "uninstall")
		ws.args = append(ws.args, append([]string{}, packages...))
		done()
		return nil
	}
}

func (ws *fakePackageWorkspace) expect(t *testing.T, calls []string, args [][]string) {
	t.Helper()
	if !reflect.DeepEqual(ws.calls, calls) || !reflect.DeepEqual(ws.args, args) {
		t.Fatalf("the package manager calls = %v %v; want %v %v", ws.calls, ws.args, calls, args)
	}
}

// useFakeCatalogue makes the catalogue answer with detail documents
// (levimc.org/api/v4/mods/<id>/index.json) by package id; others are not found.
func useFakeCatalogue(t *testing.T, docs map[string]string) {
	t.Helper()
	pkgFetchDetail = func(ctx context.Context, packageID string) (*lipcatalog.Detail, error) {
		doc, ok := docs[packageID]
		if !ok {
			return nil, &lip.Error{Code: lip.CodeNotFound, Message: "not found"}
		}
		var d lipcatalog.Detail
		if err := json.Unmarshal([]byte(doc), &d); err != nil {
			t.Fatal(err)
		}
		return &d, nil
	}
}

func migratedState(id, variant, version string, explicit bool) pkgmgr.PackageInstallState {
	identity := id
	if variant != "" {
		identity += "#" + variant
	}
	return pkgmgr.PackageInstallState{
		Identity:          identity,
		ID:                id,
		Variant:           variant,
		Installed:         true,
		ExplicitInstalled: explicit,
		InstalledVersion:  version,
	}
}

func TestBuildPackageRequest(t *testing.T) {
	tests := []struct {
		in   string
		want packageRequest
		ok   bool
	}{
		{in: "LiteLDev/Foo", want: packageRequest{identifier: "LiteLDev/Foo", packageID: "github.com/LiteLDev/Foo", requestRef: "github.com/LiteLDev/Foo"}, ok: true},
		{in: " LiteLDev/Foo#client ", want: packageRequest{identifier: "LiteLDev/Foo#client", packageID: "github.com/LiteLDev/Foo", variant: "client", named: true, requestRef: "github.com/LiteLDev/Foo#client"}, ok: true},
		{in: "github.com/LiteLDev/Foo#client", want: packageRequest{identifier: "LiteLDev/Foo#client", packageID: "github.com/LiteLDev/Foo", variant: "client", named: true, requestRef: "github.com/LiteLDev/Foo#client"}, ok: true},
		{in: "https://github.com/LiteLDev/Foo/", want: packageRequest{identifier: "LiteLDev/Foo", packageID: "github.com/LiteLDev/Foo", requestRef: "github.com/LiteLDev/Foo"}, ok: true},
		{in: "LiteLDev/Foo#", want: packageRequest{identifier: "LiteLDev/Foo", packageID: "github.com/LiteLDev/Foo", named: true, requestRef: "github.com/LiteLDev/Foo"}, ok: true},
		{in: "github.com/LiteLDev/Foo#@1.0.0", want: packageRequest{identifier: "LiteLDev/Foo", packageID: "github.com/LiteLDev/Foo", named: true, requestRef: "github.com/LiteLDev/Foo"}, ok: true},
		{in: "LiteLDev/Foo#server@1.0.0", want: packageRequest{identifier: "LiteLDev/Foo#server", packageID: "github.com/LiteLDev/Foo", variant: "server", named: true, requestRef: "github.com/LiteLDev/Foo#server"}, ok: true},
		{in: "foo", ok: false},
		{in: "gitlab.com/a/b", ok: false},
		{in: "", ok: false},
	}
	for _, tt := range tests {
		got, ok := buildPackageRequest(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Fatalf("buildPackageRequest(%q) = %+v, %v; want %+v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

// Catalogue details for the variant chooser (rule A2: "client", then "",
// then the others by name, among the variants with a client entry for the
// platform). A version without "format" is read from a tooth.json: its
// legacy client variants are folded, and installing it asks for them again.
const (
	chooserDefaultOnly = `{"id":"github.com/LiteLDev/Foo","versions":[
		{"version":"1.0.0","format":4,"variants":{"":[{"side":"server","platform":"win-x64","deps":{}},{"side":"client","platform":"win-x64","deps":{}}]}}]}`
	chooserClientAndDefault = `{"id":"github.com/LiteLDev/Foo","versions":[
		{"version":"1.0.0","variants":{"":[{"side":"client","platform":"win-x64","deps":{}}],"client":[{"side":"client","platform":"win-x64","deps":{}}]}}]}`
	chooserNamed = `{"id":"github.com/LiteLDev/Foo","versions":[
		{"version":"2.0.0","format":4,"variants":{"":[{"side":"server","platform":"win-x64","deps":{}}],"zeta":[{"side":"client","platform":"win-x64","deps":{}}],"lua":[{"side":"client","platform":"win-x64","deps":{}}]}},
		{"version":"1.0.0","variants":{"client":[{"side":"client","platform":"win-x64","deps":{}}]}}]}`
	// LegacyScriptEngine as a tooth.json has it: the server builds in "" and
	// "lua", the client builds in "client" and "client_lua".
	chooserTooth = `{"id":"github.com/LiteLDev/Foo","versions":[
		{"version":"1.0.0","variants":{"":[{"side":"server","platform":"win-x64","deps":{}},{"side":"client","platform":"win-x64","deps":{}}],
		"lua":[{"side":"server","platform":"win-x64","deps":{}},{"side":"client","platform":"win-x64","deps":{}}]}}]}`
	chooserServerOnly = `{"id":"github.com/LiteLDev/Foo","versions":[
		{"version":"1.0.0","format":4,"variants":{"":[{"side":"server","platform":"win-x64","deps":{}}],"client":[{"side":"client","platform":"linux-x64","deps":{}}]}}]}`
)

func TestInstallPackageChoosesVariantFromCatalogue(t *testing.T) {
	for _, tc := range []struct {
		name, doc, version, want string
	}{
		{"default variant for both sides", chooserDefaultOnly, "1.0.0", "github.com/LiteLDev/Foo@1.0.0"},
		{"client before the default", chooserClientAndDefault, "1.0.0", "github.com/LiteLDev/Foo#client@1.0.0"},
		{"the others by name", chooserNamed, "2.0.0", "github.com/LiteLDev/Foo#lua@2.0.0"},
		{"over the version installed", chooserNamed, "1.0.0", "github.com/LiteLDev/Foo#client@1.0.0"},
		{"no client entry for the platform", chooserServerOnly, "1.0.0", "github.com/LiteLDev/Foo@1.0.0"},
		{"a tooth.json's client build", chooserTooth, "1.0.0", "github.com/LiteLDev/Foo#client@1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
			useFakePackageWorkspace(t, ws)
			useFakeCatalogue(t, map[string]string{"github.com/LiteLDev/Foo": tc.doc})
			if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", tc.version); got != "" {
				t.Fatalf("unexpected error code: %q", got)
			}
			ws.expect(t, []string{"install"}, [][]string{{tc.want}})
		})
	}
}

// A package the catalogue does not list falls back to the conventional
// client variant, then the variant "".
func TestInstallPackageUnlistedPackageFallsBack(t *testing.T) {
	ws := &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client@1.0.0", lip.CodeClientVariantInTOML)},
	}
	useFakePackageWorkspace(t, ws)
	useFakeCatalogue(t, map[string]string{})
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client@1.0.0"}, {"github.com/LiteLDev/Foo@1.0.0"}})
}

// An installed package is changed in place whatever its variant, without
// asking the catalogue; naming another variant installs that one.
func TestInstallPackageInstalledIdentityWins(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "lua", "1.0.0", true),
	}}
	useFakePackageWorkspace(t, ws)
	pkgFetchDetail = func(ctx context.Context, packageID string) (*lipcatalog.Detail, error) {
		t.Fatal("the catalogue is not asked for an installed package")
		return nil, nil
	}
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	// A variant named is looked up (a tooth.json release has its client
	// build elsewhere); this one is not listed.
	pkgFetchDetail = func(ctx context.Context, packageID string) (*lipcatalog.Detail, error) {
		return nil, &lip.Error{Code: lip.CodeNotFound, Message: "not found"}
	}
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update", "install"}, [][]string{{"github.com/LiteLDev/Foo#lua@2.0.0"}, {"github.com/LiteLDev/Foo@2.0.0"}})
}

// Without the catalogue, a request without a variant asks for the client
// variant; one naming it does so anyway.
func TestInstallPackageRequestsClientVariant(t *testing.T) {
	for _, identifier := range []string{"LiteLDev/Foo", "LiteLDev/Foo#client"} {
		ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
		useFakePackageWorkspace(t, ws)

		if got := InstallPackage(context.Background(), "Demo", identifier, "1.0.0"); got != "" {
			t.Fatalf("unexpected error code: %q", got)
		}
		ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#client@1.0.0"}})
	}
}

func TestInstallPackageRequestsBareRepositoryForEmptyVariant(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo@1.0.0"}})
}

// wrapNoClientVariant is the engine's failure to find a package for a
// request for a client variant, of a kind.
func wrapNoClientVariant(arg string, code string) error {
	return &lip.Error{
		Code:    code,
		Message: fmt.Sprintf("No package found for '%s' that can be installed in this workspace (client, win-x64).", arg),
	}
}

func wrapNoPackageFound(arg string) error {
	return &lip.Error{
		Code:    lip.CodeUnresolved,
		Message: fmt.Sprintf("No package found for '%s' that can be installed in this workspace (client, win-x64).", arg),
	}
}

// Without the catalogue, a package without a client variant (its variant ""
// has entries for both sides) is installed from its variant "".
func TestInstallPackageFallsBackToBareRepositoryWithoutClientVariant(t *testing.T) {
	ws := &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client@1.0.0", lip.CodeClientVariantInTOML)},
	}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client@1.0.0"}, {"github.com/LiteLDev/Foo@1.0.0"}})
}

// A failure to find another package (a pinned dependency) is not retried.
func TestInstallPackageDoesNotFallBackForAnotherPackage(t *testing.T) {
	ws := &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{wrapNoPackageFound("github.com/LiteLDev/Bar@1.0.0")},
	}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); !strings.HasPrefix(got, "ERR_PKG_INSTALL_FAILED: ") {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#client@1.0.0"}})
}

// A request for another variant than the installed one installs that
// variant instead of changing the installed one.
func TestInstallPackageOtherVariantIsInstalled(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "bar", "1.0.0", true),
	}}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#extra", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#bar", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "update"}, [][]string{{"github.com/LiteLDev/Foo#extra@2.0.0"}, {"github.com/LiteLDev/Foo#bar@2.0.0"}})
}

func TestIsPackageAlreadyExplicitlyInstalledForMatchesWholeID(t *testing.T) {
	err := fmt.Errorf("Cannot install 'github.com/LiteLDev/LeviLaminaExt@1.0.0': package 'github.com/LiteLDev/LeviLaminaExt' is already explicitly installed (version 1.0.0). %w", &lip.Error{Code: lip.CodeAlreadyInstalled, Message: "already explicitly installed"})
	if isPackageAlreadyExplicitlyInstalledFor(err, leviLaminaPackageID) {
		t.Fatal("LeviLaminaExt must not match LeviLamina")
	}
	if !isPackageAlreadyExplicitlyInstalledFor(err, "github.com/LiteLDev/LeviLaminaExt") {
		t.Fatal("expected a match")
	}
	migrated := fmt.Errorf("Cannot install 'github.com/LiteLDev/LeviLamina#client@1.0.0': package 'github.com/LiteLDev/LeviLamina#client' is already explicitly installed (version 1.0.0). %w", &lip.Error{Code: lip.CodeAlreadyInstalled, Message: "already explicitly installed"})
	if !isPackageAlreadyExplicitlyInstalledFor(migrated, leviLaminaPackageID) {
		t.Fatal("expected a match for the #client identity")
	}
}

func TestInstallPackageRequestsNonClientVariant(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#extra", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#extra@1.0.0"}})
}

// A package migrated from tooth_lock.json keeps its "#client" identity and is
// updated in place instead of being installed a second time.
func TestInstallPackageUpdatesMigratedClientIdentity(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", true),
	}}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.1.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update"}, [][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}})
}

// A dependency is installed explicitly under the identity it has, and a
// LeviLamina dependency is pinned under its recorded identity.
func TestInstallPackagePinsMigratedLeviLamina(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo":        migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", false),
		"github.com/liteldev/levilamina": migratedState("github.com/LiteLDev/LeviLamina", "client", "1.2.3", false),
	}}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#client@1.0.0", "github.com/LiteLDev/LeviLamina#client@1.2.3"}})
}

func TestInstallPackageRetriesWithoutPinnedLeviLamina(t *testing.T) {
	ws := &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/levilamina": migratedState("github.com/LiteLDev/LeviLamina", "", "1.2.3", false),
		},
		installErr: []error{fmt.Errorf("Cannot install 'github.com/LiteLDev/LeviLamina@1.2.3': package 'github.com/LiteLDev/LeviLamina' is already explicitly installed (version 1.2.3). %w", &lip.Error{Code: lip.CodeAlreadyInstalled, Message: "already explicitly installed"})},
	}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client@1.0.0", "github.com/LiteLDev/LeviLamina@1.2.3"},
		{"github.com/LiteLDev/Foo#client@1.0.0"},
	})
}

func TestInstallPackageFallsBackToUpdateWhenAlreadyExplicit(t *testing.T) {
	ws := &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{fmt.Errorf("Cannot install 'github.com/LiteLDev/Foo@1.0.0': package 'github.com/LiteLDev/Foo' is already explicitly installed (version 0.9.0). %w", &lip.Error{Code: lip.CodeAlreadyInstalled, Message: "already explicitly installed"})},
	}
	useFakePackageWorkspace(t, ws)

	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "update"}, [][]string{{"github.com/LiteLDev/Foo#client@1.0.0"}, {"github.com/LiteLDev/Foo#client@1.0.0"}})
}

func TestInstallPackageFailure(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}, installErr: []error{errors.New("network down")}}
	useFakePackageWorkspace(t, ws)

	// The result carries the engine's message after the code, for the GUI to explain.
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "ERR_PKG_INSTALL_FAILED: network down" {
		t.Fatalf("unexpected error code: %q", got)
	}
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", " "); got != "ERR_PKG_VERSION_REQUIRED" {
		t.Fatalf("unexpected error code: %q", got)
	}
	if got := InstallPackage(context.Background(), "Demo", "nope", "1.0.0"); got != "ERR_PKG_INVALID_IDENTIFIER" {
		t.Fatalf("unexpected error code: %q", got)
	}
}

func TestUninstallPackageUsesMigratedIdentity(t *testing.T) {
	ws := &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", true),
		},
		postStates: map[string]pkgmgr.PackageInstallState{},
	}
	useFakePackageWorkspace(t, ws)

	if got := UninstallPackage(context.Background(), "Demo", "LiteLDev/Foo"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"uninstall"}, [][]string{{"github.com/LiteLDev/Foo#client"}})
}

func TestUninstallPackageDependencyStates(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "", "1.0.0", false),
	}}
	useFakePackageWorkspace(t, ws)
	if got := UninstallPackage(context.Background(), "Demo", "LiteLDev/Foo"); got != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, nil, nil)

	ws = &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "", "1.0.0", true),
		},
		postStates: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "", "1.0.0", false),
		},
	}
	useFakePackageWorkspace(t, ws)
	if got := UninstallPackage(context.Background(), "Demo", "LiteLDev/Foo"); got != "ERR_PKG_DEMOTED_TO_DEPENDENCY" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"uninstall"}, [][]string{{"github.com/LiteLDev/Foo"}})
}

func TestGetPackageInstallStatesMatchesAnyVariant(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/levilamina": migratedState("github.com/LiteLDev/LeviLamina", "client", "1.2.3", true),
	}}
	useFakePackageWorkspace(t, ws)

	entries := GetPackageInstallStates(context.Background(), "Demo", []string{"LiteLDev/LeviLamina", "liteldev/levilamina#client", "LiteLDev/Other"})
	// The state of a package is matched by package id, whatever the variant.
	if len(entries) != 3 {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	for _, entry := range entries[:2] {
		if !entry.State.Installed || !entry.State.ExplicitInstalled || entry.State.InstalledVersion != "1.2.3" ||
			entry.State.PackageRef != "github.com/LiteLDev/LeviLamina#client" {
			t.Fatalf("unexpected state for %s: %+v", entry.IdentifierKey, entry.State)
		}
	}
	if entries[1].IdentifierKey != "liteldev/levilamina#client" || entries[1].State.Identifier != "liteldev/levilamina#client" {
		t.Fatalf("unexpected entry: %+v", entries[1])
	}
	if other := entries[2].State; other.Installed || other.PackageRef != "github.com/LiteLDev/Other" {
		t.Fatalf("unexpected state: %+v", other)
	}
}

func TestInstanceBackupPackageRestoreIdentifier(t *testing.T) {
	tests := []struct {
		item types.InstanceBackupModsPackage
		want string
	}{
		{item: types.InstanceBackupModsPackage{Identifier: "LiteLDev/Foo#client"}, want: "LiteLDev/Foo#client"},
		{item: types.InstanceBackupModsPackage{Identifier: "LiteLDev/Foo", Identity: "github.com/LiteLDev/Foo#extra"}, want: "github.com/LiteLDev/Foo#extra"},
		{item: types.InstanceBackupModsPackage{Identifier: "LiteLDev/Foo", Identity: "example.com/x"}, want: "LiteLDev/Foo"},
	}
	for _, tt := range tests {
		if got := instanceBackupPackageRestoreIdentifier(tt.item); got != tt.want {
			t.Fatalf("instanceBackupPackageRestoreIdentifier(%+v) = %q, want %q", tt.item, got, tt.want)
		}
		// Old "#client" identifiers and new ones request the same package.
		if req, ok := buildPackageRequest(instanceBackupPackageRestoreIdentifier(tt.item)); !ok || req.packageID != "github.com/LiteLDev/Foo" {
			t.Fatalf("restore identifier of %+v does not name the package: %+v", tt.item, req)
		}
	}
}

// clientBuildInRoleVariant is the engine's refusal of a request "X" over an
// installed lip.toml "X" whose release is a tooth.json with a client label.
func clientBuildInRoleVariant(arg string) error {
	return &lip.Error{
		Code:    lip.CodeClientBuildInRole,
		Message: fmt.Sprintf("Cannot use '%s': ... is read from a tooth.json, which keeps its client build in '...#client'.", arg),
	}
}

func roleBuildClash() error {
	return &lip.Error{
		Code:    lip.CodeRoleBuildClash,
		Message: "Cannot find versions of the requested packages and their dependencies that can all be installed together: ... is another build of the same package as ...",
	}
}

func TestPackageSwitchedIdentity(t *testing.T) {
	const foo = "github.com/LiteLDev/Foo"
	packageToml := func(ref string) error {
		return wrapNoClientVariant(ref+"@1.0.0", lip.CodeClientVariantInTOML)
	}
	tooth := func(ref string) error {
		return wrapNoClientVariant(ref+"@1.0.0", lip.CodeClientVariantInTooth)
	}
	for _, tc := range []struct {
		err       error
		ref       string
		orNoLabel bool
		want      string
	}{
		{packageToml(foo + "#client"), foo + "#client", false, foo},
		{packageToml(foo + "#client_lua"), foo + "#client_lua", false, foo + "#lua"},
		{tooth(foo + "#client"), foo + "#client", false, ""},
		{tooth(foo + "#client"), foo + "#client", true, foo},
		{wrapNoPackageFound(foo + "#client@1.0.0"), foo + "#client", true, ""},
		{packageToml(foo + "#client"), foo + "#lua", false, ""},
		{packageToml("github.com/LiteLDev/Bar#client"), foo + "#client", false, ""},
		{clientBuildInRoleVariant(foo + "@1.0.0"), foo, false, foo + "#client"},
		{clientBuildInRoleVariant(foo + "#lua@1.0.0"), foo + "#lua", false, foo + "#client_lua"},
		{roleBuildClash(), foo, false, ""},
		{nil, foo + "#client", true, ""},
	} {
		if got := pkgSwitchedIdentity(tc.err, tc.ref+"@1.0.0", tc.ref, tc.orNoLabel); got != tc.want {
			t.Errorf("pkgSwitchedIdentity(%v, %q, %v) = %q, want %q", tc.err, tc.ref, tc.orNoLabel, got, tc.want)
		}
	}
}

func TestInstallPackageMovesClientIdentityToPackageTomlRelease(t *testing.T) {
	ws := &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", true),
		},
		updateErrs: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client@2.0.0", lip.CodeClientVariantInTOML)},
	}
	useFakePackageWorkspace(t, ws)
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update", "update"}, [][]string{
		{"github.com/LiteLDev/Foo#client@2.0.0"}, {"github.com/LiteLDev/Foo@2.0.0"}})

	ws = &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client_lua", "1.0.0", false),
		},
		installErr: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client_lua@2.0.0", lip.CodeClientVariantInTOML)},
	}
	useFakePackageWorkspace(t, ws)
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client_lua@2.0.0"}, {"github.com/LiteLDev/Foo#lua@2.0.0"}})
}

// A release read from a tooth.json keeps "#client": no fallback is tried.
func TestInstallPackageKeepsClientIdentityForToothJSONRelease(t *testing.T) {
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", true),
	}}
	useFakePackageWorkspace(t, ws)
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.1.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update"}, [][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}})
}

// A backup restore requests the recorded identity ("#client" of an old
// record) at the recorded version, and falls back to the bare id only when
// that version has no client variant.
func TestRestoreOldClientRecord(t *testing.T) {
	item := types.InstanceBackupModsPackage{Identifier: "LiteLDev/Foo", PackageID: "github.com/LiteLDev/Foo",
		Identity: "github.com/LiteLDev/Foo#client", Version: "1.0.0", ExplicitInstalled: true}
	ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
	useFakePackageWorkspace(t, ws)
	if got := InstallPackage(context.Background(), "Demo", instanceBackupPackageRestoreIdentifier(item), item.Version); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#client@1.0.0"}})

	ws = &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client@2.0.0", lip.CodeClientVariantInTOML)},
	}
	useFakePackageWorkspace(t, ws)
	item.Version = "2.0.0"
	if got := InstallPackage(context.Background(), "Demo", instanceBackupPackageRestoreIdentifier(item), item.Version); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client@2.0.0"}, {"github.com/LiteLDev/Foo@2.0.0"}})
}

// The fallback to the bare id happens only for a release read from a
// lip.toml: not for a tooth.json release without the client label (its ""
// is a server build) when the client variant is installed or named, and not
// for other failures such as a download error.
func TestInstallPackageFallbackOnlyForPackageTomlRelease(t *testing.T) {
	for _, tc := range []struct {
		name, identifier string
		states           map[string]pkgmgr.PackageInstallState
		err              error
		wantCode         bool
		wantCalls        [][]string
	}{
		{"installed client, tooth.json without the label", "LiteLDev/Foo",
			map[string]pkgmgr.PackageInstallState{"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", false)},
			wrapNoClientVariant("github.com/LiteLDev/Foo#client@1.1.0", lip.CodeClientVariantInTooth), true,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}}},
		{"named client, tooth.json without the label", "LiteLDev/Foo#client", map[string]pkgmgr.PackageInstallState{},
			wrapNoClientVariant("github.com/LiteLDev/Foo#client@1.1.0", lip.CodeClientVariantInTooth), true,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}}},
		{"installed client, download error", "LiteLDev/Foo",
			map[string]pkgmgr.PackageInstallState{"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", false)},
			wrapNoPackageFound("github.com/LiteLDev/Foo#client@1.1.0"), true,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}}},
		{"catalogue unknown, tooth.json without the label", "LiteLDev/Foo", map[string]pkgmgr.PackageInstallState{},
			wrapNoClientVariant("github.com/LiteLDev/Foo#client@1.1.0", lip.CodeClientVariantInTooth), false,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}, {"github.com/LiteLDev/Foo@1.1.0"}}},
		{"installed client variant of a lip.toml (the package manager gives no signal)", "LiteLDev/Foo",
			map[string]pkgmgr.PackageInstallState{"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client", "1.0.0", false)},
			fmt.Errorf("No package found for 'github.com/LiteLDev/Foo#client@1.1.0' ... The installed"+
				" 'github.com/LiteLDev/Foo#client' is read from a lip.toml ... %w", &lip.Error{Code: lip.CodeUnresolved, Message: "no package found"}), true,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}}},
		{"catalogue unknown, download error", "LiteLDev/Foo", map[string]pkgmgr.PackageInstallState{},
			wrapNoPackageFound("github.com/LiteLDev/Foo#client@1.1.0"), true,
			[][]string{{"github.com/LiteLDev/Foo#client@1.1.0"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := &fakePackageWorkspace{states: tc.states, installErr: []error{tc.err}}
			useFakePackageWorkspace(t, ws)
			got := InstallPackage(context.Background(), "Demo", tc.identifier, "1.1.0")
			if (got != "") != tc.wantCode {
				t.Fatalf("unexpected error code: %q", got)
			}
			calls := make([]string, len(tc.wantCalls))
			for i := range calls {
				calls[i] = "install"
			}
			ws.expect(t, calls, tc.wantCalls)
		})
	}
}

// Rule 5 the other way: an installed package without a client variant is
// requested as it is (main's behaviour: a third-party lip.toml "X" with its
// own client variant, a tooth.json "X", an installed "X#lua" stay as they
// are), and as "X#client" only when the engine reports that the target release is
// a tooth.json keeping its client build there while the installed one is a
// lip.toml; the engine replaces it in place.
func TestInstallPackageMovesToToothJSONClientVariant(t *testing.T) {
	for _, variant := range []string{"", "lua"} {
		ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", variant, "2.0.0", true),
		}}
		useFakePackageWorkspace(t, ws)
		ref := ids.Identity("github.com/LiteLDev/Foo", variant)
		if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
			t.Fatalf("unexpected error code: %q", got)
		}
		ws.expect(t, []string{"update"}, [][]string{{ref + "@1.0.0"}})
	}

	ws := &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "", "2.0.0", true),
		},
		updateErrs: []error{clientBuildInRoleVariant("github.com/LiteLDev/Foo@1.0.0")},
	}
	useFakePackageWorkspace(t, ws)
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update", "update"}, [][]string{{"github.com/LiteLDev/Foo@1.0.0"}, {"github.com/LiteLDev/Foo#client@1.0.0"}})

	// A dependency (install), and a backup restore of the recorded identity.
	ws = &fakePackageWorkspace{
		states: map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "", "2.0.0", false),
		},
		installErr: []error{clientBuildInRoleVariant("github.com/LiteLDev/Foo@1.0.0")},
	}
	useFakePackageWorkspace(t, ws)
	item := types.InstanceBackupModsPackage{Identifier: "LiteLDev/Foo", PackageID: "github.com/LiteLDev/Foo",
		Identity: "github.com/LiteLDev/Foo", Version: "1.0.0", ExplicitInstalled: true}
	if got := InstallPackage(context.Background(), "Demo", instanceBackupPackageRestoreIdentifier(item), item.Version); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{{"github.com/LiteLDev/Foo@1.0.0"}, {"github.com/LiteLDev/Foo#client@1.0.0"}})
}

// A pinned "LeviLamina#client" is dropped only when the engine fails to solve
// because of it and the lip.toml LeviLamina the package needs
// (ErrRoleBuildClash); any other failure (another LeviLamina#client version
// needed, a hook or a download) keeps it and fails.
func TestInstallPackageRetriesWithoutClientVariantPin(t *testing.T) {
	pinned := map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/levilamina": migratedState("github.com/LiteLDev/LeviLamina", "client", "1.2.3", false),
	}
	// The retry runs only when its dry run leaves LeviLamina as pinned or
	// as the bare lip.toml identity; otherwise the pinned failure stands.
	for _, tc := range []struct {
		name    string
		planned []pkgmgr.PlannedPackage
		planErr error
		retried bool
	}{
		{"lip.toml LeviLamina", []pkgmgr.PlannedPackage{{Identity: leviLaminaPackageID, ID: leviLaminaPackageID, Version: "2.0.0"}}, nil, true},
		{"kept as pinned", []pkgmgr.PlannedPackage{{Identity: leviLaminaPackageID + "#client", ID: leviLaminaPackageID, Variant: "client", Version: "1.2.3", FromToothJSON: true}}, nil, true},
		{"another tooth.json version", []pkgmgr.PlannedPackage{{Identity: leviLaminaPackageID + "#client", ID: leviLaminaPackageID, Variant: "client", Version: "1.3.0", FromToothJSON: true}}, nil, false},
		{"tooth.json server build", []pkgmgr.PlannedPackage{{Identity: leviLaminaPackageID, ID: leviLaminaPackageID, Version: "1.3.0", FromToothJSON: true}}, nil, false},
		{"no LeviLamina", []pkgmgr.PlannedPackage{{Identity: "github.com/LiteLDev/Foo", ID: "github.com/LiteLDev/Foo", Version: "1.0.0"}}, nil, false},
		{"dry run fails", nil, errors.New("Cannot find versions"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := &fakePackageWorkspace{states: pinned, installErr: []error{roleBuildClash()}, planned: tc.planned, planErr: tc.planErr}
			useFakePackageWorkspace(t, ws)
			got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#", "1.0.0")
			calls := []string{"install", "plan"}
			args := [][]string{{"github.com/LiteLDev/Foo@1.0.0", "github.com/LiteLDev/LeviLamina#client@1.2.3"},
				{"github.com/LiteLDev/Foo@1.0.0"}}
			if tc.retried {
				// The retry requests the LeviLamina the dry run planned.
				planned := tc.planned[0].Identity + "@" + tc.planned[0].Version
				calls, args = append(calls, "install"), append(args, []string{"github.com/LiteLDev/Foo@1.0.0", planned})
				if got != "" {
					t.Fatalf("unexpected error code: %q", got)
				}
			} else if !strings.Contains(got, "another build of the same package") {
				t.Fatalf("not the pinned failure: %q", got)
			}
			ws.expect(t, calls, args)
		})
	}

	for _, err := range []error{
		errors.New("Cannot find versions of the requested packages and their dependencies"),
		errors.New("In the post_install hook of github.com/LiteLDev/Foo, the command 'x' failed."),
		wrapNoPackageFound("github.com/LiteLDev/Foo@1.0.0"),
	} {
		ws := &fakePackageWorkspace{states: pinned, installErr: []error{err}}
		useFakePackageWorkspace(t, ws)
		if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#", "1.0.0"); got == "" {
			t.Fatalf("%v: succeeded", err)
		}
		ws.expect(t, []string{"install"}, [][]string{
			{"github.com/LiteLDev/Foo@1.0.0", "github.com/LiteLDev/LeviLamina#client@1.2.3"}})
	}
}

func TestBuildPackageRequestOfCurseForge(t *testing.T) {
	for _, in := range []string{"curseforge.com/238222", "CurseForge.com/238222", "https://curseforge.com/238222"} {
		req, ok := buildPackageRequest(in)
		if !ok || req.packageID != "curseforge.com/238222" || req.requestRef != "curseforge.com/238222" || !req.named {
			t.Errorf("%q: %+v, %v", in, req, ok)
		}
	}
	for _, in := range []string{"curseforge.com/0123", "curseforge.com/238222#client"} {
		if _, ok := buildPackageRequest(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

// A variant of the catalogue at a tooth.json release is asked for as the
// legacy client variant that holds its client build; without that label the
// variant itself is installed. An installed legacy client variant is the
// catalogue's variant it is folded into.
func TestInstallPackageAsksForLegacyClientVariants(t *testing.T) {
	for _, tc := range []struct{ identifier, want string }{
		{"LiteLDev/Foo#", "github.com/LiteLDev/Foo#client@1.0.0"},
		{"LiteLDev/Foo#lua", "github.com/LiteLDev/Foo#client_lua@1.0.0"},
		{"LiteLDev/Foo#client_lua", "github.com/LiteLDev/Foo#client_lua@1.0.0"},
	} {
		ws := &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
		useFakePackageWorkspace(t, ws)
		useFakeCatalogue(t, map[string]string{"github.com/LiteLDev/Foo": chooserTooth})
		if got := InstallPackage(context.Background(), "Demo", tc.identifier, "1.0.0"); got != "" {
			t.Fatalf("%s: unexpected error code: %q", tc.identifier, got)
		}
		ws.expect(t, []string{"install"}, [][]string{{tc.want}})
	}

	// The release has no "client_lua" label after all.
	ws := &fakePackageWorkspace{
		states:     map[string]pkgmgr.PackageInstallState{},
		installErr: []error{wrapNoClientVariant("github.com/LiteLDev/Foo#client_lua@1.0.0", lip.CodeClientVariantInTooth)},
	}
	useFakePackageWorkspace(t, ws)
	useFakeCatalogue(t, map[string]string{"github.com/LiteLDev/Foo": chooserTooth})
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#lua", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install", "install"}, [][]string{
		{"github.com/LiteLDev/Foo#client_lua@1.0.0"}, {"github.com/LiteLDev/Foo#lua@1.0.0"}})

	// A lip.toml release is asked for as it is.
	ws = &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{}}
	useFakePackageWorkspace(t, ws)
	useFakeCatalogue(t, map[string]string{"github.com/LiteLDev/Foo": chooserNamed})
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#lua", "2.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"install"}, [][]string{{"github.com/LiteLDev/Foo#lua@2.0.0"}})

	// An installed "client_lua" is updated in place for "lua".
	ws = &fakePackageWorkspace{states: map[string]pkgmgr.PackageInstallState{
		"github.com/liteldev/foo": migratedState("github.com/LiteLDev/Foo", "client_lua", "1.0.0", true),
	}}
	useFakePackageWorkspace(t, ws)
	useFakeCatalogue(t, map[string]string{"github.com/LiteLDev/Foo": chooserTooth})
	if got := InstallPackage(context.Background(), "Demo", "LiteLDev/Foo#lua", "1.0.0"); got != "" {
		t.Fatalf("unexpected error code: %q", got)
	}
	ws.expect(t, []string{"update"}, [][]string{{"github.com/LiteLDev/Foo#client_lua@1.0.0"}})
}
