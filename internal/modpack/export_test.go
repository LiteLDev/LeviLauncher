package modpack

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/LiteLDev/lip/sdk/go/versions"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func locked(id, variant, version, ref string, explicit bool, files ...string) packagefile.StatePackage {
	var deps []packagefile.Dependency
	if id == "example.com/local" {
		deps = []packagefile.Dependency{{Key: "github.com/a/needed", Range: "^1.0.0"}}
	}
	return packagefile.StatePackage{
		Manifest: &packagefile.Document{
			Format:  4,
			ID:      id,
			Version: version,
			Variants: []packagefile.VariantEntries{
				{
					Name: variant,
					Entries: []packagefile.Entry{
						{
							Side:     "client",
							Platform: "win-x64",
							Deps:     deps,
						},
					},
				},
			},
		},
		Variant:  variant,
		Explicit: explicit,
		Ref:      ref,
		Files:    files,
	}
}

const data = "Minecraft Bedrock/Users/Shared/games/com.mojang/"

func fixture(t *testing.T) Source {
	root := t.TempDir()
	// LeviLamina and a mod from outside, with configuration.
	write(t, root, "mods/LeviLamina/LeviLamina.dll", "dll")
	write(t, root, "mods/LeviLamina/config/config.json", `{"a":1}`)
	write(t, root, "mods/Foo/Foo.dll", "foo")
	write(t, root, "mods/Foo/config/sub/x.toml", "x=1")
	write(t, root, "mods/Foo/config/readme.txt", "not config")
	write(t, root, "mods/Foo/data/config.json", "{}")
	write(t, root, "mods/Foo/config.toml", "y=2")
	// A dependency only a local package needs, and one nothing explicit needs.
	write(t, root, "mods/Needed/Needed.dll", "n")
	write(t, root, "mods/Transitive/T.dll", "t")
	// A local package.
	write(t, root, "mods/Local/Local.dll", "local")
	write(t, root, "mods/Local/config/config.json", "{}")
	// A mod added by hand.
	write(t, root, "mods/Raw/manifest.json", `{"name":"Raw","version":"0.1.0"}`)
	write(t, root, "mods/Raw/Raw.dll", "raw")
	// Packs: one from a package, one added by hand.
	write(t, root, data+"resource_packs/fromPkg/manifest.json", `{"header":{"name":"P","version":[1,0,0]}}`)
	write(t, root, data+"resource_packs/mine/manifest.json", `{"header":{"name":"My RP","version":[1,2,3]}}`)
	write(t, root, data+"resource_packs/mine/textures/a.png", "png")
	// Worlds of the player: one from a package, one played.
	worlds := "Minecraft Bedrock/Users/123/games/com.mojang/minecraftWorlds/"
	write(t, root, worlds+"pkgWorld/level.dat", "x")
	write(t, root, worlds+"abc=/level.dat", "lvl")
	write(t, root, worlds+"abc=/levelname.txt", "My {{World}}\n")

	ll := locked("github.com/LiteLDev/LeviLamina", "client", "1.9.3", "github.com/LiteLDev/LeviLamina#client", true,
		"mods/LeviLamina/LeviLamina.dll")
	foo := locked("github.com/a/foo", "", "2.0.1", "github.com/a/foo", true,
		"mods/Foo/Foo.dll", "mods/Foo/config.toml", data+"resource_packs/fromPkg/manifest.json")
	worldBytes, _ := json.Marshal(map[string][]string{"worlds": {worlds + "pkgWorld"}})
	foo.AssetData = map[string]json.RawMessage{"mcworld": worldBytes}
	return Source{
		InstanceDir: root,
		Lock: &packagefile.StateFile{Packages: []packagefile.StatePackage{
			ll, foo,
			locked("github.com/a/needed", "", "1.4.0", "github.com/a/needed", false, "mods/Needed/Needed.dll"),
			locked("github.com/a/transitive", "", "3.0.0", "github.com/a/transitive", false, "mods/Transitive/T.dll"),
			locked("example.com/local", "", "0.1.0", "file:///tmp/local.zip", true,
				"mods/Local/Local.dll", "mods/Local/config/config.json"),
		}},
		Platform:      "win-x64",
		Game:          "1.21.130",
		ResourcePacks: filepath.Join(root, filepath.FromSlash(data+"resource_packs")),
		BehaviorPacks: filepath.Join(root, filepath.FromSlash(data+"behavior_packs")),
		WorldsDir:     filepath.Join(root, filepath.FromSlash(worlds)),
	}
}

func itemIDs(p *Plan) []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.ID)
	}
	return out
}

func TestBuildPlan(t *testing.T) {
	src := fixture(t)
	plan, err := BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Game != "1.21.130" || plan.LeviLamina != "1.9.3" {
		t.Errorf("game %q, LeviLamina %q", plan.Game, plan.LeviLamina)
	}
	want := []string{
		"dependency:github.com/LiteLDev/LeviLamina#client", "dependency:github.com/a/foo", "dependency:github.com/a/needed",
		"config:Foo", "config:LeviLamina", "config:Local", "mod:Raw",
		"localPackage:example.com/local", "resourcePack:mine", "world:abc=",
	}
	if got := itemIDs(plan); !slices.Equal(got, want) {
		t.Errorf("items\n%v\nwant\n%v", got, want)
	}
	for _, it := range plan.Items {
		switch it.ID {
		case "config:Foo":
			if !slices.Equal(it.Files, []string{"mods/Foo/config/sub/x.toml", "mods/Foo/config.toml"}) {
				t.Errorf("Foo configs %v", it.Files)
			}
		case "localPackage:example.com/local":
			if !slices.Equal(it.Files, []string{"mods/Local/Local.dll"}) {
				t.Errorf("local files %v", it.Files)
			}
		case "resourcePack:mine":
			if it.Name != "My RP" || it.Detail != "1.2.3" {
				t.Errorf("pack %+v", it)
			}
		case "world:abc=":
			if it.Name != "My {{World}}" {
				t.Errorf("world %+v", it)
			}
		}
	}
}

func TestPackWithoutLeviLaminaIsAModpackOfItsGame(t *testing.T) {
	src := fixture(t)
	src.Lock = nil
	plan, err := BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := plan.Manifest(nil, Meta{ID: "modpack.local/x", Version: "1.0.0"}, "win-x64")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := packagefile.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	e := parsed.SelectEntry("", "client", "win-x64")
	if plan.LeviLamina != "" || e == nil || !e.Modpack {
		t.Errorf("a pack without LeviLamina:\n%s", raw)
	}
	var nonGameDeps int
	gameRange := ""
	for _, d := range e.Deps {
		if d.Key == minecraftID {
			gameRange = d.Range
		} else {
			nonGameDeps++
		}
	}
	if gameRange != "1.21.130" || nonGameDeps != 0 {
		t.Errorf("deps = %+v:\n%s", e.Deps, raw)
	}
	if !strings.Contains(string(raw), `"github.com/LiteLDev/minecraft" = "1.21.130"`) {
		t.Errorf("game dependency:\n%s", raw)
	}
}

func TestNoGameVersionNoModpack(t *testing.T) {
	src := fixture(t)
	src.Game = ""
	plan, err := BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Manifest(nil, Meta{ID: "modpack.local/x", Version: "1.0.0"}, "win-x64"); !errors.Is(err, ErrNoGameVersion) {
		t.Errorf("err %v", err)
	}
	if err := plan.Write(context.Background(), src, nil, Meta{ID: "modpack.local/x", Version: "1.0.0"}, io.Discard, nil); !errors.Is(err, ErrNoGameVersion) {
		t.Errorf("write: %v", err)
	}
}

func TestWriteArchive(t *testing.T) {
	src := fixture(t)
	plan, err := BuildPlan(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	var last int64
	meta := Meta{ID: "modpack.local/my-pack", Version: "1.0.0", Name: "My {{pack}}", Description: "d"}
	if err := plan.Write(context.Background(), src, Exclude([]string{"config:LeviLamina", "dependency:github.com/a/foo"}),
		meta, &buf, func(done, total int64) { last = done }); err != nil {
		t.Fatal(err)
	}
	if last == 0 {
		t.Error("no progress")
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	files := map[string][]byte{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, _ := f.Open()
		files[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	slices.Sort(names)
	// A mod added by hand is an asset of type "mcmod", not files.
	want := []string{
		"config/mcmod/Local/config/config.json", "content/mcmod/Raw.mcmod", "content/mcpack/mine.mcpack",
		"content/mcworld/My {{World}}.mcworld", "files/mods/Local/Local.dll", "lip.toml",
	}
	if !slices.Equal(names, want) {
		t.Errorf("archive\n%v\nwant\n%v", names, want)
	}
	world, err := zip.NewReader(bytes.NewReader(files["content/mcworld/My {{World}}.mcworld"]), int64(len(files["content/mcworld/My {{World}}.mcworld"])))
	if err != nil || len(world.File) != 2 {
		t.Fatalf("world archive: %v", err)
	}

	parsed, err := packagefile.Parse(files["lip.toml"])
	if err != nil {
		t.Fatalf("lip.toml: %v\n%s", err, files["lip.toml"])
	}
	if parsed.ID != meta.ID || parsed.Info == nil || parsed.Info.Name == nil || *parsed.Info.Name != "My {{pack}}" {
		t.Errorf("document %+v %+v", parsed, parsed.Info)
	}
	e := parsed.SelectEntry("", "client", "win-x64")
	if e == nil || !e.Modpack {
		t.Fatalf("entry %+v", e)
	}
	var deps []string
	gameRange := ""
	for _, d := range e.Deps {
		if d.Key == minecraftID {
			gameRange = d.Range
			continue
		}
		deps = append(deps, d.Key+"="+d.Range)
		if !versions.Satisfies(d.Range, d.Range) {
			t.Errorf("%s does not hold its own version", d.Range)
		}
	}
	if gameRange != "1.21.130" {
		t.Errorf("game = %q", gameRange)
	}
	if !slices.Equal(deps, []string{"github.com/LiteLDev/LeviLamina#client=1.9.3", "github.com/a/needed=1.4.0"}) {
		t.Errorf("deps %v", deps)
	}
	var srcs []string
	for _, a := range e.Assets {
		srcStr := ""
		if a.Src != nil {
			srcStr = *a.Src
		}
		srcs = append(srcs, a.Type+":"+srcStr)
	}
	if !slices.Equal(srcs, []string{"mcmod:content/mcmod/Raw.mcmod", "mcpack:content/mcpack/mine.mcpack",
		"mcworld:content/mcworld/My {{World}}.mcworld", "self:"}) {
		t.Errorf("assets %v", srcs)
	}
	// lip's layout: configuration under config/mcmod/ placed into mods/.
	var places []string
	for _, pl := range e.Assets[len(e.Assets)-1].Place {
		places = append(places, pl.Src+"->"+pl.Dest)
	}
	if !slices.Equal(places, []string{"config/mcmod/->mods/", "files/->"}) {
		t.Errorf("places %v", places)
	}
	if !slices.Equal(e.Preserve, []string{"mods/Local/config/config.json"}) {
		t.Errorf("preserve %v", e.Preserve)
	}
}

func TestInvalidMeta(t *testing.T) {
	plan, _ := BuildPlan(fixture(t))
	if _, err := plan.Manifest(nil, Meta{ID: "not a module", Version: "1.0.0"}, "win-x64"); err == nil {
		t.Error("accepted an id that is not a module path")
	}
}

func TestModConfigFiles(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"config/a.json", "config/b/c.TOML", "config/d.yaml", "config.json", "config.toml",
		"data/config.json", "money.json"} {
		write(t, root, f, "{}")
	}
	if got := ModConfigFiles(root); !slices.Equal(got, []string{"config/a.json", "config/b/c.TOML", "config.json", "config.toml"}) {
		t.Errorf("%v", got)
	}
	for p, want := range map[string]bool{"mods/x/config/a.json": true, "mods/x/config.toml": true,
		"mods/x/data/config.json": false, "mods/x/money.json": false, "mods/config.json": false} {
		if IsConfigPath(p) != want {
			t.Errorf("IsConfigPath(%q) = %v", p, !want)
		}
	}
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
