package app

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/cli"
	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

func setupE2EEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(tmp, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(tmp, "local"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	apppath.SetBaseRootOverride("")
	config.Forget()
	t.Cleanup(func() {
		apppath.SetBaseRootOverride("")
		config.Forget()
	})
	if err := os.MkdirAll(apppath.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	baseRoot := filepath.Join(tmp, "base")
	if err := config.Save(config.AppConfig{BaseRoot: baseRoot}); err != nil {
		t.Fatal(err)
	}
	return baseRoot
}

func makeE2EZipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeE2EZip(t *testing.T, dst string, files map[string][]byte) string {
	t.Helper()
	if err := os.WriteFile(dst, makeE2EZipBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func createE2EWorld(t *testing.T, dir, levelName string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), []byte("level-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "levelname.txt"), []byte(levelName), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestE2EImportAndUpdatePacksDoNotOverlapWorlds(t *testing.T) {
	setupE2EEnv(t)
	instances, err := apppath.InstancesDir()
	if err != nil {
		t.Fatal(err)
	}
	instDir := filepath.Join(instances, "Demo")
	if err := versions.WriteMeta(instDir, versions.VersionMeta{
		Name:            "Demo",
		GameVersion:     "1.21.130.3",
		Type:            "release",
		PackageType:     versions.PackageTypeGDK,
		EnableIsolation: true,
	}); err != nil {
		t.Fatal(err)
	}

	roots := mcservice.GetContentRoots("Demo")
	worldA := filepath.Join(roots.UsersRoot, "111", "games", "com.mojang", "minecraftWorlds", "WorldA")
	worldB := filepath.Join(roots.UsersRoot, "111", "games", "com.mojang", "minecraftWorlds", "WorldB")
	worldC := filepath.Join(roots.UsersRoot, "222", "games", "com.mojang", "minecraftWorlds", "WorldC")
	createE2EWorld(t, worldA, "World A")
	createE2EWorld(t, worldB, "World B")
	createE2EWorld(t, worldC, "World C")

	const existingWorldABP = `[ { "pack_id": "99999999-9999-9999-9999-999999999999", "version": [1, 0, 0] } ]`
	if err := os.WriteFile(filepath.Join(worldA, "world_behavior_packs.json"), []byte(existingWorldABP), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewImportService(&Minecraft{ctx: context.Background()})
	downloads := t.TempDir()

	// 1. Import an .mcaddon (nested BP .mcpack + RP directory) via GUI ImportService.
	nestedBPV1 := makeE2EZipBytes(t, map[string][]byte{
		"manifest.json": []byte(`{"header":{"name":"HeavyBP","uuid":"11111111-1111-1111-1111-111111111111","version":[1,0,0]},"modules":[{"type":"data"}]}`),
	})
	addonPath := writeE2EZip(t, filepath.Join(downloads, "HeavyAddon.mcaddon"), map[string][]byte{
		"bp.mcpack":        nestedBPV1,
		"RP/manifest.json": []byte(`{"header":{"name":"HeavyRP","uuid":"22222222-2222-2222-2222-222222222222","version":[1,0,0]},"modules":[{"type":"resources"}]}`),
	})
	if code := svc.ImportResource("Demo", "", addonPath, false); code != "" {
		t.Fatalf("ImportResource v1 failed: %s", code)
	}

	assertWorldsUntouched := func(step string) {
		t.Helper()
		gotA, err := os.ReadFile(filepath.Join(worldA, "world_behavior_packs.json"))
		if err != nil {
			t.Fatalf("%s: read WorldA behavior packs: %v", step, err)
		}
		if string(gotA) != existingWorldABP {
			t.Fatalf("%s: WorldA world_behavior_packs.json modified: %s", step, gotA)
		}
		for _, p := range []string{
			filepath.Join(worldA, "world_resource_packs.json"),
			filepath.Join(worldB, "world_behavior_packs.json"),
			filepath.Join(worldB, "world_resource_packs.json"),
			filepath.Join(worldC, "world_behavior_packs.json"),
			filepath.Join(worldC, "world_resource_packs.json"),
		} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatalf("%s: unexpected pack list written to existing world: %s", step, p)
			}
		}
	}

	bpManifestPath := filepath.Join(roots.BehaviorPacks, "11111111-1111-1111-1111-111111111111", "manifest.json")
	rpManifestPath := filepath.Join(roots.ResourcePacks, "22222222-2222-2222-2222-222222222222", "manifest.json")
	for _, p := range []string{bpManifestPath, rpManifestPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("v1 pack not installed at %s: %v", p, err)
		}
	}
	assertWorldsUntouched("after v1 mcaddon import")

	// 2. Re-import a newer version of the same .mcaddon (exercises the update path).
	nestedBPV2 := makeE2EZipBytes(t, map[string][]byte{
		"manifest.json": []byte(`{"header":{"name":"HeavyBP","uuid":"11111111-1111-1111-1111-111111111111","version":[2,0,0]},"modules":[{"type":"data"}]}`),
	})
	writeE2EZip(t, addonPath, map[string][]byte{
		"bp.mcpack":        nestedBPV2,
		"RP/manifest.json": []byte(`{"header":{"name":"HeavyRP","uuid":"22222222-2222-2222-2222-222222222222","version":[2,0,0]},"modules":[{"type":"resources"}]}`),
	})
	if code := svc.ImportResource("Demo", "", addonPath, false); code != "" {
		t.Fatalf("ImportResource v2 update failed: %s", code)
	}
	bpData, err := os.ReadFile(bpManifestPath)
	if err != nil || !strings.Contains(string(bpData), "[2,0,0]") {
		t.Fatalf("expected updated BP manifest v2, got %q (err=%v)", bpData, err)
	}
	assertWorldsUntouched("after v2 mcaddon update")

	// 3. Import a standalone .mcpack via the real CLI `import` command.
	standaloneRP := writeE2EZip(t, filepath.Join(downloads, "StandaloneRP.mcpack"), map[string][]byte{
		"manifest.json": []byte(`{"header":{"name":"StandaloneRP","uuid":"33333333-3333-3333-3333-333333333333","version":[1,0,0]},"modules":[{"type":"resources"}]}`),
	})
	if exitCode := cli.Run([]string{"import", "-i", "Demo", standaloneRP}); exitCode != 0 {
		t.Fatalf("cli import failed with exit code %d", exitCode)
	}
	if _, err := os.Stat(filepath.Join(roots.ResourcePacks, "33333333-3333-3333-3333-333333333333", "manifest.json")); err != nil {
		t.Fatalf("CLI imported pack missing: %v", err)
	}
	assertWorldsUntouched("after CLI mcpack import")

	// 4. Uninstall the addon via package management; packs are removed and worlds stay untouched.
	if code := mcservice.UninstallPackage(context.Background(), "Demo", "levimc.internal/mcaddon/heavyaddon"); code != "" {
		t.Fatalf("UninstallPackage failed: %s", code)
	}
	for _, p := range []string{bpManifestPath, rpManifestPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("uninstalled pack file still exists: %s", p)
		}
	}
	assertWorldsUntouched("after addon uninstall")
}

func TestE2EModpackWithWorldActivatesOnlyBundledWorld(t *testing.T) {
	setupE2EEnv(t)
	instances, err := apppath.InstancesDir()
	if err != nil {
		t.Fatal(err)
	}
	instDir := filepath.Join(instances, "Demo")
	if err := versions.WriteMeta(instDir, versions.VersionMeta{
		Name:            "Demo",
		GameVersion:     "1.21.130.3",
		Type:            "release",
		PackageType:     versions.PackageTypeGDK,
		EnableIsolation: true,
	}); err != nil {
		t.Fatal(err)
	}

	roots := mcservice.GetContentRoots("Demo")
	worldsRoot := filepath.Join(roots.UsersRoot, "111", "games", "com.mojang", "minecraftWorlds")
	existingWorld := filepath.Join(worldsRoot, "ExistingWorld")
	createE2EWorld(t, existingWorld, "Existing World")

	bundledWorldZip := makeE2EZipBytes(t, map[string][]byte{
		"level.dat":     []byte("bundled-world"),
		"levelname.txt": []byte("Adventure"),
	})
	bundledAddonZip := makeE2EZipBytes(t, map[string][]byte{
		"BP/manifest.json": []byte(`{"header":{"name":"AdvBP","uuid":"44444444-4444-4444-4444-444444444444","version":[1,0,0]},"modules":[{"type":"data"}]}`),
		"RP/manifest.json": []byte(`{"header":{"name":"AdvRP","uuid":"55555555-5555-5555-5555-555555555555","version":[1,0,0]},"modules":[{"type":"resources"}]}`),
	})
	lipToml := `format = 4
id = "example.local/adventure-bundle"
version = "1.0.0"

[[variants.""]]
side = "client"
platform = "` + pkgmgr.HostPlatform() + `"

[[variants."".assets]]
type = "mcworld"
src = "content/Adventure.mcworld"

[[variants."".assets]]
type = "mcaddon"
src = "content/Adventure.mcaddon"
`
	bundlePath := writeE2EZip(t, filepath.Join(t.TempDir(), "adventure-bundle.zip"), map[string][]byte{
		"lip.toml":                  []byte(lipToml),
		"content/Adventure.mcworld": bundledWorldZip,
		"content/Adventure.mcaddon": bundledAddonZip,
	})

	svc := NewImportService(&Minecraft{ctx: context.Background()})
	if code := svc.ImportResource("Demo", "111", bundlePath, false); code != "" {
		t.Fatalf("ImportResource bundle failed: %s", code)
	}

	// Bundled world receives both packs activated.
	advDir := filepath.Join(worldsRoot, "Adventure")
	bpList, err := os.ReadFile(filepath.Join(advDir, "world_behavior_packs.json"))
	if err != nil || !strings.Contains(string(bpList), "44444444-4444-4444-4444-444444444444") {
		t.Fatalf("bundled world missing behavior pack activation: %q (err=%v)", bpList, err)
	}
	rpList, err := os.ReadFile(filepath.Join(advDir, "world_resource_packs.json"))
	if err != nil || !strings.Contains(string(rpList), "55555555-5555-5555-5555-555555555555") {
		t.Fatalf("bundled world missing resource pack activation: %q (err=%v)", rpList, err)
	}

	// Pre-existing world remains completely untouched.
	for _, f := range []string{"world_behavior_packs.json", "world_resource_packs.json"} {
		if _, err := os.Stat(filepath.Join(existingWorld, f)); !os.IsNotExist(err) {
			t.Fatalf("pre-existing world unexpectedly modified with %s", f)
		}
	}
}

func TestE2EUWPImportPacksDoesNotModifyExistingWorlds(t *testing.T) {
	setupE2EEnv(t)
	instances, err := apppath.InstancesDir()
	if err != nil {
		t.Fatal(err)
	}
	instDir := filepath.Join(instances, "UWPDemo")
	if err := versions.WriteMeta(instDir, versions.VersionMeta{
		Name:        "UWPDemo",
		GameVersion: "1.21.130.3",
		Type:        "release",
		PackageType: versions.PackageTypeUWP,
	}); err != nil {
		t.Fatal(err)
	}

	com := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "Microsoft.MinecraftUWP_8wekyb3d8bbwe", "LocalState", "games", "com.mojang")
	uwpWorldA := filepath.Join(com, "minecraftWorlds", "UWPWorldA")
	uwpWorldB := filepath.Join(com, "minecraftWorlds", "UWPWorldB")
	createE2EWorld(t, uwpWorldA, "UWP World A")
	createE2EWorld(t, uwpWorldB, "UWP World B")

	const existingRP = `[ { "pack_id": "88888888-8888-8888-8888-888888888888", "version": [1, 0, 0] } ]`
	if err := os.WriteFile(filepath.Join(uwpWorldA, "world_resource_packs.json"), []byte(existingRP), 0o644); err != nil {
		t.Fatal(err)
	}

	addonPath := writeE2EZip(t, filepath.Join(t.TempDir(), "UWPAddon.mcaddon"), map[string][]byte{
		"BP/manifest.json": []byte(`{"header":{"name":"UWPBP","uuid":"66666666-6666-6666-6666-666666666666","version":[1,0,0]},"modules":[{"type":"data"}]}`),
		"RP/manifest.json": []byte(`{"header":{"name":"UWPRP","uuid":"77777777-7777-7777-7777-777777777777","version":[1,0,0]},"modules":[{"type":"resources"}]}`),
	})

	svc := NewImportService(&Minecraft{ctx: context.Background()})
	if code := svc.ImportResource("UWPDemo", "", addonPath, false); code != "" {
		t.Fatalf("UWP ImportResource failed: %s", code)
	}

	for _, p := range []string{
		filepath.Join(com, "behavior_packs", "66666666-6666-6666-6666-666666666666", "manifest.json"),
		filepath.Join(com, "resource_packs", "77777777-7777-7777-7777-777777777777", "manifest.json"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("UWP pack not installed at %s: %v", p, err)
		}
	}

	gotA, err := os.ReadFile(filepath.Join(uwpWorldA, "world_resource_packs.json"))
	if err != nil || string(gotA) != existingRP {
		t.Fatalf("UWPWorldA world_resource_packs.json modified: %q (err=%v)", gotA, err)
	}
	for _, p := range []string{
		filepath.Join(uwpWorldA, "world_behavior_packs.json"),
		filepath.Join(uwpWorldB, "world_behavior_packs.json"),
		filepath.Join(uwpWorldB, "world_resource_packs.json"),
	} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("unexpected pack list written to existing UWP world: %s", p)
		}
	}
}
