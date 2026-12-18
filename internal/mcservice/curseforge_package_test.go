package mcservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/LiteLDev/lip/sdk/go/engine"
	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

func TestCurseForgeLayoutPlaces(t *testing.T) {
	full := &engine.BedrockLayout{BehaviorPacks: "b", ResourcePacks: "r", SkinPacks: "s", Worlds: "w"}
	noSkinsNoWorlds := &engine.BedrockLayout{BehaviorPacks: "b", ResourcePacks: "r",
		WorldsUnavailableReason: strPtr("needs a player profile")}
	unavailable := &engine.BedrockLayout{UnavailableReason: strPtr("turn on version isolation")}
	for _, tc := range []struct {
		layout *engine.BedrockLayout
		file   string
		want   bool
	}{
		{full, "Pack.mcaddon", true},
		{full, "Pack.MCPACK", true},
		{full, "World.mcworld", true},
		{full, "Pack.zip", false},
		{noSkinsNoWorlds, "Pack.mcaddon", true},
		{noSkinsNoWorlds, "Pack.mcpack", false},
		{noSkinsNoWorlds, "World.mcworld", false},
		{unavailable, "Pack.mcaddon", false},
		{nil, "Pack.mcaddon", false},
	} {
		if got := curseForgeLayoutPlaces(tc.layout, tc.file); got != tc.want {
			t.Errorf("curseForgeLayoutPlaces(%+v, %q) = %v, want %v", tc.layout, tc.file, got, tc.want)
		}
	}
}

func TestCurseForgeInstallsAsPackageNeedsAPackageInstance(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(string) (string, string) { return "", "ERR_UWP_UNSUPPORTED_FEATURE" }
	if CurseForgeInstallsAsPackage("Demo", "Pack.mcaddon") {
		t.Fatal("a UWP instance cannot hold packages")
	}
}

func TestInstallCurseForgeFileInstallsThePackageOfTheFile(t *testing.T) {
	restorePackageQueryDeps(t)
	pkgResolveTargetDir = func(string) (string, string) { return `C:\demo`, "" }
	pkgListPackageStates = func(context.Context, string) (map[string]pkgmgr.PackageInstallState, error) {
		return map[string]pkgmgr.PackageInstallState{}, nil
	}
	var got [][]string
	pkgInstallPackages = func(_ context.Context, _ string, packages []string) error {
		got = append(got, append([]string{}, packages...))
		return nil
	}
	if err := InstallCurseForgeFile(context.Background(), "Demo", 123456, 4567890, 2); err != "" {
		t.Fatalf("InstallCurseForgeFile = %q", err)
	}
	want := [][]string{{"curseforge.com/123456@4567890.0.0-beta"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("installed %v, want %v", got, want)
	}
	if err := InstallCurseForgeFile(context.Background(), "Demo", 0, 1, 1); err != "ERR_PKG_INVALID_IDENTIFIER" {
		t.Fatalf("project 0: %q", err)
	}
}

func TestCurseForgeFileGroupsSkipsFilesTheAPICannotDownload(t *testing.T) {
	at := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	file := func(id int, name string, available bool) cftypes.File {
		return cftypes.File{ID: id, FileName: name, IsAvailable: available, ReleaseType: 1,
			GameVersions: []string{"26.60"}, FileDate: at, DownloadURL: "https://edge.forgecdn.net/" + name}
	}
	got := CurseForgeFileGroups([]cftypes.File{file(1, "X_BP.mcpack", true), file(2, "X_RP.mcpack", true)})
	if want := map[int64][]int64{1: {1, 2}, 2: {1, 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("groups %v, want %v", got, want)
	}
	if got := CurseForgeFileGroups([]cftypes.File{file(1, "X_BP.mcpack", true), file(2, "X_RP.mcpack", false)}); len(got) != 0 {
		t.Fatalf("groups %v, want none", got)
	}
}
