package cli

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/modpack"
	"github.com/liteldev/LeviLauncher/internal/types"
)

func strPtrCLI(s string) *string { return &s }

func installFakeModpackExport(t *testing.T) *types.ModpackExportRequest {
	t.Helper()
	plan, export := mpPlan, mpExport
	t.Cleanup(func() { mpPlan, mpExport = plan, export })
	var got types.ModpackExportRequest
	mpPlan = func(name, player string) types.ModpackExportPlan {
		return types.ModpackExportPlan{Name: name, GameVersion: "1.21.50", Game: "1.21.50", LeviLamina: "1.9.3",
			Player: "100", Items: []types.ModpackItem{
				{ID: "dependency:github.com/LiteLDev/LeviLamina", Kind: string(modpack.KindDependency), Name: "github.com/LiteLDev/LeviLamina", Detail: strPtrCLI("1.9.3"), Required: true},
				{ID: "dependency:github.com/a/foo", Kind: string(modpack.KindDependency), Name: "github.com/a/foo", Detail: strPtrCLI("2.0.1")},
				{ID: "config:Foo", Kind: string(modpack.KindConfig), Name: "Foo", Owner: strPtrCLI("dependency:github.com/a/foo"), Size: 10},
				{ID: "world:w1", Kind: string(modpack.KindWorld), Name: "Home", Size: 100},
			}}
	}
	mpExport = func(_ context.Context, name string, req types.ModpackExportRequest) types.ModpackExportResult {
		got = req
		return types.ModpackExportResult{Path: req.Output, Size: 42}
	}
	return &got
}

func TestInstanceExport(t *testing.T) {
	h := newHarness(t)
	req := installFakeModpackExport(t)
	h.add("My Survival", "1.21.50", "release", "gdk")

	code, out, errOut := h.run("instance", "export", "My Survival", "--dry-run")
	if code != 0 || !strings.Contains(out, "modpack of Minecraft 1.21.50 with LeviLamina 1.9.3") || !strings.Contains(out, "[world:w1]") {
		t.Fatalf("dry run: %d %q %q", code, out, errOut)
	}
	// Without -o the file is <name>-<version>.mcmodpack.
	if code, _, errOut := h.run("instance", "export", "My Survival", "--pack-version", "2.1.0"); code != 0 ||
		filepath.Base(req.Output) != "My Survival-2.1.0.mcmodpack" {
		t.Fatalf("no output: %d %q %q", code, errOut, req.Output)
	}
	if got := modpackFileName(`a/b: c. `, "1.0.0"); got != "a_b_ c-1.0.0.mcmodpack" {
		t.Errorf("modpackFileName = %q", got)
	}
	if code, _, _ := h.run("instance", "export", "My Survival", "--dry-run", "--exclude", "dependency:github.com/LiteLDev/LeviLamina"); code != ExitUsage {
		t.Fatalf("excluding LeviLamina: %d", code)
	}
	if code, _, _ := h.run("instance", "export", "My Survival", "--dry-run", "--exclude", "nope"); code != ExitUsage {
		t.Fatalf("unknown item: %d", code)
	}

	code, out, errOut = h.run("instance", "export", "My Survival", "-o", "pack.mcmodpack", "--exclude", "dependency:github.com/a/foo", "--json")
	var r instanceExportResult
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil {
		t.Fatalf("export: %d %q %q", code, out, errOut)
	}
	if len(r.Items) != 2 || r.Bytes != 42 || !filepath.IsAbs(r.Path) {
		t.Errorf("result %+v", r)
	}
	if req.Meta.ID != "modpack.local/my-survival" || req.Meta.Version != "1.0.0" || req.Meta.Name != "My Survival" ||
		len(req.Exclude) != 1 || req.Player != "100" {
		t.Errorf("request %+v", req)
	}
}

func TestInstanceCreateModpackArguments(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.zip")
	f, _ := os.Create(plain)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("lip.toml")
	_, _ = w.Write([]byte("format = 4\nid = \"modpack.local/p\"\nversion = \"1.0.0\"\n[[variants.\"\"]]\nside = \"client\"\nplatform = \"win-x64\"\n"))
	_ = zw.Close()
	_ = f.Close()

	if code, _, errOut := h.run("instance", "create", "1.21.50", "--modpack", plain); code != ExitUsage || !strings.Contains(errOut, "leave out") {
		t.Fatalf("version and modpack: %d %q", code, errOut)
	}
	if code, _, errOut := h.run("instance", "create", "--modpack", plain); code != ExitUsage || !strings.Contains(errOut, "not a modpack") {
		t.Fatalf("not a modpack: %d %q", code, errOut)
	}
	if code, _, _ := h.run("instance", "create"); code != ExitUsage {
		t.Fatalf("nothing to install: %d", code)
	}

	// A modpack sets up the game of its game dependency: on the client game,
	// on LeviLamina, or on both; without one, there is no game to set up.
	noGame := filepath.Join(dir, "nogame.zip")
	f, _ = os.Create(noGame)
	zw = zip.NewWriter(f)
	w, _ = zw.Create("lip.toml")
	_, _ = w.Write([]byte("format = 4\nid = \"modpack.local/p\"\nversion = \"1.0.0\"\n[[variants.\"\"]]\nside = \"client\"\n" +
		"platform = \"win-x64\"\n[variants.\"\".deps]\n\"@modpack\" = \"*\"\n\"github.com/a/foo\" = \"1.0.0\"\n"))
	_ = zw.Close()
	_ = f.Close()
	if code, _, errOut := h.run("instance", "create", "--modpack", noGame); code == 0 ||
		!strings.Contains(errOut, "ERR_MODPACK_NO_GAME_DEPENDENCY") {
		t.Fatalf("no game dependency: %d %q", code, errOut)
	}

	// A .mcmodpack needs the game dependency; a legacy modpack without it
	// is no .mcmodpack.
	legacy := filepath.Join(dir, "legacy.mcmodpack")
	f, _ = os.Create(legacy)
	zw = zip.NewWriter(f)
	w, _ = zw.Create("lip.toml")
	_, _ = w.Write([]byte("format = 4\nid = \"modpack.local/p\"\nversion = \"1.0.0\"\n[[variants.\"\"]]\nside = \"client\"\nplatform = \"win-x64\"\n" +
		"[variants.\"\".deps]\n\"@modpack\" = \"*\"\n\"github.com/LiteLDev/LeviLamina#client\" = \"1.9.3\"\n"))
	_ = zw.Close()
	_ = f.Close()
	if code, _, errOut := h.run("instance", "create", "--modpack", legacy); code != ExitUsage || !strings.Contains(errOut, "not a modpack") {
		t.Fatalf("legacy .mcmodpack: %d %q", code, errOut)
	}
}

func TestShortPackageIDHidesLevimcInternal(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/LiteLDev/LegacyMoney":  "LiteLDev/LegacyMoney",
		"levimc.internal/mcmod/BetterChat": "mcmod/BetterChat",
		"example.com/x/y":                  "example.com/x/y",
	} {
		if got := shortPackageID(in); got != want {
			t.Errorf("shortPackageID(%q) = %q, want %q", in, got, want)
		}
	}
}
