package mcservice

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

// An isolated GDK instance "Demo" with one player, whose content the
// package engine installs.
func setupContentInstance(t *testing.T) string {
	t.Helper()
	restoreLeviLaminaTestDeps(t)
	// The package engine loads the configuration, whose data root wins: a
	// configuration of the test's own, rooted in a temp folder.
	tmp := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(tmp, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(tmp, "local"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	config.Forget()
	t.Cleanup(config.Forget)
	if err := os.MkdirAll(apppath.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(config.AppConfig{BaseRoot: filepath.Join(tmp, "base")}); err != nil {
		t.Fatal(err)
	}
	instances, err := apppath.InstancesDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(instances, "Demo")
	if err := versions.WriteMeta(dir, versions.VersionMeta{Name: "Demo", GameVersion: "1.21.130.3", Type: "release",
		PackageType: versions.PackageTypeGDK, EnableIsolation: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Minecraft Bedrock", "Users", "111", "games", "com.mojang", "minecraftWorlds"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkgResolveTargetDir = resolvePackageTargetDir
	return dir
}

func installedIDs(t *testing.T, dir string) []string {
	t.Helper()
	sf, err := packagefile.ReadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	if sf == nil {
		return out
	}
	for i := range sf.Packages {
		p := &sf.Packages[i]
		if p.Manifest == nil {
			continue
		}
		out = append(out, ids.Identity(p.Manifest.ID, p.Variant)+"@"+p.Manifest.Version)
	}
	sort.Strings(out)
	return out
}

func TestInstallLocalPackageInstallsContentPackages(t *testing.T) {
	dir := setupContentInstance(t)
	ctx := context.Background()
	files := t.TempDir()
	mod := filepath.Join(files, "Chat.mcmod")
	writeZip(t, mod, map[string]string{
		"Chat/manifest.json": `{"name":"BetterChat","entry":"chat.dll","version":"1.2.0","type":"native"}`,
		"Chat/chat.dll":      "x",
	})
	pack := filepath.Join(files, "RP.mcpack")
	writeZip(t, pack, map[string]string{"manifest.json": `{"header":{"name":"RP","uuid":"AAAAAAAA-0000-0000-0000-000000000001",` +
		`"version":[1,0,0]},"modules":[{"type":"resources"}]}`})
	world := filepath.Join(files, "Sky.mcworld")
	writeZip(t, world, map[string]string{"level.dat": "x", "levelname.txt": "Sky"})

	for _, p := range []string{mod, pack, world} {
		if code := InstallLocalPackageFor(ctx, "Demo", "", p); code != "" {
			t.Fatalf("%s: %s", filepath.Base(p), code)
		}
	}
	want := []string{"levimc.internal/mcmod/BetterChat@1.2.0",
		"levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001@1.0.0", "levimc.internal/mcworld/sky@0.0.0"}
	if got := installedIDs(t, dir); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("installed %v", got)
	}
	for _, p := range []string{"mods/BetterChat/chat.dll",
		"Minecraft Bedrock/Users/Shared/games/com.mojang/resource_packs/aaaaaaaa-0000-0000-0000-000000000001/manifest.json",
		"Minecraft Bedrock/Users/111/games/com.mojang/minecraftWorlds/Sky/level.dat"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	// The archives are kept in the instance, never the files picked.
	entries, _ := os.ReadDir(filepath.Join(dir, ".lip", "local"))
	if len(entries) != 3 {
		t.Fatalf(".lip/local %v", entries)
	}

	// Importing them again replaces them; a world of that name is kept and
	// reported.
	writeZip(t, mod, map[string]string{
		"Chat/manifest.json": `{"name":"BetterChat","entry":"chat.dll","version":"1.3.0","type":"native"}`,
		"Chat/chat.dll":      "y",
	})
	if code := InstallLocalPackageFor(ctx, "Demo", "", mod); code != "" {
		t.Fatalf("mod again: %s", code)
	}
	if code := InstallLocalPackageFor(ctx, "Demo", "111", world); code != ErrWorldExistsSkipped {
		t.Fatalf("world again: %q", code)
	}
	got := installedIDs(t, dir)
	if len(got) != 3 || got[0] != "levimc.internal/mcmod/BetterChat@1.3.0" {
		t.Fatalf("after importing again %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "mods", "BetterChat", "chat.dll")); string(b) != "y" {
		t.Fatalf("mod %q", b)
	}

	// The mods page deletes it as the package it is.
	if code := DeleteMod(ctx, "Demo", "BetterChat"); code != "" {
		t.Fatalf("delete: %s", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "BetterChat")); !os.IsNotExist(err) {
		t.Fatalf("mod left: %v", err)
	}

	// Content that is none of these is not a package.
	plain := filepath.Join(files, "plain.zip")
	writeZip(t, plain, map[string]string{"readme.txt": "x"})
	if code := InstallLocalPackageFor(ctx, "Demo", "", plain); code == "" {
		t.Fatal("installed a plain zip")
	}
}

func TestOpeningAnInstanceAdoptsItsContent(t *testing.T) {
	dir := setupContentInstance(t)
	if err := os.MkdirAll(filepath.Join(dir, "mods", "Hand"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "mods", "Hand", "manifest.json"),
		[]byte(`{"name":"Hand","entry":"h.dll","version":"2.0.0","type":"native"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "mods", "Hand", "h.dll"), []byte("h"), 0o644)
	states, err := pkgmgr.ListPackageStates(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	state, ok := states[pkgmgr.PackageKey("levimc.internal/mcmod/Hand")]
	if !ok || !state.ExplicitInstalled || state.InstalledVersion != "2.0.0" || len(state.Folders) != 1 || state.Folders[0] != "Hand" {
		t.Fatalf("states %+v", states)
	}
}

func TestInstallContentIntoSharedUWPData(t *testing.T) {
	dir := setupContentInstance(t)
	// A UWP instance that is not isolated keeps its content in the package
	// family's LocalState, outside the instance.
	if err := versions.WriteMeta(dir, versions.VersionMeta{Name: "Demo", GameVersion: "1.21.130.3", Type: "release",
		PackageType: versions.PackageTypeUWP}); err != nil {
		t.Fatal(err)
	}
	com := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "Microsoft.MinecraftUWP_8wekyb3d8bbwe", "LocalState",
		"games", "com.mojang")
	files := t.TempDir()
	pack := filepath.Join(files, "RP.mcpack")
	writeZip(t, pack, map[string]string{"manifest.json": `{"header":{"name":"RP","uuid":"aaaaaaaa-0000-0000-0000-000000000009",` +
		`"version":[1,0,0]},"modules":[{"type":"resources"}]}`})
	world := filepath.Join(files, "Sky.mcworld")
	writeZip(t, world, map[string]string{"level.dat": "x", "levelname.txt": "Sky"})
	for _, p := range []string{pack, world} {
		if code := InstallLocalPackageFor(context.Background(), "Demo", "", p); code != "" {
			t.Fatalf("%s: %s", filepath.Base(p), code)
		}
	}
	for _, p := range []string{filepath.Join(com, "resource_packs", "aaaaaaaa-0000-0000-0000-000000000009", "manifest.json"),
		filepath.Join(com, "minecraftWorlds", "Sky", "level.dat")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%v", err)
		}
	}
	// The state records the files outside the instance by their absolute paths.
	sf, _ := packagefile.ReadState(dir)
	found := false
	for _, p := range sf.Packages {
		for _, f := range p.Files {
			found = found || f == filepath.ToSlash(filepath.Join(com, "resource_packs", "aaaaaaaa-0000-0000-0000-000000000009", "manifest.json"))
		}
	}
	if !found {
		t.Fatalf("state %+v", sf.Packages)
	}
	// A mod needs GDK.
	mod := filepath.Join(files, "m.mcmod")
	writeZip(t, mod, map[string]string{"manifest.json": `{"name":"M","entry":"m.dll","version":"1.0.0","type":"native"}`, "m.dll": "x"})
	if code := InstallLocalPackageFor(context.Background(), "Demo", "", mod); code != "ERR_UWP_UNSUPPORTED_FEATURE" {
		t.Fatalf("mod: %q", code)
	}
}
