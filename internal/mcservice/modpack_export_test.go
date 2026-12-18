package mcservice

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/modpack"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

func TestExportModpackOfAnInstance(t *testing.T) {
	_, appData, versionsDir := setupInstanceBackupEnv(t)
	dir := createTestInstance(t, versionsDir, "Pack", versions.VersionMeta{PackageType: "gdk", EnableIsolation: true})
	data := createTestGameDataDir(t, dir, appData, false, true)
	worlds := filepath.Join(data, "Users", "100", "games", "com.mojang", "minecraftWorlds")
	writeWorld(t, worlds, "w1", "Home")
	if err := os.WriteFile(filepath.Join(worlds, "w1", "level.dat"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw := filepath.Join(dir, "mods", "Raw")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raw, "Raw.dll"), []byte("raw"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raw, "manifest.json"),
		[]byte(`{"name":"Raw","entry":"Raw.dll","version":"1.0.0","type":"native"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := PlanModpackExport("Pack", "")
	if plan.ErrorCode != "" {
		t.Fatalf("plan: %s", plan.ErrorCode)
	}
	if plan.Game != "1.21.80" || plan.LeviLamina != "" || plan.Player != "100" {
		t.Errorf("plan %+v", plan)
	}
	var ids []string
	for _, it := range plan.Items {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"mod:Raw", "world:w1"}) {
		t.Errorf("items %v", ids)
	}

	out := filepath.Join(t.TempDir(), "my pack")
	res := ExportModpack(context.Background(), "Pack", types.ModpackExportRequest{
		Meta:   modpack.ModpackMeta{ID: "modpack.local/pack", Version: "1.0.0", Name: "Pack"},
		Output: out,
	})
	if res.ErrorCode != "" || res.Path != out+".mcmodpack" || res.Size == 0 {
		t.Fatalf("export %+v", res)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	// Closed before exporting over it again: Windows cannot replace an open file.
	zr.Close()
	slices.Sort(names)
	// A mod added by hand is an asset of type "mcmod".
	if !slices.Equal(names, []string{"content/mcmod/Raw.mcmod", "content/mcworld/Home.mcworld", "lip.toml"}) {
		t.Errorf("archive %v", names)
	}

	// The extension is .mcmodpack whatever the output is named, ignoring
	// case when it already has it.
	for output, want := range map[string]string{
		out + ".zip":       out + ".zip.mcmodpack",
		out + ".MCMODPACK": out + ".MCMODPACK",
	} {
		r := ExportModpack(context.Background(), "Pack", types.ModpackExportRequest{
			Meta:   modpack.ModpackMeta{ID: "modpack.local/pack", Version: "1.0.0", Name: "Pack"},
			Output: output,
		})
		if r.ErrorCode != "" || r.Path != want {
			t.Errorf("export to %q: %+v; want path %q", output, r, want)
		}
	}

	bad := ExportModpack(context.Background(), "Pack", types.ModpackExportRequest{
		Meta: modpack.ModpackMeta{ID: "no", Version: "x"}, Output: out + "2.mcmodpack"})
	if bad.ErrorCode != "ERR_MODPACK_INVALID_METADATA" {
		t.Errorf("invalid meta: %+v", bad)
	}
	if _, err := os.Stat(out + "2.mcmodpack"); !os.IsNotExist(err) {
		t.Error("a failed export left a file")
	}
}

func TestExportedModpackInstallsOnItsGame(t *testing.T) {
	base, appData, versionsDir := setupInstanceBackupEnv(t)
	// The package manager reads the configuration, which resets the base
	// root override; the provider keeps the test's instances in place.
	oldProvider := apppath.BaseRootOverrideProvider
	apppath.BaseRootOverrideProvider = func() string { return base }
	t.Cleanup(func() { apppath.BaseRootOverrideProvider = oldProvider })
	dir := createTestInstance(t, versionsDir, "Pack", versions.VersionMeta{PackageType: "gdk", GameVersion: "1.21.130.3", EnableIsolation: true})
	createTestGameDataDir(t, dir, appData, false, true)
	raw := filepath.Join(dir, "mods", "Raw")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raw, "Raw.dll"), []byte("raw"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raw, "manifest.json"),
		[]byte(`{"name":"Raw","entry":"Raw.dll","version":"1.0.0","type":"native"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ExportModpack(context.Background(), "Pack", types.ModpackExportRequest{
		Meta:   modpack.ModpackMeta{ID: "modpack.local/pack", Version: "1.0.0", Name: "Pack"},
		Output: filepath.Join(t.TempDir(), "pack"),
	})
	if res.ErrorCode != "" {
		t.Fatalf("export %+v", res)
	}
	// It is a .mcmodpack as import and install read it.
	if item := resimport.Classify(res.Path); item.Kind != types.ImportKindLeviMC || !item.Modpack || item.Err != "" {
		t.Fatalf("classify %+v", item)
	}
	d, err := resimport.ReadPackage(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if e := resimport.ClientEntry(d); e == nil || !e.Modpack || len(e.Deps) != 1 || e.Deps[0].Key != "github.com/LiteLDev/minecraft" || e.Deps[0].Range != "1.21.130" {
		t.Fatalf("entry %+v", e)
	}

	// Installing it into an instance of the same game (the game dependency
	// is satisfied, never downloaded) places its files.
	target := createTestInstance(t, versionsDir, "Target", versions.VersionMeta{PackageType: "gdk", GameVersion: "1.21.130.4", EnableIsolation: true})
	createTestGameDataDir(t, target, appData, false, true)
	if code := InstallLocalPackage(context.Background(), "Target", res.Path); code != "" {
		t.Fatalf("install: %s", code)
	}
	if b, err := os.ReadFile(filepath.Join(target, "mods", "Raw", "Raw.dll")); err != nil || string(b) != "raw" {
		t.Fatalf("installed file: %q, %v", b, err)
	}

	// An instance of another game does not satisfy it.
	other := createTestInstance(t, versionsDir, "Other", versions.VersionMeta{PackageType: "gdk", GameVersion: "1.21.120.4", EnableIsolation: true})
	createTestGameDataDir(t, other, appData, false, true)
	code := InstallLocalPackage(context.Background(), "Other", res.Path)
	if !strings.HasPrefix(code, "ERR_PKG_INSTALL_FAILED") || !strings.Contains(code, "needs Minecraft 1.21.130") {
		t.Fatalf("install on another game: %s", code)
	}
	if _, err := os.Stat(filepath.Join(other, "mods", "Raw")); !os.IsNotExist(err) {
		t.Fatalf("installed on another game: %v", err)
	}
}

func TestExportModpackNeedsAGameVersion(t *testing.T) {
	_, appData, versionsDir := setupInstanceBackupEnv(t)
	for name, game := range map[string]string{"Unknown": "latest", "Short": "1.21"} {
		dir := createTestInstance(t, versionsDir, name, versions.VersionMeta{PackageType: "gdk", GameVersion: game, EnableIsolation: true})
		createTestGameDataDir(t, dir, appData, false, true)
		if got := PlanModpackExport(name, "").ErrorCode; got != "ERR_MODPACK_NO_GAME_VERSION" {
			t.Errorf("%s plan: %q", game, got)
		}
		res := ExportModpack(context.Background(), name, types.ModpackExportRequest{
			Meta: modpack.ModpackMeta{ID: "modpack.local/pack", Version: "1.0.0"}, Output: filepath.Join(t.TempDir(), "p")})
		if res.ErrorCode != "ERR_MODPACK_NO_GAME_VERSION" {
			t.Errorf("%s export: %+v", game, res)
		}
	}
}

func TestExportModpackRefusesUWP(t *testing.T) {
	_, _, versionsDir := setupInstanceBackupEnv(t)
	createTestInstance(t, versionsDir, "U", versions.VersionMeta{PackageType: "uwp"})
	if got := PlanModpackExport("U", "").ErrorCode; got != "ERR_UWP_UNSUPPORTED_FEATURE" {
		t.Errorf("code %q", got)
	}
}
