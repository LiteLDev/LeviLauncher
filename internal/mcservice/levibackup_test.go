package mcservice

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

func setupLevibackupEnv(t *testing.T) (string, string) {
	t.Helper()
	_, appDataDir, versionsDir := setupInstanceBackupEnv(t)
	instanceBackupWriteLegacyFormat = false
	return appDataDir, versionsDir
}

func writeLevibackupTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const levibackupTestPackUUID = "0a1b2c3d-0000-4000-8000-000000000001"

func createLevibackupSource(t *testing.T, versionsDir, appDataDir string) {
	t.Helper()
	dir := createTestInstance(t, versionsDir, "Source", versions.VersionMeta{GameVersion: "1.21.80", EnableIsolation: true})
	gameData := createTestGameDataDir(t, dir, appDataDir, false, true)
	player := filepath.Join(gameData, "Users", "PlayerOne", "games", "com.mojang")
	shared := filepath.Join(gameData, "Users", "Shared", "games", "com.mojang")
	writeLevibackupTestFile(t, filepath.Join(player, "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")
	writeLevibackupTestFile(t, filepath.Join(shared, "behavior_packs", "MyPack", "manifest.json"),
		`{"format_version":2,"header":{"name":"My Pack","uuid":"`+strings.ToUpper(levibackupTestPackUUID)+`","version":[1,0,0]},"modules":[]}`)
	writeLevibackupTestFile(t, filepath.Join(player, "config", "settings.json"), "{}")
	writeLevibackupTestFile(t, filepath.Join(dir, "mods", "raw_mod", "manifest.json"), `{"name":"raw"}`)
	writeLevibackupTestFile(t, filepath.Join(dir, "mods", "pkg_mod", "manifest.json"), `{"name":"pkg"}`)
	writeLevibackupTestFile(t, filepath.Join(dir, "mods", "pkg_mod", "config", "config.json"), `{"answer":42}`)
	writeLevibackupTestFile(t, filepath.Join(dir, "mods", "pkg_mod", "pkg.dll"), "MZ")
}

func levibackupTestPackages() []types.InstanceBackupModsPackage {
	return []types.InstanceBackupModsPackage{
		{Identifier: "LiteLDev/Foo", Version: "2.0.0", ExplicitInstalled: true, Folders: []string{"pkg_mod"}},
	}
}

// stubLevibackupInstall installs a package by creating the Mod folder
// pkg_mod.
func stubLevibackupInstall(t *testing.T, versionsDir string) *[]string {
	t.Helper()
	installed := stubInstanceBackupPackages(t, "")
	inner := instanceBackupInstallPackage
	instanceBackupInstallPackage = func(ctx context.Context, target, identifier, version string) string {
		writeLevibackupTestFile(t, filepath.Join(versionsDir, target, "mods", "pkg_mod", "manifest.json"), `{"name":"pkg"}`)
		writeLevibackupTestFile(t, filepath.Join(versionsDir, target, "mods", "pkg_mod", "config", "config.json"), `{"answer":0}`)
		return inner(ctx, target, identifier, version)
	}
	return installed
}

func TestBackupInstanceWritesLevibackup(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	createLevibackupSource(t, versionsDir, appDataDir)
	result := BackupInstance("Source", types.InstanceBackupRequest{
		Scopes:       []string{"gameData", "mods"},
		ScopeModes:   map[string]string{"gameData": instanceBackupModeSafe},
		ModsPackages: levibackupTestPackages(),
	})
	if result.ErrorCode != "" {
		t.Fatalf("backup failed: %q", result.ErrorCode)
	}
	if !strings.HasSuffix(result.ArchivePath, ".levibackup") {
		t.Fatalf("archive path %q", result.ArchivePath)
	}
	data, err := os.ReadFile(result.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	names := readZipEntryNames(t, data)
	for _, want := range []string{
		"manifest.json",
		"packages.json",
		"worlds/Alpha/levelname.txt",
		"packs/behavior/" + levibackupTestPackUUID + "/manifest.json",
		"config/mcmod/pkg_mod/config/config.json",
		"platform/win-x64/mods/raw_mod/manifest.json",
		"platform/win-x64/gdk/gameData/Users/PlayerOne/games/com.mojang/config/settings.json",
	} {
		if _, ok := names[want]; !ok {
			t.Errorf("missing %s in %v", want, mapKeys(names))
		}
	}
	for name := range names {
		if strings.HasPrefix(name, "gameData/") || strings.HasPrefix(name, "mods/") || strings.HasSuffix(name, "pkg.dll") {
			t.Errorf("unexpected entry %s", name)
		}
	}

	var manifest levibackupManifest
	if err := json.Unmarshal(readZipFile(t, data, "manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Format != "levimc_instance_backup" || manifest.SchemaVersion != 2 ||
		manifest.Source.App != "LeviLauncher" || manifest.Source.RID != "win-x64" ||
		manifest.Source.InstanceName != "Source" || manifest.Source.GameVersion != "1.21.80" || manifest.CreatedAt == "" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if got := strings.Join(manifest.Sections, ","); got != "worlds,packs,config,packages,platform" {
		t.Fatalf("sections = %s", got)
	}
	own := manifest.Platform["win-x64"]
	if own.PackageType != "gdk" || own.GameDataMode != "safe" ||
		own.Origins["worlds/Alpha"] != "Users/PlayerOne/games/com.mojang/minecraftWorlds/Alpha" ||
		own.Origins["packs/behavior/"+levibackupTestPackUUID] != "Users/Shared/games/com.mojang/behavior_packs/MyPack" {
		t.Fatalf("platform = %+v", own)
	}
	var pkgs levibackupPackages
	if err := json.Unmarshal(readZipFile(t, data, "packages.json"), &pkgs); err != nil {
		t.Fatal(err)
	}
	if len(pkgs.Packages) != 1 || pkgs.Packages[0].ID != "github.com/LiteLDev/Foo" || pkgs.Packages[0].Version != "2.0.0" {
		t.Fatalf("packages = %+v", pkgs)
	}

	info := InspectInstanceBackupArchive(result.ArchivePath)
	if info.ErrorCode != "" || strings.Join(info.IncludedScopes, ",") != "gameData,mods" || info.Name != "Source" {
		t.Fatalf("inspect = %+v", info)
	}
}

func TestRestoreLevibackupSamePlatform(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	createLevibackupSource(t, versionsDir, appDataDir)
	backup := BackupInstance("Source", types.InstanceBackupRequest{
		Scopes:       []string{"gameData", "mods"},
		ScopeModes:   map[string]string{"gameData": instanceBackupModeSafe},
		ModsPackages: levibackupTestPackages(),
	})
	if backup.ErrorCode != "" {
		t.Fatalf("backup failed: %q", backup.ErrorCode)
	}
	targetDir := createTestInstance(t, versionsDir, "Target", versions.VersionMeta{GameVersion: "1.21.80", EnableIsolation: true})
	gameData := createTestGameDataDir(t, targetDir, appDataDir, false, true)
	installed := stubLevibackupInstall(t, versionsDir)

	preview := PreviewInstanceBackupRestoreConflicts("Target", types.InstanceBackupRestoreRequest{ArchivePath: backup.ArchivePath})
	if preview.ErrorCode != "" || len(preview.Conflicts) != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	result := RestoreInstanceBackup(context.Background(), "Target", types.InstanceBackupRestoreRequest{ArchivePath: backup.ArchivePath})
	if result.Status != "success" {
		t.Fatalf("restore = %+v", result)
	}
	if strings.Join(*installed, ",") != "github.com/LiteLDev/Foo" {
		t.Fatalf("installed = %v", *installed)
	}
	mojang := filepath.Join(gameData, "Users")
	for _, p := range []string{
		filepath.Join(mojang, "PlayerOne", "games", "com.mojang", "config", "settings.json"),
		filepath.Join(targetDir, "mods", "raw_mod", "manifest.json"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	// PlayerOne exists in the target now (from the platform data), so the
	// world and the pack go back where they came from.
	if _, err := os.Stat(filepath.Join(mojang, "PlayerOne", "games", "com.mojang", "minecraftWorlds", "Alpha", "levelname.txt")); err != nil {
		t.Errorf("world not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(mojang, "Shared", "games", "com.mojang", "behavior_packs", "MyPack", "manifest.json")); err != nil {
		t.Errorf("pack not restored: %v", err)
	}
	config, _ := os.ReadFile(filepath.Join(targetDir, "mods", "pkg_mod", "config", "config.json"))
	if string(config) != `{"answer":42}` {
		t.Errorf("mod config = %s", config)
	}
}

// A .levibackup of another platform: the portable sections are restored,
// its platform data is not.
func TestRestoreLevibackupFromAndroid(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	targetDir := createTestInstance(t, versionsDir, "Target", versions.VersionMeta{GameVersion: "1.21.80", EnableIsolation: true})
	gameData := createTestGameDataDir(t, targetDir, appDataDir, false, true)
	if err := os.MkdirAll(filepath.Join(gameData, "Users", "1234"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubLevibackupInstall(t, versionsDir)

	archive := filepath.Join(t.TempDir(), "phone.levibackup")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	add := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	add("manifest.json", `{"format":"levimc_instance_backup","schemaVersion":2,"createdAt":"2026-12-01T10:00:00Z",
		"source":{"app":"LeviLauncher-Android","rid":"android-arm64","gameVersion":"1.21.80","instanceName":"Phone"},
		"sections":["worlds","packs","config","packages","platform"]}`)
	add("packages.json", `{"packages":[{"id":"github.com/LiteLDev/Foo","variant":"client","version":"2.0.0"}]}`)
	add("worlds/W1/levelname.txt", "W1")
	add("packs/resource/abc/manifest.json", `{"header":{"uuid":"abc"}}`)
	add("config/mcmod/pkg_mod/config/config.json", `{"answer":7}`)
	add("platform/android-arm64/options.txt", "x")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	info := InspectInstanceBackupArchive(archive)
	if info.ErrorCode != "" || info.Name != "Phone" || len(info.ModsPackages) != 1 || info.ModsPackages[0].Identity != "github.com/LiteLDev/Foo#client" {
		t.Fatalf("inspect = %+v", info)
	}
	result := RestoreInstanceBackup(context.Background(), "Target", types.InstanceBackupRestoreRequest{ArchivePath: archive})
	if result.Status != "success" {
		t.Fatalf("restore = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(gameData, "Users", "1234", "games", "com.mojang", "minecraftWorlds", "W1", "levelname.txt")); err != nil {
		t.Errorf("world: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameData, "Users", "Shared", "games", "com.mojang", "resource_packs", "abc", "manifest.json")); err != nil {
		t.Errorf("pack: %v", err)
	}
	config, _ := os.ReadFile(filepath.Join(targetDir, "mods", "pkg_mod", "config", "config.json"))
	if string(config) != `{"answer":7}` {
		t.Errorf("mod config = %s", config)
	}
	_ = filepath.Walk(targetDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Name() == "options.txt" {
			t.Errorf("platform data of another RID restored: %s", p)
		}
		return nil
	})
}
