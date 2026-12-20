package mcservice

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/types"
)

func isolatedRoots(workDir string) types.ContentRoots {
	base := filepath.Join(workDir, "Minecraft Bedrock")
	com := filepath.Join(base, "Users", "Shared", "games", "com.mojang")
	return types.ContentRoots{
		Base:          base,
		PackageType:   "gdk",
		UsersRoot:     filepath.Join(base, "Users"),
		ResourcePacks: filepath.Join(com, "resource_packs"),
		BehaviorPacks: filepath.Join(com, "behavior_packs"),
		IsIsolation:   true,
	}
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func optStrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestBedrockLayoutForIsolatedGDKInstance(t *testing.T) {
	workDir := t.TempDir()
	roots := isolatedRoots(workDir)
	worlds := filepath.Join(roots.UsersRoot, "123", "games", "com.mojang", "minecraftWorlds")
	mkdirs(t, filepath.Join(worlds, "abc"), filepath.Join(worlds, "def"), filepath.Join(roots.UsersRoot, "Shared"))

	layout := bedrockLayoutFor(workDir, roots, "1.26.10.0", "")
	if optStrVal(layout.UnavailableReason) != "" {
		t.Fatalf("unavailable: %s", optStrVal(layout.UnavailableReason))
	}
	const com = "Minecraft Bedrock/Users/Shared/games/com.mojang"
	if layout.BehaviorPacks != com+"/behavior_packs" || layout.ResourcePacks != com+"/resource_packs" ||
		layout.SkinPacks != com+"/skin_packs" {
		t.Errorf("packs: %+v", layout)
	}
	if layout.Worlds != "Minecraft Bedrock/Users/123/games/com.mojang/minecraftWorlds" {
		t.Errorf("worlds: %q (%s)", layout.Worlds, optStrVal(layout.WorldsUnavailableReason))
	}
	want := []string{layout.Worlds + "/abc", layout.Worlds + "/def"}
	if !reflect.DeepEqual(layout.TargetWorlds, want) {
		t.Errorf("targets %v, want %v", layout.TargetWorlds, want)
	}
}

func TestBedrockLayoutForOldGameHasNoSkinPacks(t *testing.T) {
	workDir := t.TempDir()
	layout := bedrockLayoutFor(workDir, isolatedRoots(workDir), "1.21.50.7", "")
	if layout.SkinPacks != "" {
		t.Errorf("skin packs %q", layout.SkinPacks)
	}
	if layout.Worlds != "" || !strings.Contains(optStrVal(layout.WorldsUnavailableReason), "player profile") {
		t.Errorf("worlds without a player: %q %q", layout.Worlds, optStrVal(layout.WorldsUnavailableReason))
	}
}

func TestBedrockLayoutForSeveralPlayersUsesSignedInAccount(t *testing.T) {
	workDir := t.TempDir()
	roots := isolatedRoots(workDir)
	mkdirs(t, filepath.Join(roots.UsersRoot, "111"), filepath.Join(roots.UsersRoot, "222"))
	saved := signedInPackageGamertag
	defer func() { signedInPackageGamertag = saved }()

	signedInPackageGamertag = func() string { return "" }
	if layout := bedrockLayoutFor(workDir, roots, "1.21.0", ""); layout.Worlds != "" || optStrVal(layout.WorldsUnavailableReason) == "" {
		t.Errorf("several players and no account: %+v", layout)
	}
	if layout := bedrockLayoutFor(workDir, roots, "1.21.0", "222"); layout.Worlds !=
		"Minecraft Bedrock/Users/222/games/com.mojang/minecraftWorlds" {
		t.Errorf("player 222: %+v", layout)
	}
}

func TestBedrockLayoutForNotIsolatedInstanceIsShared(t *testing.T) {
	workDir := t.TempDir()
	shared := t.TempDir()
	roots := isolatedRoots(shared)
	roots.IsIsolation = false
	worlds := filepath.Join(roots.UsersRoot, "123", "games", "com.mojang", "minecraftWorlds")
	mkdirs(t, filepath.Join(worlds, "w"))
	layout := bedrockLayoutFor(workDir, roots, "1.26.10.0", "")
	if optStrVal(layout.UnavailableReason) != "" {
		t.Fatalf("unavailable: %s", optStrVal(layout.UnavailableReason))
	}
	abs := func(p string) string { return filepath.ToSlash(p) }
	if layout.BehaviorPacks != abs(roots.BehaviorPacks) || layout.ResourcePacks != abs(roots.ResourcePacks) ||
		layout.SkinPacks != abs(filepath.Join(filepath.Dir(roots.ResourcePacks), "skin_packs")) {
		t.Errorf("packs: %+v", layout)
	}
	if layout.Worlds != abs(worlds) {
		t.Errorf("worlds: %q (%s)", layout.Worlds, optStrVal(layout.WorldsUnavailableReason))
	}
	if !reflect.DeepEqual(layout.TargetWorlds, []string{abs(filepath.Join(worlds, "w"))}) {
		t.Errorf("targets %v", layout.TargetWorlds)
	}
}

func TestBedrockLayoutForUWPInstance(t *testing.T) {
	workDir := t.TempDir()
	com := filepath.Join(t.TempDir(), "games", "com.mojang")
	roots := types.ContentRoots{PackageType: "uwp", ComMojangRoot: com,
		Worlds:        filepath.Join(com, "minecraftWorlds"),
		BehaviorPacks: filepath.Join(com, "behavior_packs"), ResourcePacks: filepath.Join(com, "resource_packs"),
		SkinPacks: filepath.Join(com, "skin_packs")}
	mkdirs(t, filepath.Join(roots.Worlds, "a"))
	layout := bedrockLayoutFor(workDir, roots, "1.21.0", "")
	if optStrVal(layout.UnavailableReason) != "" || layout.Worlds != filepath.ToSlash(roots.Worlds) ||
		layout.BehaviorPacks != filepath.ToSlash(roots.BehaviorPacks) || layout.SkinPacks != "" {
		t.Fatalf("layout %+v", layout)
	}
	if !reflect.DeepEqual(layout.TargetWorlds, []string{filepath.ToSlash(filepath.Join(roots.Worlds, "a"))}) {
		t.Errorf("targets %v", layout.TargetWorlds)
	}
}

func TestGameVersionAbove(t *testing.T) {
	for _, c := range []struct {
		v    string
		want bool
	}{{"1.26.0.1", true}, {"1.26.0.0", false}, {"1.26", false}, {"1.25.99.0", false}, {"1.27", true}} {
		if got := gameVersionAbove(c.v, "1.26.0.0"); got != c.want {
			t.Errorf("%s: %v", c.v, got)
		}
	}
}
