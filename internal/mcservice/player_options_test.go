package mcservice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/versions"
)

func TestPlayerOptions(t *testing.T) {
	appDataDir, versionsDir := setupLevibackupEnv(t)
	dir := createTestInstance(t, versionsDir, "Inst", versions.VersionMeta{EnableIsolation: true})
	gameData := createTestGameDataDir(t, dir, appDataDir, false, true)
	path := filepath.Join(gameData, "Users", "P1", "games", "com.mojang", "minecraftpe", "options.txt")
	writeLevibackupTestFile(t, path, "gfx_vsync:1\r\nmp_username:Steve\r\n")

	got := GetPlayerOptions("Inst", "P1")
	if got.ErrorCode != "" || got.Path != path || len(got.Options) != 2 || got.Options[1].Value != "Steve" {
		t.Fatalf("get = %+v", got)
	}
	if code := SetPlayerOptions("Inst", "P1", map[string]string{"gfx_vsync": "0"}); code != "" {
		t.Fatalf("set: %s", code)
	}
	if data, _ := os.ReadFile(path); string(data) != "gfx_vsync:0\r\nmp_username:Steve\r\n" {
		t.Fatalf("options = %q", data)
	}
	if data, _ := os.ReadFile(path + ".backup"); string(data) != "gfx_vsync:1\r\nmp_username:Steve\r\n" {
		t.Fatalf("backup = %q", data)
	}
	if code := SetPlayerOptions("Inst", "P1", map[string]string{"a:b": "1"}); code != "ERR_OPTIONS_INVALID" {
		t.Fatalf("invalid: %s", code)
	}
	if got := GetPlayerOptions("Inst", "../P1"); got.ErrorCode != "ERR_PLAYER_NOT_FOUND" {
		t.Fatalf("traversal: %+v", got)
	}
	if got := GetPlayerOptions("Inst", "P2"); got.ErrorCode != "ERR_OPTIONS_NOT_FOUND" {
		t.Fatalf("missing: %+v", got)
	}
}
