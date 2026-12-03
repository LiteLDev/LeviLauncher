package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// The files a package that depends on another writes over it are overrides
// (protocol/workspace.md §4).

func (h *harness) overridesDir() string { return install.OverridesDirectory(h.root) }

func lockedNamed(t *testing.T, lf *pkgmodel.LockFile, identity string) pkgmodel.LockedPackage {
	t.Helper()
	for _, p := range lf.Packages {
		if install.LockedIdentity(&p) == identity {
			return p
		}
	}
	t.Fatalf("%s is not installed: %v", identity, lf.Packages)
	return pkgmodel.LockedPackage{}
}

func (h *harness) wantContent(rel, want string) {
	h.t.Helper()
	if got := h.read(rel); got != want {
		h.t.Fatalf("%s = %q, want %q", rel, got, want)
	}
}

func TestInstallDependentOverridesFileAndUninstallRestoresOriginalAndPrunesBackup(t *testing.T) {
	h := newHarness(t)
	h.addTag(libID, "1.0.0", "lip.toml", pkgJSON(libID, "1.0.0", selfAsset("cfg.ini", "cfg.ini")),
		"cfg.ini", "lib-default")
	h.addTag(appID, "1.0.0", "lip.toml", pkgJSON(appID, "1.0.0", `"deps": { "`+libID+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "app-override")

	h.must(h.install(libID))
	h.wantContent("cfg.ini", "lib-default")

	h.must(h.install(appID))
	h.wantContent("cfg.ini", "app-override")
	app := lockedNamed(t, h.lock(), appID)
	if len(app.Overrides) != 1 || app.Overrides[0].Path != "cfg.ini" || app.Overrides[0].Owner != libID {
		t.Fatalf("overrides = %+v", app.Overrides)
	}
	if _, err := os.Stat(filepath.Join(h.overridesDir(), app.Overrides[0].Backup)); err != nil {
		t.Fatalf("backup: %v", err)
	}

	h.must(h.uninstall(appID))
	h.wantContent("cfg.ini", "lib-default")
	if _, err := os.Stat(h.overridesDir()); !os.IsNotExist(err) {
		t.Fatalf("overrides directory left: %v", err)
	}

	h.must(h.uninstall(libID))
	if h.exists("cfg.ini") {
		t.Fatal("cfg.ini left after uninstalling lib")
	}
}

func TestInstallMultiLayerOverrideStackRestoresLayerByLayer(t *testing.T) {
	const top, mid, base = "example.com/top", "example.com/mid", "example.com/base"
	h := newHarness(t)
	h.addTag(base, "1.0.0", "lip.toml", pkgJSON(base, "1.0.0", selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "base")
	h.addTag(mid, "1.0.0", "lip.toml", pkgJSON(mid, "1.0.0", `"deps": { "`+base+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "mid")
	h.addTag(top, "1.0.0", "lip.toml", pkgJSON(top, "1.0.0", `"deps": { "`+mid+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "top")

	h.must(h.install(base))
	h.must(h.install(mid))
	h.must(h.install(top))
	h.wantContent("cfg.ini", "top")

	h.must(h.uninstall(top))
	h.wantContent("cfg.ini", "mid")
	h.must(h.uninstall(mid))
	h.wantContent("cfg.ini", "base")
}

func TestInstallTransitiveDependencyOverrideSucceedsAndRestores(t *testing.T) {
	const top, mid, base = "example.com/top", "example.com/mid", "example.com/base"
	h := newHarness(t)
	h.addTag(base, "1.0.0", "lip.toml", pkgJSON(base, "1.0.0", selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "base")
	h.addTag(mid, "1.0.0", "lip.toml", pkgJSON(mid, "1.0.0", `"deps": { "`+base+`": "1.0.0" }`))
	h.addTag(top, "1.0.0", "lip.toml", pkgJSON(top, "1.0.0", `"deps": { "`+mid+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "top")

	h.must(h.install(base))
	h.must(h.install(top))
	h.wantContent("cfg.ini", "top")

	h.must(h.uninstall(top))
	h.wantContent("cfg.ini", "base")
}

func TestInstallOverrideWithPreserveWritesOverDependencyAndKeepsOnUninstall(t *testing.T) {
	h := newHarness(t)
	h.addTag(libID, "1.0.0", "lip.toml", pkgJSON(libID, "1.0.0", selfAsset("cfg.ini", "cfg.ini")),
		"cfg.ini", "lib-default")
	h.addTag(appID, "1.0.0", "lip.toml", pkgJSON(appID, "1.0.0", `"deps": { "`+libID+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")+`, "preserve": [ "cfg.ini" ]`), "cfg.ini", "app-override")

	h.must(h.install(libID))
	h.must(h.install(appID))
	h.wantContent("cfg.ini", "app-override")

	h.addFile("cfg.ini", "user-edited")
	h.must(h.uninstall(appID))
	h.wantContent("cfg.ini", "user-edited")
}

func TestUpdateOverriddenDependencyReinstallsOverriderWithNewBackup(t *testing.T) {
	h := newHarness(t)
	h.addTag(libID, "1.0.0", "lip.toml", pkgJSON(libID, "1.0.0", selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "lib-v1")
	h.addTag(libID, "1.1.0", "lip.toml", pkgJSON(libID, "1.1.0", selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "lib-v2")
	h.addTag(appID, "1.0.0", "lip.toml", pkgJSON(appID, "1.0.0", `"deps": { "`+libID+`": "^1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")), "cfg.ini", "app-override")

	h.must(h.install(libID + "@1.0.0"))
	h.must(h.install(appID))
	h.wantContent("cfg.ini", "app-override")

	h.must(h.update(libID))
	h.wantContent("cfg.ini", "app-override")

	h.must(h.uninstall(appID))
	h.wantContent("cfg.ini", "lib-v2")
}

func TestInstallOverrideFailsInPostInstallRollsBackToOriginalFile(t *testing.T) {
	h := newHarness(t)
	h.addTag(libID, "1.0.0", "lip.toml", pkgJSON(libID, "1.0.0", selfAsset("cfg.ini", "cfg.ini")),
		"cfg.ini", "lib-default")
	h.addTag(appID, "1.0.0", "lip.toml", pkgJSON(appID, "1.0.0", `"deps": { "`+libID+`": "1.0.0" }, `+
		selfAsset("cfg.ini", "cfg.ini")+`, "hooks": { "post_install": [ "boom" ] }`), "cfg.ini", "app-override")
	h.failing["boom"] = true

	h.must(h.install(libID))
	if err := h.install(appID); err == nil {
		t.Fatal("install succeeded")
	}
	h.wantContent("cfg.ini", "lib-default")
	if n := len(h.lock().Packages); n != 1 {
		t.Fatalf("%d packages installed", n)
	}
	if _, err := os.Stat(h.overridesDir()); !os.IsNotExist(err) {
		t.Fatalf("overrides directory left after the rollback: %v", err)
	}
}
