package localcontent

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

const packUUID = "0D6F8C2A-91B4-4C5E-A1F0-3B2C9D8E7F61"

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[n]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipSource(t *testing.T, files map[string]string) archive.Source {
	t.Helper()
	src, err := archive.OpenZipBytes(zipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func packManifest(uuid, version, module string) string {
	return `{"format_version":2,"header":{"name":"Faithful","uuid":"` + uuid + `","version":` + version +
		`},"modules":[{"type":"` + module + `","uuid":"11111111-2222-3333-4444-555555555555","version":[1,0,0]}]}`
}

func TestReadIdentity(t *testing.T) {
	for _, tc := range []struct {
		name          string
		content       Content
		id, version   string
		displayedName string
	}{
		{"mod in a folder of the archive", Content{Type: pkgmodel.AssetMcmod, Dir: "BetterChat", Name: "chat.mcmod",
			Src: zipSource(t, map[string]string{"BetterChat/manifest.json": `{"name":"BetterChat","entry":"a.dll","version":"1.2.3-rc.1","type":"native"}`, "BetterChat/a.dll": "x"})},
			"levimc.internal/mcmod/BetterChat", "1.2.3", "BetterChat"},
		{"mod without a.b.c", Content{Type: pkgmodel.AssetMcmod, Name: "m.zip",
			Src: zipSource(t, map[string]string{"manifest.json": `{"name":"M","entry":"a.dll","version":"latest","type":"native"}`})},
			"levimc.internal/mcmod/M", "0.0.0", "M"},
		{"pack", Content{Type: pkgmodel.AssetMcpack, Name: "Faithful.mcpack",
			Src: zipSource(t, map[string]string{"RP/manifest.json": packManifest(packUUID, "[1,20,3]", "resources")})},
			"levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61", "1.20.3", "Faithful"},
		{"pack with a string version", Content{Type: pkgmodel.AssetMcpack, Name: "p.mcpack",
			Src: zipSource(t, map[string]string{"manifest.json": packManifest(packUUID, `"2.0.1"`, "data")})},
			"levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61", "2.0.1", "Faithful"},
		{"add-on", Content{Type: pkgmodel.AssetMcaddon, Name: "My Cool Add-On v2.mcaddon",
			Src: zipSource(t, map[string]string{"a.mcpack": "x"})},
			"levimc.internal/mcaddon/my-cool-add-on-v2", "0.0.0", "My Cool Add-On v2"},
		{"world with a level name", Content{Type: pkgmodel.AssetMcworld, Name: "download.mcworld",
			Src: zipSource(t, map[string]string{"w/level.dat": "x", "w/levelname.txt": "\uFEFFSky Block!\n"})},
			"levimc.internal/mcworld/sky-block", "0.0.0", "Sky Block!"},
		{"world named by its folder", Content{Type: pkgmodel.AssetMcworld, Name: "AbC.d=", Folder: true,
			Src: zipSource(t, map[string]string{"level.dat": "x"})},
			"levimc.internal/mcworld/abc-d", "0.0.0", "AbC.d="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Read(tc.content, "win-x64")
			if err != nil {
				t.Fatal(err)
			}
			if p.ID != tc.id || p.Version != tc.version || p.Name != tc.displayedName {
				t.Fatalf("= %s %s %q", p.ID, p.Version, p.Name)
			}
			e := p.Document.SelectEntry("", pkgmodel.SideClient, "win-x64")
			if p.Document.ID != tc.id || e == nil || len(e.Assets) != 1 || e.Assets[0].Type != tc.content.Type ||
				e.Assets[0].Src != p.Src() || !strings.HasPrefix(p.Src(), "content/") {
				t.Fatalf("document %+v %+v", p.Document, e)
			}
		})
	}
	if _, err := Read(Content{Type: pkgmodel.AssetMcpack, Name: "x.mcpack",
		Src: zipSource(t, map[string]string{"manifest.json": `{"header":{}}`})}, "win-x64"); err == nil {
		t.Error("a pack without a uuid has an identity")
	}
	if _, err := Read(Content{Type: pkgmodel.AssetMcmod, Name: "x.mcmod",
		Src: zipSource(t, map[string]string{"manifest.json": `{"name":"../x"}`})}, "win-x64"); err == nil {
		t.Error("a mod with an invalid name has an identity")
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"My World": "my-world", "--a__b--": "a-b", "我的世界": "content", "": "content", "v2": "v2-content", "V10": "v10-content",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStoreIsContentAddressed(t *testing.T) {
	root := t.TempDir()
	read := func() *Package {
		p, err := Read(Content{Type: pkgmodel.AssetMcpack, Name: "Faithful.mcpack",
			Src: zipSource(t, map[string]string{"manifest.json": packManifest(packUUID, "[1,0,0]", "resources"), "a.png": "png"})}, "win-x64")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, err := read().Store(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := read().Store(root)
	if err != nil || second != first {
		t.Fatalf("stored again at %s (%v), first at %s", second, err, first)
	}
	if filepath.Dir(first) != filepath.Join(root, ".lip", "local") || len(filepath.Base(first)) != 64 {
		t.Fatalf("path %s", first)
	}
	entries, _ := os.ReadDir(filepath.Dir(first))
	if len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
	src, err := archive.OpenLocalZip(first)
	if err != nil {
		t.Fatal(err)
	}
	if keys := src.Keys(); !reflect.DeepEqual(keys, []string{"lip.toml", "content/Faithful.mcpack"}) {
		t.Fatalf("keys %v", keys)
	}
}

// noNetwork fails every request: a content package never goes to the
// network.
type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("unexpected request %s", r.URL)
	return nil, errors.New("no network")
}

func newEngine(t *testing.T, root string, layout *install.BedrockLayout) *engine.Engine {
	return engine.New(root, engine.Options{Platform: "win-x64", BedrockLayout: layout, GameVersion: "1.21.130.3",
		HTTPClient: &http.Client{Transport: noNetwork{t}}}, nil)
}

func storePack(t *testing.T, root, version, image string) string {
	t.Helper()
	p, err := Read(Content{Type: pkgmodel.AssetMcpack, Name: "Faithful.mcpack",
		Src: zipSource(t, map[string]string{"manifest.json": packManifest(packUUID, version, "resources"), "a.png": image})}, "win-x64")
	if err != nil {
		t.Fatal(err)
	}
	path, err := p.Store(root)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInstallImportAgainAndResolveFromStateOnly(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	e := newEngine(t, root, nil)
	id := "levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61"
	path := storePack(t, root, "[1,0,0]", "old")
	if err := e.Install(ctx, []string{path}, false, false, false); err != nil {
		t.Fatal(err)
	}
	lf, _, err := pkgfile.LoadWorkspace(root)
	if err != nil || len(lf.Packages) != 1 {
		t.Fatalf("state %+v %v", lf, err)
	}
	p := lf.Packages[0]
	source, _ := ref.FromFile(path, "")
	if install.LockedIdentity(&p) != id || p.Ref != source.String() || !p.Explicit {
		t.Fatalf("recorded %s %s", install.LockedIdentity(&p), p.Ref)
	}
	pack := filepath.Join(root, "resource_packs", "0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61", "a.png")
	if b, _ := os.ReadFile(pack); string(b) != "old" {
		t.Fatalf("pack %q", b)
	}

	// Importing it again (InstallLocalPackage: install, then update when it
	// is explicitly installed) replaces it rather than adding another.
	newer := storePack(t, root, "[1,1,0]", "new")
	if err := e.Install(ctx, []string{newer}, false, false, false); !errors.Is(err, engine.ErrAlreadyExplicitlyInstalled) {
		t.Fatalf("install again: %v", err)
	}
	if err := e.Update(ctx, []string{newer}, false, false); err != nil {
		t.Fatal(err)
	}
	lf, _, _ = pkgfile.LoadWorkspace(root)
	if len(lf.Packages) != 1 || install.LockedVersion(&lf.Packages[0]) != "1.1.0" {
		t.Fatalf("after importing again: %+v", lf.Packages)
	}
	if b, _ := os.ReadFile(pack); string(b) != "new" {
		t.Fatalf("pack %q", b)
	}

	// Named by its id, it resolves to the installed copy only.
	if err := e.Update(ctx, []string{id}, false, false); err != nil {
		t.Fatalf("update by id: %v", err)
	}
	if lf, _, _ = pkgfile.LoadWorkspace(root); len(lf.Packages) != 1 || !strings.HasPrefix(lf.Packages[0].Ref, "file:") {
		t.Fatalf("after updating by id: %+v", lf.Packages)
	}
	err = e.Install(ctx, []string{"levimc.internal/mcpack/11111111-2222-3333-4444-555555555555"}, false, false, false)
	if err == nil || !strings.Contains(err.Error(), "never downloaded") {
		t.Fatalf("not installed: %v", err)
	}

	// A package that depends on it gets the installed copy.
	writeFiles(t, root, map[string]string{"dependent/lip.toml": `format = 4
id = "example.com/dependent"
version = "1.0.0"
[[variants.""]]
side = "client"
platform = "win-x64"
[variants."".deps]
"` + id + `" = ">=1.0.0"
`})
	if err := e.Install(ctx, []string{filepath.Join(root, "dependent")}, false, false, false); err != nil {
		t.Fatalf("dependent: %v", err)
	}
}

func TestAdoptRecordsUnmanagedContentOnce(t *testing.T) {
	root := t.TempDir()
	shared := t.TempDir() // a pack folder outside the instance, by its absolute path
	layout := &install.BedrockLayout{
		BehaviorPacks: "behavior_packs",
		ResourcePacks: filepath.ToSlash(filepath.Join(shared, "resource_packs")),
		Worlds:        "worlds",
	}
	writeFiles(t, root, map[string]string{
		"mods/Chat/manifest.json":          `{"name":"BetterChat","entry":"a.dll","version":"0.3.0","type":"native"}`,
		"mods/Chat/a.dll":                  "dll",
		"mods/Off/manifest.json.close":     "{}", // a disabled mod is left alone
		"mods/Bad/manifest.json":           `{"name":"../bad"}`,
		"behavior_packs/bp/manifest.json":  packManifest("aaaaaaaa-0000-0000-0000-000000000001", "[2,0,0]", "data"),
		"behavior_packs/nopack/readme.txt": "x",
		"worlds/abc=/level.dat":            "lvl",
		"worlds/abc=/levelname.txt":        "My World",
	})
	writeFiles(t, shared, map[string]string{
		"resource_packs/rp/manifest.json": packManifest(packUUID, "[1,0,0]", "resources"),
	})
	var logs []string
	logf := func(s string) { logs = append(logs, s) }
	ids, err := Adopt(root, layout, "win-x64", logf)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(ids)
	want := []string{
		"levimc.internal/mcmod/BetterChat",
		"levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61",
		"levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001",
		"levimc.internal/mcworld/my-world",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("adopted %v\n%v", ids, logs)
	}
	lf, _, err := pkgfile.LoadWorkspace(root)
	if err != nil || lf.Platform != "win-x64" || lf.Side != pkgmodel.SideClient {
		t.Fatalf("state %+v %v", lf, err)
	}
	byID := map[string]pkgmodel.LockedPackage{}
	for i := range lf.Packages {
		byID[install.LockedIdentity(&lf.Packages[i])] = lf.Packages[i]
	}
	mod := byID["levimc.internal/mcmod/BetterChat"]
	if install.LockedVersion(&mod) != "0.3.0" || !reflect.DeepEqual(mod.Files, []string{"mods/Chat/a.dll", "mods/Chat/manifest.json"}) {
		t.Fatalf("mod %+v", mod)
	}
	rp := byID[want[1]]
	if !reflect.DeepEqual(rp.Files, []string{layout.ResourcePacks + "/rp/manifest.json"}) {
		t.Fatalf("shared pack %+v", rp.Files)
	}
	world := byID[want[3]]
	if len(world.Files) != 0 || !reflect.DeepEqual(world.Worlds, []string{"worlds/abc="}) {
		t.Fatalf("world %+v", world)
	}
	for _, p := range lf.Packages {
		source, _, ok := ref.TryParse(p.Ref, true)
		local, _ := source.LocalPath()
		if !ok || source.Kind != ref.KindFile || filepath.Dir(local) != filepath.Join(root, ".lip", "local") {
			t.Fatalf("ref %s", p.Ref)
		}
	}
	// Only the state file and .lip/local changed.
	if _, err := os.Stat(filepath.Join(root, "mods", "Chat", "a.dll")); err != nil {
		t.Fatal(err)
	}

	// Idempotent.
	before, _ := os.ReadFile(filepath.Join(root, ".lip", "state.json"))
	again, err := Adopt(root, layout, "win-x64", logf)
	after, _ := os.ReadFile(filepath.Join(root, ".lip", "state.json"))
	if err != nil || len(again) != 0 || !bytes.Equal(before, after) {
		t.Fatalf("again: %v %v", again, err)
	}

	// The adopted packages are packages like any other: uninstalling the mod
	// deletes its files.
	e := newEngine(t, root, layout)
	if err := e.Uninstall(context.Background(), []string{"levimc.internal/mcmod/BetterChat"}, false, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "mods", "Chat")); !os.IsNotExist(err) {
		t.Fatalf("mod folder left: %v", err)
	}
}

func TestSharedLayoutOutsideTheWorkspace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	shared := filepath.ToSlash(t.TempDir())
	layout := &install.BedrockLayout{
		BehaviorPacks: shared + "/behavior_packs", ResourcePacks: shared + "/resource_packs",
		Worlds:       shared + "/minecraftWorlds",
		TargetWorlds: func(string) ([]string, error) { return nil, nil },
	}
	e := newEngine(t, root, layout)
	pack := storePack(t, root, "[1,0,0]", "png")
	w, err := Read(Content{Type: pkgmodel.AssetMcworld, Name: "Sky.mcworld",
		Src: zipSource(t, map[string]string{"level.dat": "x", "levelname.txt": "Sky", "db/a": "a"})}, "win-x64")
	if err != nil {
		t.Fatal(err)
	}
	world, err := w.Store(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Install(ctx, []string{pack, world}, false, false, false); err != nil {
		t.Fatal(err)
	}
	packFile := shared + "/resource_packs/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61/a.png"
	if _, err := os.Stat(filepath.FromSlash(packFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.FromSlash(shared + "/minecraftWorlds/Sky/db/a")); err != nil {
		t.Fatal(err)
	}
	lf, _, _ := pkgfile.LoadWorkspace(root)
	var files, worlds []string
	for _, p := range lf.Packages {
		files = append(files, p.Files...)
		worlds = append(worlds, p.Worlds...)
	}
	sort.Strings(files)
	if !reflect.DeepEqual(files, []string{packFile[:len(packFile)-len("a.png")] + "a.png",
		packFile[:len(packFile)-len("a.png")] + "manifest.json"}) || !reflect.DeepEqual(worlds, []string{shared + "/minecraftWorlds/Sky"}) {
		t.Fatalf("files %v worlds %v", files, worlds)
	}
	// Uninstalling deletes the pack, and its emptied folder, but keeps the
	// world (it is never owned) and the shared folders.
	if err := e.Uninstall(ctx, []string{"levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61"}, false, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.FromSlash(shared + "/resource_packs/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61")); !os.IsNotExist(err) {
		t.Fatalf("pack left: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(shared + "/resource_packs")); err != nil {
		t.Fatalf("shared folder: %v", err)
	}
	// The world is there: importing it again records it, and skips it.
	if err := e.Update(ctx, []string{world}, false, false); err != nil {
		t.Fatal(err)
	}
}
