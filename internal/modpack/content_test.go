package modpack

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/localcontent"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("unexpected request %s", r.URL)
	return nil, errors.New("no network")
}

func zipOf(t *testing.T, files map[string]string) archive.Source {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(content))
	}
	zw.Close()
	src, err := archive.OpenZipBytes(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// TestExportContentPackagesAndModsInstallsBack exports an instance whose
// mods, pack, add-on and world were imported (content packages of
// levimc.internal) or added by hand, then installs the modpack into a new
// workspace: every one comes back, several mods in one entry.
func TestExportContentPackagesAndModsInstallsBack(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	newEngine := func(dir string) *engine.Engine {
		return engine.New(dir, engine.Options{Platform: "win-x64", GameVersion: "1.21.130.3",
			HTTPClient: &http.Client{Transport: noNetwork{t}}}, nil)
	}
	// Imported: a mod, a pack, an add-on and a world.
	var imported []string
	for _, c := range []localcontent.Content{
		{Type: pkgmodel.AssetMcmod, Name: "Chat.mcmod", Src: zipOf(t, map[string]string{
			"manifest.json": `{"name":"Chat","entry":"chat.dll","version":"1.0.0","type":"native"}`, "chat.dll": "c"})},
		{Type: pkgmodel.AssetMcpack, Name: "RP.mcpack", Src: zipOf(t, map[string]string{
			"manifest.json": `{"header":{"name":"RP","uuid":"aaaaaaaa-0000-0000-0000-000000000001","version":[1,0,0]},"modules":[{"type":"resources"}]}`})},
		{Type: pkgmodel.AssetMcaddon, Name: "Addon.mcaddon", Src: zipOf(t, map[string]string{
			"BP/manifest.json": `{"header":{"name":"BP","uuid":"aaaaaaaa-0000-0000-0000-000000000002","version":[1,0,0]},"modules":[{"type":"data"}]}`})},
		{Type: pkgmodel.AssetMcworld, Name: "Sky.mcworld", Src: zipOf(t, map[string]string{
			"level.dat": "x", "levelname.txt": "Sky"})},
	} {
		p, err := localcontent.Read(c, "win-x64")
		if err != nil {
			t.Fatal(err)
		}
		path, err := p.Store(root)
		if err != nil {
			t.Fatal(err)
		}
		imported = append(imported, path)
	}
	if err := newEngine(root).Install(ctx, imported, false, false, false); err != nil {
		t.Fatal(err)
	}
	// Played since: the world changed.
	write(t, root, "worlds/Sky/db/new", "progress")
	// Added by hand: two mods.
	write(t, root, "mods/Raw/manifest.json", `{"name":"Raw","entry":"raw.dll","version":"0.1.0","type":"native"}`)
	write(t, root, "mods/Raw/raw.dll", "raw")
	write(t, root, "mods/Other/manifest.json", `{"name":"Other","entry":"o.dll","version":"0.2.0","type":"native"}`)
	write(t, root, "mods/Other/o.dll", "o")

	lock, _, err := pkgfile.LoadWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	src := Source{InstanceDir: root, Lock: lock, Platform: "win-x64", Game: "1.21.130",
		BehaviorPacks: filepath.Join(root, "behavior_packs"), ResourcePacks: filepath.Join(root, "resource_packs"),
		WorldsDir: filepath.Join(root, "worlds")}
	plan, err := BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, it := range plan.Items {
		if it.Kind == KindDependency || strings.Contains(it.Name, "levimc.internal") {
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
	if err := plan.Write(ctx, src, nil, Meta{ID: "modpack.local/p", Version: "1.0.0"}, f, nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	d, err := pkgfile.ParseTOML(readEntry(t, out, "lip.toml"))
	if err != nil {
		t.Fatal(err)
	}
	e := d.SelectEntry("", pkgmodel.SideClient, "win-x64")
	if len(e.McmodAssets()) != 3 || len(e.Deps) != 0 {
		t.Fatalf("entry %+v", e)
	}
	for _, a := range e.Assets {
		if !a.Embedded() || a.Type == pkgmodel.AssetSelf {
			t.Fatalf("asset %+v", a)
		}
	}

	// It installs back.
	target := t.TempDir()
	if err := newEngine(target).Install(ctx, []string{out}, false, false, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"mods/Chat/chat.dll", "mods/Raw/raw.dll", "mods/Other/o.dll",
		"resource_packs/aaaaaaaa-0000-0000-0000-000000000001/manifest.json",
		"behavior_packs/aaaaaaaa-0000-0000-0000-000000000002/manifest.json", "worlds/Sky/db/new"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	installed, _, _ := pkgfile.LoadWorkspace(target)
	if len(installed.Packages) != 1 || install.LockedIdentity(&installed.Packages[0]) != "modpack.local/p" {
		t.Fatalf("installed %+v", installed.Packages)
	}
}

func readEntry(t *testing.T, path, name string) []byte {
	t.Helper()
	src, err := archive.OpenLocalZip(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := src.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var buf bytes.Buffer
	buf.ReadFrom(r)
	return buf.Bytes()
}

func TestDisplayIdentityHidesLevimcInternal(t *testing.T) {
	for in, want := range map[string]string{
		"levimc.internal/mcworld/sky": "mcworld/sky",
		"github.com/a/b#client":       "github.com/a/b",
	} {
		if got := displayIdentity(in); got != want {
			t.Errorf("displayIdentity(%q) = %q, want %q", in, got, want)
		}
	}
}
