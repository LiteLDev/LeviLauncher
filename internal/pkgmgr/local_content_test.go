package pkgmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
)

const localPackID = "levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001"

const localPackFolder = "Minecraft Bedrock/Users/Shared/games/com.mojang/resource_packs/UJ9NDcYQovw="

const localPackSnapshot = `{"format":4,"side":"client","platform":"win-x64","packages":[
  {"manifest":{"format":4,"id":"levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001","version":"1.0.0",
    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcpack","src":"content/RP.mcpack"}]}]}},
   "variant":"","explicit":true,"ref":"file:///tmp/RP.mcpack",
   "files":["Minecraft Bedrock/Users/Shared/games/com.mojang/resource_packs/UJ9NDcYQovw=/manifest.json",
     "Minecraft Bedrock/Users/Shared/games/com.mojang/resource_packs/UJ9NDcYQovw=/textures/a.png"],"worlds":[]},
  {"manifest":{"format":4,"id":"github.com/example/remote","version":"1.0.0",
    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcmod","urls":["https://example.invalid/mod.mcmod"]}]}]}},
   "variant":"","explicit":true,"ref":"github.com/example/remote","commit":"0123456789abcdef0123456789abcdef01234567","files":["mods/remote/mod.dll"]}
]}`

func writeLocalPack(t *testing.T, snapshot string) (dir, target string) {
	t.Helper()
	dir = t.TempDir()
	target = filepath.Join(dir, filepath.FromSlash(localPackFolder))
	if err := os.MkdirAll(filepath.Join(target, "textures"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.json", "textures/a.png"} {
		if err := os.WriteFile(filepath.Join(target, filepath.FromSlash(name)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lf, err := pkgfile.ParseWorkspace([]byte(snapshot), "state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := pkgfile.SaveWorkspace(dir, lf); err != nil {
		t.Fatal(err)
	}
	return dir, target
}

func TestLocalPackRemovalOffline(t *testing.T) {
	state := useFakeEngine(t)

	t.Run("removes only the selected local pack", func(t *testing.T) {
		dir, target := writeLocalPack(t, localPackSnapshot)
		if code := UninstallLocalPack(dir, target); code != "" {
			t.Fatal(code)
		}
		lf, _, err := pkgfile.LoadWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.Packages) != 1 || lf.Packages[0].Manifest == nil {
			t.Fatalf("packages %+v", lf.Packages)
		}
		if id := install.LockedIdentity(&lf.Packages[0]); id != "github.com/example/remote" {
			t.Fatalf("kept %s", id)
		}
		if state.closes != 0 {
			t.Fatal("pack deletion opened the general solver")
		}
	})

	t.Run("keeps a pack a dependent requires", func(t *testing.T) {
		snapshot := strings.Replace(localPackSnapshot,
			`"assets":[{"type":"mcmod"`,
			`"deps":{"`+localPackID+`":"*"},"assets":[{"type":"mcmod"`, 1)
		dir, target := writeLocalPack(t, snapshot)
		if code := UninstallLocalPack(dir, target); code != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
			t.Fatalf("dependency: %q", code)
		}
	})

	t.Run("keeps an implicit pack", func(t *testing.T) {
		snapshot := strings.Replace(localPackSnapshot,
			`"explicit":true,"ref":"file:///tmp/RP.mcpack"`,
			`"explicit":false,"ref":"file:///tmp/RP.mcpack"`, 1)
		dir, target := writeLocalPack(t, snapshot)
		if code := UninstallLocalPack(dir, target); code != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
			t.Fatalf("implicit package: %q", code)
		}
	})

	t.Run("keeps a pack the folder only partly owns", func(t *testing.T) {
		const behaviorPack = "Minecraft Bedrock/Users/Shared/games/com.mojang/behavior_packs/UJ9NDcYQovw="
		snapshot := strings.Replace(localPackSnapshot,
			`/textures/a.png"]`,
			`/textures/a.png","`+behaviorPack+`/manifest.json"]`, 1)
		dir, target := writeLocalPack(t, snapshot)
		behavior := filepath.Join(dir, filepath.FromSlash(behaviorPack))
		if err := os.MkdirAll(behavior, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(behavior, "manifest.json"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := UninstallLocalPack(dir, target); code != "" {
			t.Fatal(code)
		}
		lf, _, err := pkgfile.LoadWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.Packages) != 2 {
			t.Fatalf("detached a pack that writes outside its folder: %+v", lf.Packages)
		}
	})

	const addonFolder = "Minecraft Bedrock/Users/Shared/games/com.mojang/behavior_packs/UJ9NDcYQovw="

	addonSnapshot := func() string {
		snapshot := strings.Replace(localPackSnapshot, localPackID, "levimc.internal/mcaddon/RP", 1)
		snapshot = strings.Replace(snapshot, `"type":"mcpack"`, `"type":"mcaddon"`, 1)
		return strings.Replace(snapshot, `/textures/a.png"]`,
			`/textures/a.png","`+addonFolder+`/manifest.json"]`, 1)
	}
	writeAddonFolder := func(t *testing.T, dir string) {
		t.Helper()
		behavior := filepath.Join(dir, filepath.FromSlash(addonFolder))
		if err := os.MkdirAll(behavior, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(behavior, "manifest.json"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("keeps an add-on with another folder", func(t *testing.T) {
		dir, target := writeLocalPack(t, addonSnapshot())
		writeAddonFolder(t, dir)
		if code := UninstallLocalPack(dir, target); code != "" {
			t.Fatal(code)
		}
		lf, _, err := pkgfile.LoadWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.Packages) != 2 {
			t.Fatalf("detached part of an add-on: %+v", lf.Packages)
		}
	})

	t.Run("removes an add-on with its first folder deleted", func(t *testing.T) {
		dir, target := writeLocalPack(t, addonSnapshot())
		writeAddonFolder(t, dir)
		if code := UninstallLocalPack(dir, target); code != "" {
			t.Fatal(code)
		}
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(dir, filepath.FromSlash(addonFolder))
		if code := UninstallLocalPack(dir, other); code != "" {
			t.Fatal(code)
		}
		lf, _, err := pkgfile.LoadWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.Packages) != 1 || install.LockedIdentity(&lf.Packages[0]) != "github.com/example/remote" {
			t.Fatalf("add-on left: %+v", lf.Packages)
		}
	})

	t.Run("removes an add-on of one folder", func(t *testing.T) {
		dir, target := writeLocalPack(t, addonSnapshot())
		if code := UninstallLocalPack(dir, target); code != "" {
			t.Fatal(code)
		}
		lf, _, err := pkgfile.LoadWorkspace(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.Packages) != 1 || install.LockedIdentity(&lf.Packages[0]) != "github.com/example/remote" {
			t.Fatalf("add-on left: %+v", lf.Packages)
		}
	})

	t.Run("reports a missing target", func(t *testing.T) {
		dir, _ := writeLocalPack(t, localPackSnapshot)
		if code := UninstallLocalPack(dir, filepath.Join(dir, "missing")); code != "ERR_INVALID_PATH" {
			t.Fatalf("missing target: %q", code)
		}
	})
}
