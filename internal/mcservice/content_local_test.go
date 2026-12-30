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
	"github.com/liteldev/LeviLauncher/internal/contentmgr"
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

	if code := UninstallPackage(ctx, "Demo", "levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001"); code != "" {
		t.Fatalf("uninstall pack: %s", code)
	}
	if _, err := os.Stat(filepath.Join(GetContentRoots("Demo").ResourcePacks, "aaaaaaaa-0000-0000-0000-000000000001", "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("pack still on disk: %v", err)
	}
	if got := installedIDs(t, dir); len(got) != 1 || !strings.Contains(got[0], "/mcworld/") {
		t.Fatalf("after pack uninstall: %v", got)
	}
	if code := InstallLocalPackageFor(ctx, "Demo", "", pack); code != "" {
		t.Fatalf("reinstall pack: %s", code)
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
	if states := GetInstalledPackageStates(context.Background(), "Demo"); len(states) != 2 {
		t.Fatalf("missing shared content in resource management: %+v", states)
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
	if code := UninstallPackage(context.Background(), "Demo", "levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000009"); code != "" {
		t.Fatalf("uninstall shared pack: %s", code)
	}
	if _, err := os.Stat(filepath.Join(com, "resource_packs", "aaaaaaaa-0000-0000-0000-000000000009", "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("shared pack still on disk: %v", err)
	}
	mgr := contentmgr.New(contentmgr.Deps{GetContentRoots: GetContentRoots, ListDir: ListDir, BeforeDeleteWorld: UninstallLocalWorld})
	if code := mgr.DeleteWorld("Demo", filepath.Join(com, "minecraftWorlds", "Sky")); code != "" || len(installedIDs(t, dir)) != 0 {
		t.Fatalf("delete shared world: %q %v", code, installedIDs(t, dir))
	}
	// A mod needs GDK.
	mod := filepath.Join(files, "m.mcmod")
	writeZip(t, mod, map[string]string{"manifest.json": `{"name":"M","entry":"m.dll","version":"1.0.0","type":"native"}`, "m.dll": "x"})
	if code := InstallLocalPackageFor(context.Background(), "Demo", "", mod); code != "ERR_UWP_UNSUPPORTED_FEATURE" {
		t.Fatalf("mod: %q", code)
	}
}

func TestDeleteLocalWorldByPath(t *testing.T) {
	oldLookup := signedInPackageGamertag
	t.Cleanup(func() { signedInPackageGamertag = oldLookup })
	signedInPackageGamertag = func() string {
		t.Error("deleting a known world should not need an account lookup")
		return ""
	}
	dir := setupContentInstance(t)
	ctx := context.Background()
	archive := filepath.Join(t.TempDir(), "Sky.mcworld")
	writeZip(t, archive, map[string]string{"level.dat": "x", "levelname.txt": "Sky"})
	if code := InstallLocalPackageFor(ctx, "Demo", "111", archive); code != "" {
		t.Fatal(code)
	}
	roots := GetContentRoots("Demo")
	world := func(player string) string {
		return filepath.Join(roots.UsersRoot, player, "games", "com.mojang", "minecraftWorlds", "Sky")
	}
	mgr := contentmgr.New(contentmgr.Deps{GetContentRoots: GetContentRoots, ListDir: ListDir, BeforeDeleteWorld: UninstallLocalWorld})
	if err := os.MkdirAll(world("222"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Dir(world("111")), t.TempDir(), filepath.Join(world("111"), "db")} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		if got := mgr.DeleteWorld("Demo", path); got != "ERR_INVALID_PATH" {
			t.Fatalf("accepted %q: %s", path, got)
		}
	}
	if code := mgr.DeleteWorld("Demo", world("222")); code != "" || len(installedIDs(t, dir)) != 1 {
		t.Fatalf("other player's world affected package: %s", code)
	}
	if err := os.MkdirAll(world("222"), 0755); err != nil {
		t.Fatal(err)
	}
	if code := mgr.DeleteWorld("Demo", world("111")); code != "" {
		t.Fatal(code)
	}
	if _, err := os.Stat(world("111")); !os.IsNotExist(err) || len(installedIDs(t, dir)) != 0 {
		t.Fatalf("world or package left: %v %v", err, installedIDs(t, dir))
	}
	if _, err := os.Stat(world("222")); err != nil {
		t.Fatal(err)
	}
	signedInPackageGamertag = oldLookup
	if code := InstallLocalPackageFor(ctx, "Demo", "111", archive); code != "" {
		t.Fatal(code)
	}
	if code := UninstallPackage(ctx, "Demo", "levimc.internal/mcworld/sky"); code != "" {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(world("111"), "level.dat")); err != nil {
		t.Fatalf("ordinary package uninstall lost the save: %v", err)
	}
}

func TestLocalContentIdentifiers(t *testing.T) {
	for _, kind := range []string{"mcmod", "mcpack", "mcworld", "mcaddon"} {
		id := "levimc.internal/" + kind + "/Example"
		if req, ok := buildPackageRequest(id); !ok || req.packageID != id || req.requestRef != id {
			t.Fatalf("lost identity %s: %+v", id, req)
		}
	}
	for _, invalid := range []string{"levimc.internal/mcpack", "levimc.internal/other/a", "levimc.internal/mcpack/a/b", "levimc.internal/mcpack/a#client"} {
		if _, ok := buildPackageRequest(invalid); ok {
			t.Errorf("accepted %s", invalid)
		}
	}
}

func TestDeleteWorldDoesNotAdoptOtherSaves(t *testing.T) {
	dir := setupContentInstance(t)
	archive := filepath.Join(t.TempDir(), "Sky.mcworld")
	writeZip(t, archive, map[string]string{"level.dat": "x", "levelname.txt": "Sky"})
	if code := InstallLocalPackageFor(context.Background(), "Demo", "111", archive); code != "" {
		t.Fatal(code)
	}
	worlds := filepath.Join(GetContentRoots("Demo").UsersRoot, "111", "games", "com.mojang", "minecraftWorlds")
	other := filepath.Join(worlds, "Other")
	if err := os.MkdirAll(other, 0755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"level.dat": "x", "levelname.txt": "Other"} {
		if err := os.WriteFile(filepath.Join(other, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	mgr := contentmgr.New(contentmgr.Deps{GetContentRoots: GetContentRoots, ListDir: ListDir, BeforeDeleteWorld: UninstallLocalWorld})
	target := filepath.Join(worlds, "Sky")
	statePath := filepath.Join(dir, filepath.FromSlash(packagefile.StateFileName))
	rawState, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	implicitState := strings.Replace(string(rawState), `"explicit": true`, `"explicit": false`, 1)
	if implicitState == string(rawState) {
		implicitState = strings.Replace(string(rawState), `"explicit":true`, `"explicit":false`, 1)
	}
	if err := os.WriteFile(statePath, []byte(implicitState), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := mgr.DeleteWorld("Demo", target); code != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("dependency guard: %q", code)
	}
	if err := os.WriteFile(statePath, rawState, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := mgr.DeleteWorld("Demo", target); code != "" {
		t.Fatal(code)
	}
	if got := installedIDs(t, dir); len(got) != 0 {
		t.Fatalf("unexpected adoption: %v", got)
	}
	if b, err := os.ReadFile(filepath.Join(other, "levelname.txt")); err != nil || string(b) != "Other" {
		t.Fatalf("other save changed: %q %v", b, err)
	}
}

// A standalone pack import, replacement, and uninstall must leave unrelated
// remote packages untouched without resolving or downloading their assets.
func TestStandalonePackPreservesUnrelatedRemotePackage(t *testing.T) {
	dir := setupContentInstance(t)
	ctx := context.Background()
	const snapshot = `{"format":4,"side":"client","platform":"win-x64","packages":[
	  {"manifest":{"format":4,"id":"github.com/example/remote","version":"1.0.0",
	    "variants":{"":[{"side":"client","platform":"win-x64","assets":[{"type":"mcmod","urls":["https://example.invalid/mod.mcmod"]}]}]}},
	   "variant":"","explicit":true,"ref":"github.com/example/remote","commit":"0123456789abcdef0123456789abcdef01234567","files":["mods/remote/mod.dll"]}
	]}`
	statePath := filepath.Join(dir, filepath.FromSlash(packagefile.StateFileName))
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(snapshot), 0o644); err != nil {
		t.Fatal(err)
	}
	const id = "levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001"
	for _, major := range []string{"1", "2"} {
		pack := filepath.Join(t.TempDir(), "RP.mcpack")
		writeZip(t, pack, map[string]string{"manifest.json": `{"header":{"name":"RP","uuid":"AAAAAAAA-0000-0000-0000-000000000001","version":[` + major + `,0,0]},"modules":[{"type":"resources"}]}`})
		if code := InstallLocalPackageFor(ctx, "Demo", "111", pack); code != "" {
			t.Fatal(code)
		}
		if got := installedIDs(t, dir); len(got) != 2 || got[1] != id+"@"+major+".0.0" {
			t.Fatalf("installed %v", got)
		}
	}
	if err := pkgmgr.UninstallPackages(ctx, dir, []string{id}, false); err != nil {
		t.Fatal(err)
	}
	if got := installedIDs(t, dir); len(got) != 1 || got[0] != "github.com/example/remote@1.0.0" {
		t.Fatalf("unrelated remote package changed: %v", got)
	}
}

func TestDeleteLocalPackByPath(t *testing.T) {
	dir := setupContentInstance(t)
	ctx := context.Background()
	archive := filepath.Join(t.TempDir(), "RP.mcpack")
	writeZip(t, archive, map[string]string{
		"manifest.json": `{"header":{"name":"RP","uuid":"AAAAAAAA-0000-0000-0000-00000000000A",` +
			`"version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		"textures/a.png": "x",
	})
	if code := InstallLocalPackageFor(ctx, "Demo", "", archive); code != "" {
		t.Fatal(code)
	}
	roots := GetContentRoots("Demo")
	entries, err := os.ReadDir(roots.ResourcePacks)
	if err != nil || len(entries) != 1 {
		t.Fatalf("resource packs %v %v", entries, err)
	}
	target := filepath.Join(roots.ResourcePacks, entries[0].Name())
	mgr := contentmgr.New(contentmgr.Deps{GetContentRoots: GetContentRoots, ListDir: ListDir, BeforeDeletePack: UninstallLocalPack})
	if code := mgr.DeletePack("Demo", target); code != "" {
		t.Fatal(code)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("pack folder left: %v", err)
	}
	if got := installedIDs(t, dir); len(got) != 0 {
		t.Fatalf("pack record left after its folder was deleted: %v", got)
	}
	// The same file imports again as a fresh package.
	if code := InstallLocalPackageFor(ctx, "Demo", "", archive); code != "" {
		t.Fatal(code)
	}
	if got := installedIDs(t, dir); len(got) != 1 {
		t.Fatalf("reimport installed %v", got)
	}
}

func TestInstallingPacksDoesNotModifyExistingWorlds(t *testing.T) {
	_ = setupContentInstance(t)
	ctx := context.Background()
	roots := GetContentRoots("Demo")
	worldsRoot := filepath.Join(roots.UsersRoot, "111", "games", "com.mojang", "minecraftWorlds")
	worldA := filepath.Join(worldsRoot, "WorldA")
	worldB := filepath.Join(worldsRoot, "WorldB")
	for _, w := range []string{worldA, worldB} {
		if err := os.MkdirAll(w, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(w, "level.dat"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const existingBP = `[ { "pack_id": "99999999-9999-9999-9999-999999999999", "version": [1, 0, 0] } ]`
	if err := os.WriteFile(filepath.Join(worldA, "world_behavior_packs.json"), []byte(existingBP), 0o644); err != nil {
		t.Fatal(err)
	}

	addon := filepath.Join(t.TempDir(), "Heavy.mcaddon")
	writeZip(t, addon, map[string]string{
		"BP/manifest.json": `{"header":{"name":"HeavyBP","uuid":"11111111-1111-1111-1111-111111111111","version":[1,0,0]},"modules":[{"type":"data"}]}`,
		"RP/manifest.json": `{"header":{"name":"HeavyRP","uuid":"22222222-2222-2222-2222-222222222222","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
	})
	if code := InstallLocalPackageFor(ctx, "Demo", "", addon); code != "" {
		t.Fatalf("install addon: %s", code)
	}

	// Both packs are installed into the instance's pack folders.
	for _, p := range []string{
		filepath.Join(roots.BehaviorPacks, "11111111-1111-1111-1111-111111111111", "manifest.json"),
		filepath.Join(roots.ResourcePacks, "22222222-2222-2222-2222-222222222222", "manifest.json"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected installed pack %s: %v", p, err)
		}
	}

	// Existing worlds must remain untouched.
	gotA, err := os.ReadFile(filepath.Join(worldA, "world_behavior_packs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotA) != existingBP {
		t.Fatalf("WorldA world_behavior_packs.json was modified: %s", gotA)
	}
	for _, untouched := range []string{
		filepath.Join(worldA, "world_resource_packs.json"),
		filepath.Join(worldB, "world_behavior_packs.json"),
		filepath.Join(worldB, "world_resource_packs.json"),
	} {
		if _, err := os.Stat(untouched); !os.IsNotExist(err) {
			t.Fatalf("unexpected pack list written to existing world: %s", untouched)
		}
	}
}
