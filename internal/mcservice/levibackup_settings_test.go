package mcservice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

const settingsTestOptions = "gfx_vsync:0\r\nlast_xuid:123\r\niap_owning_account:GHI\r\ngame_skintypefull:skin\r\nctrl_sensitivity:0.7\r\n"

func settingsTestPlayer(gameData, player string) string {
	return filepath.Join(gameData, "Users", player, "games", "com.mojang")
}

// createSettingsSource is an instance with an icon and a player that has
// settings and a world, and nothing else a safe backup keeps.
func createSettingsSource(t *testing.T, versionsDir, appDataDir, mode string) string {
	t.Helper()
	dir := createTestInstance(t, versionsDir, "Source", versions.VersionMeta{EnableIsolation: true})
	gameData := createTestGameDataDir(t, dir, appDataDir, false, true)
	player := settingsTestPlayer(gameData, "1111")
	writeLevibackupTestFile(t, filepath.Join(player, "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")
	for name, content := range map[string]string{
		"options.txt":                        settingsTestOptions,
		"external_servers.txt":               "1:A:a.net:19132:1",
		"global_resource_packs.json":         "[]",
		"global_resource_pack_settings.json": "{}",
		"clientId.txt":                       "secret",
		"telemetry_info.json":                "secret",
	} {
		writeLevibackupTestFile(t, filepath.Join(player, "minecraftpe", name), content)
	}
	writeLevibackupTestFile(t, filepath.Join(dir, "LargeLogo.png"), "custom icon")
	backup := BackupInstance("Source", types.InstanceBackupRequest{
		Scopes:     []string{"gameData"},
		ScopeModes: map[string]string{"gameData": mode},
	})
	if backup.ErrorCode != "" {
		t.Fatalf("backup failed: %q", backup.ErrorCode)
	}
	return backup.ArchivePath
}

func createSettingsTarget(t *testing.T, versionsDir, appDataDir string) (dir, gameData string) {
	t.Helper()
	dir = createTestInstance(t, versionsDir, "Target", versions.VersionMeta{EnableIsolation: true})
	return dir, createTestGameDataDir(t, dir, appDataDir, false, true)
}

// restoreSettings restores archive into Target, answering every conflict with
// choice, and returns the paths of the conflicts.
func restoreSettings(t *testing.T, archive, choice string) []string {
	t.Helper()
	preview := PreviewInstanceBackupRestoreConflicts("Target", types.InstanceBackupRestoreRequest{ArchivePath: archive})
	if preview.ErrorCode != "" {
		t.Fatalf("preview failed: %q", preview.ErrorCode)
	}
	request := types.InstanceBackupRestoreRequest{ArchivePath: archive}
	var paths []string
	for _, conflict := range preview.Conflicts {
		paths = append(paths, conflict.Path)
		request.ConflictResolutions = append(request.ConflictResolutions,
			types.InstanceBackupRestoreResolution{ConflictID: conflict.ID, Choice: choice})
	}
	if result := RestoreInstanceBackup(context.Background(), "Target", request); result.Status != "success" {
		t.Fatalf("restore = %+v", result)
	}
	return paths
}

func wantTestFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("missing %s", path)
	} else if string(data) != want {
		t.Errorf("%s = %q, want %q", path, data, want)
	}
}

func wantNoTestPath(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("unexpected %s", path)
	}
}

// A safe backup holds the settings but nothing else of minecraftpe, and a new
// instance gets them and the icon back (#358).
func TestLevibackupRestoresSettingsAndIcon(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	archive := createSettingsSource(t, versionsDir, appDataDir, instanceBackupModeSafe)
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	for name := range readZipEntryNames(t, data) {
		if strings.Contains(name, "clientId") || strings.Contains(name, "telemetry") {
			t.Errorf("unexpected entry %s", name)
		}
	}

	dir, gameData := createSettingsTarget(t, versionsDir, appDataDir)
	if conflicts := restoreSettings(t, archive, ""); len(conflicts) != 0 {
		t.Fatalf("conflicts = %v", conflicts)
	}
	settings := filepath.Join(settingsTestPlayer(gameData, "1111"), "minecraftpe")
	wantTestFile(t, filepath.Join(settings, "options.txt"), settingsTestOptions)
	wantTestFile(t, filepath.Join(settings, "external_servers.txt"), "1:A:a.net:19132:1")
	wantTestFile(t, filepath.Join(settings, "global_resource_packs.json"), "[]")
	wantTestFile(t, filepath.Join(settings, "global_resource_pack_settings.json"), "{}")
	wantTestFile(t, filepath.Join(dir, "LargeLogo.png"), "custom icon")
	// The settings do not change where the worlds of an unknown player go.
	wantTestFile(t, filepath.Join(settingsTestPlayer(gameData, "Shared"), "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")
}

// An instance of another account: its player gets the worlds and settings, and
// keeps its account and skin.
func TestLevibackupSettingsGoToTheTargetsPlayer(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	archive := createSettingsSource(t, versionsDir, appDataDir, instanceBackupModeSafe)
	_, gameData := createSettingsTarget(t, versionsDir, appDataDir)
	player := settingsTestPlayer(gameData, "2222")
	writeLevibackupTestFile(t, filepath.Join(player, "minecraftpe", "options.txt"), "gfx_vsync:1\r\nlast_xuid:456\r\ngame_skintypefull:own\r\n")
	writeLevibackupTestFile(t, filepath.Join(player, "minecraftpe", "clientId.txt"), "own")

	conflicts := restoreSettings(t, archive, instanceBackupRestoreChoiceBackup)
	if len(conflicts) != 1 || conflicts[0] != "Users/2222/games/com.mojang/minecraftpe/options.txt" {
		t.Fatalf("conflicts = %v", conflicts)
	}
	wantTestFile(t, filepath.Join(player, "minecraftpe", "options.txt"),
		"gfx_vsync:0\r\nctrl_sensitivity:0.7\r\ngame_skintypefull:own\r\nlast_xuid:456\r\n")
	wantTestFile(t, filepath.Join(player, "minecraftpe", "external_servers.txt"), "1:A:a.net:19132:1")
	wantTestFile(t, filepath.Join(player, "minecraftpe", "clientId.txt"), "own")
	wantTestFile(t, filepath.Join(player, "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")
	wantNoTestPath(t, filepath.Join(gameData, "Users", "1111"))
}

// The player of the backup exists in the target: everything returns to it.
func TestLevibackupSettingsStayWithTheirPlayer(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	archive := createSettingsSource(t, versionsDir, appDataDir, instanceBackupModeSafe)
	_, gameData := createSettingsTarget(t, versionsDir, appDataDir)
	other := filepath.Join(settingsTestPlayer(gameData, "0000"), "minecraftpe", "options.txt")
	writeLevibackupTestFile(t, other, "gfx_vsync:1")
	if err := os.MkdirAll(settingsTestPlayer(gameData, "1111"), 0o755); err != nil {
		t.Fatal(err)
	}

	if conflicts := restoreSettings(t, archive, ""); len(conflicts) != 0 {
		t.Fatalf("conflicts = %v", conflicts)
	}
	player := settingsTestPlayer(gameData, "1111")
	wantTestFile(t, filepath.Join(player, "minecraftpe", "options.txt"), settingsTestOptions)
	wantTestFile(t, filepath.Join(player, "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")
	wantTestFile(t, other, "gfx_vsync:1")
}

// A UWP instance has one com.mojang folder and no players.
func TestLevibackupRestoresUWPSettings(t *testing.T) {
	_, versionsDir := setupLevibackupEnv(t)
	createTestInstance(t, versionsDir, "Source", versions.VersionMeta{PackageType: versions.PackageTypeUWP})
	settings := filepath.Join(GetContentRoots("Source").ComMojangRoot, "minecraftpe")
	writeLevibackupTestFile(t, filepath.Join(settings, "options.txt"), settingsTestOptions)
	writeLevibackupTestFile(t, filepath.Join(settings, "clientId.txt"), "own")
	backup := BackupInstance("Source", types.InstanceBackupRequest{Scopes: []string{"gameData"}})
	if backup.ErrorCode != "" {
		t.Fatalf("backup failed: %q", backup.ErrorCode)
	}
	createTestInstance(t, versionsDir, "Target", versions.VersionMeta{PackageType: versions.PackageTypeUWP})
	writeLevibackupTestFile(t, filepath.Join(settings, "options.txt"), "gfx_vsync:1")

	if conflicts := restoreSettings(t, backup.ArchivePath, instanceBackupRestoreChoiceBackup); len(conflicts) != 1 {
		t.Fatalf("conflicts = %v", conflicts)
	}
	wantTestFile(t, filepath.Join(settings, "options.txt"), settingsTestOptions)
	wantTestFile(t, filepath.Join(settings, "clientId.txt"), "own")
}

// Another icon in the target is a conflict like any other file; the same one
// is none.
func TestLevibackupIconConflict(t *testing.T) {
	for choice, want := range map[string]string{
		instanceBackupRestoreChoiceBackup:  "custom icon",
		instanceBackupRestoreChoiceCurrent: "own icon",
	} {
		t.Run(choice, func(t *testing.T) {
			appDataDir, versionsDir := setupLevibackupEnv(t)
			archive := createSettingsSource(t, versionsDir, appDataDir, instanceBackupModeSafe)
			dir, gameData := createSettingsTarget(t, versionsDir, appDataDir)
			icon := filepath.Join(dir, "LargeLogo.png")
			writeLevibackupTestFile(t, icon, "own icon")
			if conflicts := restoreSettings(t, archive, choice); len(conflicts) != 1 || conflicts[0] != "LargeLogo.png" {
				t.Fatalf("conflicts = %v", conflicts)
			}
			wantTestFile(t, icon, want)
			wantTestFile(t, filepath.Join(settingsTestPlayer(gameData, "1111"), "minecraftpe", "options.txt"), settingsTestOptions)

			writeLevibackupTestFile(t, icon, "custom icon")
			preview := PreviewInstanceBackupRestoreConflicts("Target", types.InstanceBackupRestoreRequest{ArchivePath: archive})
			if containsConflictPath(preview.Conflicts, "gameData", "LargeLogo.png") {
				t.Error("the same icon is a conflict")
			}
		})
	}
}

// A full backup stays a complete copy, and the choice for the icon does not
// let it into game data that is not empty.
func TestLevibackupFullKeepsSettingsAsTheyAre(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	archive := createSettingsSource(t, versionsDir, appDataDir, instanceBackupModeFull)
	dir, gameData := createSettingsTarget(t, versionsDir, appDataDir)
	restoreSettings(t, archive, "")
	player := settingsTestPlayer(gameData, "1111")
	wantTestFile(t, filepath.Join(player, "minecraftpe", "options.txt"), settingsTestOptions)
	wantTestFile(t, filepath.Join(player, "minecraftpe", "clientId.txt"), "secret")
	wantTestFile(t, filepath.Join(player, "minecraftWorlds", "Alpha", "levelname.txt"), "Alpha")

	if err := os.RemoveAll(filepath.Join(gameData, "Users")); err != nil {
		t.Fatal(err)
	}
	writeLevibackupTestFile(t, filepath.Join(gameData, "other.txt"), "x")
	writeLevibackupTestFile(t, filepath.Join(dir, "LargeLogo.png"), "own icon")
	result := RestoreInstanceBackup(context.Background(), "Target", types.InstanceBackupRestoreRequest{
		ArchivePath:         archive,
		ConflictResolutions: []types.InstanceBackupRestoreResolution{{ConflictID: levibackupIconConflictID, Choice: instanceBackupRestoreChoiceBackup}},
	})
	if result.ErrorCode != "ERR_INSTANCE_BACKUP_RESTORE_FULL_REQUIRES_EMPTY_TARGET" {
		t.Fatalf("restore = %+v", result)
	}
	wantTestFile(t, filepath.Join(dir, "LargeLogo.png"), "own icon")
}
