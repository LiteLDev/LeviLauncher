package contentmgr

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/liteldev/LeviLauncher/internal/packages"
	"github.com/liteldev/LeviLauncher/internal/types"
)

func TestListPackDetailsForVersion(t *testing.T) {
	root := t.TempDir()
	roots := types.ContentRoots{
		ResourcePacks: filepath.Join(root, "resource_packs"),
		BehaviorPacks: filepath.Join(root, "behavior_packs"),
		UsersRoot:     filepath.Join(root, "Users"),
		SkinPacks:     filepath.Join(root, "skin_packs"),
	}
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	// The module determines the type even when the wrapper lives in a different root.
	dir := filepath.Join(roots.BehaviorPacks, "wrapper", "pack")
	write(dir, "manifest.json", `{"header":{"name":"pack.name","description":"pack.description","version":[1,2,3,4],"min_engine_version":"1.21"},"modules":[{"type":"resources"}]}`)
	write(filepath.Join(dir, "texts"), "en_US.lang", "pack.name=Display name\npack.description=Localized description\n")
	write(dir, "pack_icon.png", "PNG")
	stamp := time.Unix(1700000000, 0)
	if err := os.Chtimes(dir, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(roots.ResourcePacks, "broken"), "manifest.json", "{")
	if err := os.MkdirAll(filepath.Join(roots.SkinPacks, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(roots.SkinPacks, "shared")
	playerDir := filepath.Join(roots.UsersRoot, "one", "games", "com.mojang", "skin_packs")
	legacyDir := filepath.Join(roots.UsersRoot, "one", "skin_packs")
	player := filepath.Join(playerDir, "private")
	legacy := filepath.Join(legacyDir, "legacy")
	outside := filepath.Join(root, "outside", "skin_packs", "private")
	for _, skin := range []string{shared, player, legacy, outside} {
		write(skin, "manifest.json", `{"header":{"name":"Skin"},"modules":[{"type":"skin_pack"}]}`)
	}
	write(filepath.Join(legacyDir, "not_a_skin"), "manifest.json", `{"header":{"name":"Res"},"modules":[{"type":"resources"}]}`)
	if err := os.MkdirAll(filepath.Join(legacyDir, "empty_legacy"), 0o755); err != nil {
		t.Fatal(err)
	}

	listDir := func(path string) []types.FileEntry {
		ents, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		out := make([]types.FileEntry, 0, len(ents))
		for _, e := range ents {
			out = append(out, types.FileEntry{Name: e.Name(), Path: filepath.Join(path, e.Name()), IsDir: e.IsDir()})
		}
		return out
	}

	manager := New(Deps{
		PackLoader:      packages.PackManager{},
		GetContentRoots: func(string) types.ContentRoots { return roots },
		ListDir:         listDir,
	})
	infos := manager.ListPackDetailsForVersion("demo", "", packages.PackTypeResources)
	want := types.PackListEntry{PackInfo: types.PackInfo{
		Path: dir, Name: "Display name", Description: "Localized description",
		Version: "1.2.3.4", MinEngineVersion: "1.21", IconDataUrl: "data:image/png;base64,UE5H",
	}, ModTime: stamp.Unix()}
	if len(infos) != 1 || infos[0] != want {
		t.Fatalf("resource details = %+v, want %+v", infos, want)
	}
	if got := manager.ListPackDetailsForVersion("demo", "", packages.PackTypeBehavior); got == nil || len(got) != 0 {
		t.Fatalf("expected an empty behavior list, got %+v", got)
	}
	if got := manager.ListPackDetailsForVersion("demo", "", packages.PackTypeSkins); len(got) != 1 || got[0].Path != shared {
		t.Fatalf("unexpected shared skins: %+v", got)
	}
	if got := manager.ListPackDetailsForVersion("demo", "one", packages.PackTypeSkins); len(got) != 3 || got[0].Path != shared || got[1].Path != player || got[2].Path != legacy {
		t.Fatalf("unexpected player skins: %+v", got)
	}
	if got := manager.ListPackDetailsForVersion("demo", "../outside", packages.PackTypeSkins); len(got) != 1 || got[0].Path != shared {
		t.Fatalf("invalid player exposed private skins: %+v", got)
	}
	for _, playerName := range []string{"", "one"} {
		packs := manager.ListPacksForVersion("demo", playerName)
		counts := map[packages.PackType]int{}
		for _, p := range packs {
			counts[p.Manifest.PackType]++
		}
		for _, kind := range []packages.PackType{packages.PackTypeResources, packages.PackTypeBehavior, packages.PackTypeSkins} {
			wantCount := len(manager.ListPackDetailsForVersion("demo", playerName, kind))
			if counts[kind] != wantCount {
				t.Errorf("ListPacksForVersion(%q) count for kind %d = %d, want %d", playerName, kind, counts[kind], wantCount)
			}
		}
	}
	for _, tc := range []struct {
		player string
		want   []string
	}{
		{player: "one", want: []string{roots.SkinPacks, playerDir, legacyDir}},
		{want: []string{roots.SkinPacks}},
		{player: "Shared", want: []string{roots.SkinPacks}},
		{player: "../outside", want: []string{roots.SkinPacks}},
	} {
		if got := SkinPackDirectories(roots, tc.player); !slices.Equal(got, tc.want) {
			t.Errorf("SkinPackDirectories(%q) = %v, want %v", tc.player, got, tc.want)
		}
	}
	for _, rejected := range []string{roots.SkinPacks, playerDir, legacyDir, outside} {
		if err := manager.DeletePack("demo", rejected); err != "ERR_INVALID_PACKAGE" {
			t.Errorf("DeletePack(%q) = %q, want ERR_INVALID_PACKAGE", rejected, err)
		}
	}
	for _, target := range []string{legacy, player, shared} {
		if err := manager.DeletePack("demo", target); err != "" {
			t.Fatalf("DeletePack(%q) failed: %s", target, err)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("DeletePack(%q) did not remove directory: %v", target, err)
		}
	}
	if got := manager.ListPackDetailsForVersion("demo", "one", packages.PackTypeSkins); len(got) != 0 {
		t.Fatalf("expected all skins deleted, remaining: %+v", got)
	}
	emptyManager := New(Deps{
		PackLoader:      packages.PackManager{},
		GetContentRoots: func(string) types.ContentRoots { return types.ContentRoots{ResourcePacks: filepath.Join(root, "none")} },
	})
	if got := emptyManager.ListPacksForVersion("empty", ""); got == nil || len(got) != 0 {
		t.Fatalf("ListPacksForVersion on empty roots = %#v, want non-nil empty slice", got)
	}
	roots.PackageType = "uwp"
	if got := SkinPackDirectories(roots, "one"); !slices.Equal(got, []string{roots.SkinPacks}) {
		t.Errorf("UWP skin directories = %v, want %q", got, roots.SkinPacks)
	}
}

func TestDeletePackRunsBeforeDeleteHook(t *testing.T) {
	root := t.TempDir()
	resourcePacks := filepath.Join(root, "resource_packs")
	target := filepath.Join(resourcePacks, "pack")
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	var calls []string
	manager := New(Deps{
		GetContentRoots: func(string) types.ContentRoots {
			return types.ContentRoots{ResourcePacks: resourcePacks}
		},
		BeforeDeletePack: func(name, path string) string {
			calls = append(calls, name+"|"+path)
			if _, err := os.Stat(path); err != nil {
				t.Errorf("hook ran after the folder was deleted: %v", err)
			}
			return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
		},
	})
	if got := manager.DeletePack("demo", target); got != "ERR_PKG_REQUIRED_BY_DEPENDENTS" {
		t.Fatalf("DeletePack = %q, want the hook's error code", got)
	}
	if len(calls) != 1 || calls[0] != "demo|"+target {
		t.Fatalf("hook calls %q", calls)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("rejected deletion removed the folder: %v", err)
	}

	manager = New(Deps{
		GetContentRoots: func(string) types.ContentRoots {
			return types.ContentRoots{ResourcePacks: resourcePacks}
		},
		BeforeDeletePack: func(name, path string) string {
			calls = append(calls, name+"|"+path)
			return ""
		},
	})
	if got := manager.DeletePack("demo", target); got != "" {
		t.Fatal(got)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("folder left: %v", err)
	}
}
