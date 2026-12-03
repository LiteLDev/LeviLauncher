package mcservice

import (
	"context"
	"errors"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

func TestGetPackageInstallStatesBatchQuery(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(targetName string) (string, string) {
		if targetName != "Demo" {
			t.Fatalf("unexpected target name: %s", targetName)
		}
		return `C:\demo`, ""
	}
	pkgListPackageStates = func(ctx context.Context, workDir string) (map[string]pkgmgr.PackageInstallState, error) {
		if workDir != `C:\demo` {
			t.Fatalf("unexpected work dir: %s", workDir)
		}
		return map[string]pkgmgr.PackageInstallState{
			"github.com/liteldev/foo": {
				Identity:          "github.com/LiteLDev/Foo#client",
				Installed:         true,
				ExplicitInstalled: true,
				InstalledVersion:  "1.2.3",
			},
		}, nil
	}

	entries := GetPackageInstallStates(context.Background(), "Demo", []string{
		"LiteLDev/Foo",
		"LiteLDev/Bar",
	})
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	if entries[0].IdentifierKey != "LiteLDev/Foo" {
		t.Fatalf("unexpected first identifier key: %q", entries[0].IdentifierKey)
	}
	if !entries[0].State.Installed || !entries[0].State.ExplicitInstalled {
		t.Fatalf("expected first package to be explicitly installed, got %+v", entries[0].State)
	}
	if entries[0].State.InstalledVersion != "1.2.3" {
		t.Fatalf("unexpected installed version: %q", entries[0].State.InstalledVersion)
	}

	if entries[1].IdentifierKey != "LiteLDev/Bar" {
		t.Fatalf("unexpected second identifier key: %q", entries[1].IdentifierKey)
	}
	if entries[1].State.Installed {
		t.Fatalf("expected second package to be absent, got %+v", entries[1].State)
	}
}

func TestGetPackageInstallStatesTimeoutOrCancellation(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(targetName string) (string, string) {
		return `C:\demo`, ""
	}
	pkgListPackageStates = func(ctx context.Context, workDir string) (map[string]pkgmgr.PackageInstallState, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	entries := GetPackageInstallStates(ctx, "Demo", []string{"LiteLDev/Foo"})
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].State.Error != "ERR_PKG_QUERY_FAILED" {
		t.Fatalf("unexpected error code: %q", entries[0].State.Error)
	}
}

func TestGetPackageInstallStatesRPCFailure(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(targetName string) (string, string) {
		return `C:\demo`, ""
	}
	pkgListPackageStates = func(ctx context.Context, workDir string) (map[string]pkgmgr.PackageInstallState, error) {
		return nil, errors.New("rpc exploded")
	}

	entries := GetPackageInstallStates(context.Background(), "Demo", []string{"LiteLDev/Foo"})
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].State.Error != "ERR_PKG_QUERY_FAILED" {
		t.Fatalf("unexpected error code: %q", entries[0].State.Error)
	}
}

func restorePackageQueryDeps(t *testing.T) {
	t.Helper()
	originalList := pkgListPackageStates
	originalResolve := pkgResolveTargetDir
	originalInstall := pkgInstallPackages
	originalUpdate := pkgUpdatePackages
	originalUninstall := pkgUninstallPackages
	originalPlan := pkgPlanPackages
	t.Cleanup(func() {
		pkgPlanPackages = originalPlan
		pkgListPackageStates = originalList
		pkgResolveTargetDir = originalResolve
		pkgInstallPackages = originalInstall
		pkgUpdatePackages = originalUpdate
		pkgUninstallPackages = originalUninstall
	})
}
