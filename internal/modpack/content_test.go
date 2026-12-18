package modpack_test

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/liphost"
	"github.com/liteldev/LeviLauncher/internal/modpack"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("unexpected request %s", r.URL)
	return nil, errors.New("no network")
}

type staticGameProvider struct{ build string }

func (g staticGameProvider) Installed(context.Context, string) (*versions.GameVersion, error) {
	gv, ok := versions.ParseGame(g.build)
	if !ok {
		return nil, nil
	}
	return &gv, nil
}

func (g staticGameProvider) Install(context.Context, string, versions.GameVersion, string, host.Reporter) error {
	return errors.New("not supported")
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeZipFile(t *testing.T, dst string, files map[string]string) string {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dst
}

// TestExportContentPackagesAndModsInstallsBack exports an instance whose
// mods, pack, add-on and world were imported (content packages of
// levimc.internal) or added by hand, then installs the modpack into a new
// workspace: every one comes back, several mods in one entry.
func TestExportContentPackagesAndModsInstallsBack(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	openEng := func(dir string) *engine.Engine {
		env := liphost.NewEnvironment(t.TempDir(), noNetwork{t})
		eng, err := engine.Open(dir, engine.EngineOptions{
			Side:          "client",
			Platform:      "win-x64",
			ProtectedDirs: []string{"mods"},
		}, host.Host{
			GameProvider:   staticGameProvider{build: "1.21.130.3"},
			AssetHandler:   pkgmgr.NewClientAssetHandler(nil),
			SourceProvider: pkgmgr.NewClientSourceProvider("", env),
			Environment:    env,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = eng.Close() })
		return eng
	}

	eng := openEng(root)
	contentDir := t.TempDir()
	var imported []string
	for _, spec := range []struct {
		name  string
		files map[string]string
	}{
		{"Chat.mcmod", map[string]string{
			"manifest.json": `{"name":"Chat","entry":"chat.dll","version":"1.0.0","type":"native"}`, "chat.dll": "c"}},
		{"RP.mcpack", map[string]string{
			"manifest.json": `{"header":{"name":"RP","uuid":"aaaaaaaa-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"resources"}]}`}},
		{"Addon.mcaddon", map[string]string{
			"BP/manifest.json": `{"header":{"name":"BP","uuid":"aaaaaaaa-0000-0000-0000-000000000002","version":[1,0,0]},"modules":[{"type":"data"}]}`}},
		{"Sky.mcworld", map[string]string{
			"level.dat": "x", "levelname.txt": "Sky"}},
	} {
		zpath := writeZipFile(t, filepath.Join(contentDir, spec.name), spec.files)
		lp, err := eng.ReadLocal(ctx, zpath)
		if err != nil {
			t.Fatalf("ReadLocal(%s): %v", spec.name, err)
		}
		stored, err := eng.Store(ctx, lp)
		if err != nil {
			t.Fatalf("Store(%s): %v", spec.name, err)
		}
		imported = append(imported, stored)
	}
	if err := eng.Install(ctx, imported, engine.OperationOptions{}); err != nil {
		t.Fatal(err)
	}
	// Played since: the world changed.
	writeFile(t, root, "worlds/Sky/db/new", "progress")
	// Added by hand: two mods.
	writeFile(t, root, "mods/Raw/manifest.json", `{"name":"Raw","entry":"raw.dll","version":"0.1.0","type":"native"}`)
	writeFile(t, root, "mods/Raw/raw.dll", "raw")
	writeFile(t, root, "mods/Other/manifest.json", `{"name":"Other","entry":"o.dll","version":"0.2.0","type":"native"}`)
	writeFile(t, root, "mods/Other/o.dll", "o")

	lock, err := packagefile.ReadState(root)
	if err != nil {
		t.Fatal(err)
	}
	src := modpack.Source{InstanceDir: root, Lock: lock, Platform: "win-x64", Game: "1.21.130",
		BehaviorPacks: filepath.Join(root, "behavior_packs"), ResourcePacks: filepath.Join(root, "resource_packs"),
		WorldsDir: filepath.Join(root, "worlds")}
	plan, err := modpack.BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, it := range plan.Items {
		if it.Kind == modpack.KindDependency || strings.Contains(it.Name, "levimc.internal") {
			t.Fatalf("item %+v", it)
		}
		kinds = append(kinds, string(it.Kind)+":"+it.Name)
	}
	slices.Sort(kinds)
	want := []string{"addon:Addon", "mod:Chat", "mod:Other", "mod:Raw", "resourcePack:RP", "world:Sky"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("items %v, want %v", kinds, want)
	}

	out := filepath.Join(t.TempDir(), "pack-1.0.0.mcmodpack")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Write(ctx, src, nil, modpack.Meta{ID: "modpack.local/p", Version: "1.0.0"}, f, nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	d, err := packagefile.Parse(readEntry(t, out, "lip.toml"))
	if err != nil {
		t.Fatal(err)
	}
	e := d.SelectEntry("", "client", "win-x64")
	var mcmodCount int
	for _, a := range e.Assets {
		if a.Type == "mcmod" {
			mcmodCount++
		}
		if a.Src == nil || *a.Src == "" || a.Type == "self" {
			t.Fatalf("asset %+v", a)
		}
	}
	var nonGameDeps int
	for _, dep := range e.Deps {
		if dep.Key != "github.com/LiteLDev/minecraft" {
			nonGameDeps++
		}
	}
	if mcmodCount != 3 || nonGameDeps != 0 {
		t.Fatalf("entry %+v", e)
	}

	// It installs back.
	target := t.TempDir()
	if err := openEng(target).Install(ctx, []string{out}, engine.OperationOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"mods/Chat/chat.dll", "mods/Raw/raw.dll", "mods/Other/o.dll",
		"resource_packs/aaaaaaaa-0000-0000-0000-000000000001/manifest.json",
		"behavior_packs/aaaaaaaa-0000-0000-0000-000000000002/manifest.json", "worlds/Sky/db/new"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	installed, _ := packagefile.ReadState(target)
	if installed == nil || len(installed.Packages) != 1 || ids.Identity(installed.Packages[0].Manifest.ID, installed.Packages[0].Variant) != "modpack.local/p" {
		t.Fatalf("installed %+v", installed)
	}
}

func readEntry(t *testing.T, zipPath, name string) []byte {
	t.Helper()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatalf("%s has no %s", zipPath, name)
	return nil
}
