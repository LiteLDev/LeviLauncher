package mcservice

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/modpack"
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

	plan := PlanModpackExport("Pack", "")
	if plan.ErrorCode != "" {
		t.Fatalf("plan: %s", plan.ErrorCode)
	}
	if plan.Modpack || plan.Player != "100" {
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
		Meta:   modpack.Meta{ID: "modpack.local/pack", Version: "1.0.0", Name: "Pack"},
		Output: out,
	})
	if res.ErrorCode != "" || res.Path != out+".zip" || res.Size == 0 {
		t.Fatalf("export %+v", res)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"content/worlds/Home.mcworld", "files/mods/Raw/Raw.dll", "lip.toml"}) {
		t.Errorf("archive %v", names)
	}

	bad := ExportModpack(context.Background(), "Pack", types.ModpackExportRequest{
		Meta: modpack.Meta{ID: "no", Version: "x"}, Output: out + "2.zip"})
	if bad.ErrorCode != "ERR_MODPACK_INVALID_METADATA" {
		t.Errorf("invalid meta: %+v", bad)
	}
	if _, err := os.Stat(out + "2.zip"); !os.IsNotExist(err) {
		t.Error("a failed export left a file")
	}
}

func TestExportModpackRefusesUWP(t *testing.T) {
	_, _, versionsDir := setupInstanceBackupEnv(t)
	createTestInstance(t, versionsDir, "U", versions.VersionMeta{PackageType: "uwp"})
	if got := PlanModpackExport("U", "").ErrorCode; got != "ERR_UWP_UNSUPPORTED_FEATURE" {
		t.Errorf("code %q", got)
	}
}
