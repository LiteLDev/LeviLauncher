package mcservice

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

const arkeFixtureJSON = `{
  "id": "github.com/LiteLDev/Arke",
  "name": "Arke",
  "owner": "LiteLDev",
  "side": ["client"],
  "platform": ["win-x64"],
  "latest": {"variant": "client", "version": "0.1.1"},
  "versions": [
    {
      "version": "0.1.1",
      "released": "2026-11-08T03:02:57Z",
      "variants": {
        "client": [
          {
            "side": "client",
            "platform": "win-x64",
            "deps": {"github.com/LiteLDev/LeviLamina#client": "26.60.*"}
          }
        ]
      }
    },
    {
      "version": "0.1.0",
      "released": "2026-11-07T15:01:40Z",
      "variants": {
        "client": [
          {
            "side": "client",
            "platform": "win-x64",
            "deps": {"github.com/LiteLDev/LeviLamina#client": "26.60.*"}
          }
        ]
      }
    }
  ]
}`

func arkeDetail(t *testing.T) *lipcatalog.Detail {
	t.Helper()
	var d lipcatalog.Detail
	if err := json.Unmarshal([]byte(arkeFixtureJSON), &d); err != nil {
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
		pkgTargetPlatform, arkeGameVersion
	t.Cleanup(func() {
		pkgFetchDetail, fetchLeviLaminaVersionDB, pkgTargetPlatform, arkeGameVersion = originalFetch, originalDB,
			originalPlatform, originalGame
	})
	pkgTargetPlatform = "osx-arm64"
	arkeGameVersion = func(string) string { return "1.26.60.4" }
	pkgFetchDetail = func(context.Context, string) (*lipcatalog.Detail, error) { return detail, nil }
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
