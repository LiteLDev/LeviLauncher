package mcservice

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGDKContentRootsUseTheConfiguredWineProfile(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(home, "prefix")
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", "")
	t.Setenv("LEVI_WINE_APP", "")
	t.Setenv("LEVI_WINE_EXECUTABLE", "/dummy/wine")
	t.Setenv("LEVI_WINEPREFIX", prefix)

	if got := GetContentRoots(""); got.Base != "" || got.UsersRoot != "" || got.SkinPacks != "" {
		t.Fatalf("content paths for a missing prefix = %+v", got)
	}
	if err := OpenWorldsExplorer("", false); err == nil || err.Error() != "Minecraft data directory is unavailable" {
		t.Fatalf("OpenWorldsExplorer without data root returned %v", err)
	}

	roaming := filepath.Join(prefix, "drive_c", "users", "wine-profile", "AppData", "Roaming")
	if err := os.MkdirAll(roaming, 0o755); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(roaming, "Minecraft Bedrock")
	if got := GetContentRoots(""); got.Base != release ||
		got.SkinPacks != filepath.Join(release, "Users", "Shared", "games", "com.mojang", "skin_packs") {
		t.Fatalf("content roots = %+v, want release roots in %q", got, release)
	}
	if got, want := GetMinecraftGDKDataPath(true), filepath.Join(roaming, "Minecraft Bedrock Preview"); got != want {
		t.Fatalf("preview data path = %q, want %q", got, want)
	}
	if got, want := getContentRoots("", true).UsersRoot, filepath.Join(roaming, "Minecraft Bedrock Preview", "Users"); got != want {
		t.Fatalf("preview world root = %q, want %q", got, want)
	}
	override := t.TempDir()
	t.Setenv("APPDATA", override)
	if got, want := GetMinecraftGDKDataPath(false), filepath.Join(override, "Minecraft Bedrock"); got != want {
		t.Fatalf("data path with APPDATA override = %q, want %q", got, want)
	}
}
