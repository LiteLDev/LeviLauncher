package mcservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

// arkeDetail is the catalogue detail of Arke in the catalogue fixtures.
func arkeDetail(t *testing.T) *modindex.Detail {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "modindex", "testdata", "github.com", "LiteLDev", "Arke", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d modindex.Detail
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestEnsureArkeKeepsAnInstalledArke(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(string) (string, string) { return t.TempDir(), "" }
	pkgListPackageStates = func(context.Context, string) (map[string]pkgmgr.PackageInstallState, error) {
		return map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/arke": {Identity: "github.com/LiteLDev/Arke#client", ID: "github.com/LiteLDev/Arke",
				Variant: "client", Installed: true, ExplicitInstalled: true, InstalledVersion: "0.1.0"},
		}, nil
	}
	pkgInstallPackages = func(context.Context, string, []string) error {
		t.Fatal("Arke is installed already")
		return nil
	}
	if err := EnsureArke(context.Background(), "Demo"); err != "" {
		t.Fatalf("EnsureArke = %q", err)
	}
}

func TestEnsureArkeInstallsArkeForTheInstalledLeviLamina(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(string) (string, string) { return t.TempDir(), "" }
	pkgListPackageStates = func(context.Context, string) (map[string]pkgmgr.PackageInstallState, error) {
		return map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/levilamina": {Identity: "github.com/LiteLDev/LeviLamina#client",
				ID: "github.com/LiteLDev/LeviLamina", Variant: "client", Installed: true,
				ExplicitInstalled: true, InstalledVersion: "26.60.8"},
		}, nil
	}
	detail := arkeDetail(t)
	originalFetch, originalDB, originalPlatform, originalGame := pkgFetchDetail, fetchLeviLaminaVersionDB,
		modindex.TargetPlatform, arkeGameVersion
	t.Cleanup(func() {
		pkgFetchDetail, fetchLeviLaminaVersionDB, modindex.TargetPlatform, arkeGameVersion = originalFetch, originalDB,
			originalPlatform, originalGame
	})
	// The launcher's own platform does not matter: macOS runs the Windows
	// game, and Arke is built for Windows only.
	modindex.TargetPlatform = "osx-arm64"
	arkeGameVersion = func(string) string { return "1.26.60.4" }
	pkgFetchDetail = func(context.Context, string) (*modindex.Detail, error) { return detail, nil }
	fetchLeviLaminaVersionDB = func() (map[string][]string, error) {
		return map[string][]string{"1.26.60.4": {"26.60.8"}}, nil
	}
	var got [][]string
	pkgInstallPackages = func(_ context.Context, _ string, packages []string) error {
		got = append(got, append([]string{}, packages...))
		return nil
	}
	if err := EnsureArke(context.Background(), "Demo"); err != "" {
		t.Fatalf("EnsureArke = %q", err)
	}
	if len(got) != 1 || !strings.EqualFold(got[0][0], "github.com/LiteLDev/Arke#client@0.1.1") {
		t.Fatalf("installed %v, want github.com/LiteLDev/Arke#client@0.1.1", got)
	}
}
