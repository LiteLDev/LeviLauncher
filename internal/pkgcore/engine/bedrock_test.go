package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
)

// End-to-end tests of the assets of the types "mcpack", "mcaddon" and
// "mcworld", and of activating packs (the workspace protocol,
// "Bedrock content").

const (
	bpID       = "11111111-1111-1111-1111-111111111111"
	rpID       = "22222222-2222-2222-2222-222222222222"
	mixedID    = "33333333-3333-3333-3333-333333333333"
	bedrockPkg = "example.com/pkg"
)

func packManifest(uuid string, types ...string) string {
	var modules []string
	for _, t := range types {
		modules = append(modules, fmt.Sprintf(`{ "type": %q }`, t))
	}
	return fmt.Sprintf(`{
  // A comment, as Bedrock allows.
  "format_version": 2,
  "header": { "name": "pack", "uuid": %q, "version": [1, 0, 0] },
  "modules": [ %s ],
}`, uuid, strings.Join(modules, ", "))
}

func packZip(folder, uuid string, types ...string) []byte {
	return zipOf(folder+"manifest.json", packManifest(uuid, types...),
		folder+"pack_icon.png", "icon of "+uuid)
}

type bedrockAsset struct {
	typ, url string
	content  []byte
}

func (h *harness) addBedrockPackage(assets ...bedrockAsset) {
	var list []string
	for _, a := range assets {
		h.addDownload(a.url, a.content)
		list = append(list, fmt.Sprintf(`{ "type": %q, "urls": [ %q ] }`, a.typ, a.url))
	}
	h.addZip("pkg.zip", "lip.toml", pkgJSON(bedrockPkg, "1.0.0", `"assets": [ `+strings.Join(list, ", ")+` ]`))
}

func (h *harness) packIDs(rel string) []string {
	h.t.Helper()
	var list []map[string]any
	if err := json.Unmarshal([]byte(h.read(rel)), &list); err != nil {
		h.t.Fatalf("%s: %v", rel, err)
	}
	ids := []string{}
	for _, m := range list {
		ids = append(ids, m["pack_id"].(string))
	}
	return ids
}

func assertIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
		t.Errorf("pack ids %v, want %v", got, want)
	}
}

func TestBedrockMcpackPlacesByModuleTypeAndActivatesInLevelWorld(t *testing.T) {
	h := newHarness(t)
	h.addFile("server.properties", "server-name=x\nlevel-name= My World \n")
	h.addBedrockPackage(
		bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("BP/", bpID, "data", "script")},
		bedrockAsset{"mcpack", "https://example.com/rp.mcpack", packZip("", rpID, "resources")})
	h.must(h.install("pkg.zip"))

	if got := h.read("behavior_packs/" + bpID + "/pack_icon.png"); got != "icon of "+bpID {
		t.Errorf("behavior pack icon %q", got)
	}
	if !h.exists("resource_packs/"+rpID+"/manifest.json") || h.exists("resource_packs/"+bpID+"/manifest.json") {
		t.Error("packs are not where their modules say")
	}
	assertIDs(t, h.packIDs("worlds/My World/world_behavior_packs.json"), bpID)
	assertIDs(t, h.packIDs("worlds/My World/world_resource_packs.json"), rpID)
	if !strings.Contains(h.read("worlds/My World/world_behavior_packs.json"), `"version": [`) {
		t.Errorf("version not written: %s", h.read("worlds/My World/world_behavior_packs.json"))
	}
	files := h.lock().Packages[0].Files
	if !slices.Contains(files, "behavior_packs/"+bpID+"/manifest.json") {
		t.Errorf("files %v", files)
	}
	for _, f := range files {
		if strings.HasPrefix(f, "worlds/") {
			t.Errorf("a world file is owned: %s", f)
		}
	}
}

func TestBedrockMixedPackAndDefaultLevelName(t *testing.T) {
	h := newHarness(t)
	h.addBedrockPackage(bedrockAsset{"mcpack", "https://example.com/m.mcpack",
		packZip("", mixedID, "resources", "data")})
	h.must(h.install("pkg.zip"))
	if !h.exists("behavior_packs/"+mixedID+"/manifest.json") || !h.exists("resource_packs/"+mixedID+"/manifest.json") {
		t.Error("a mixed pack goes into both directories")
	}
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_behavior_packs.json"), mixedID)
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_resource_packs.json"), mixedID)
}

func TestBedrockSkinPackWritesNothingOnServer(t *testing.T) {
	h := newHarness(t)
	h.addBedrockPackage(bedrockAsset{"mcpack", "https://example.com/s.mcpack", packZip("", bpID, "skin_pack")})
	h.must(h.install("pkg.zip"))
	if h.exists("behavior_packs") || h.exists("worlds") {
		t.Error("a skin pack wrote files")
	}
}

func TestBedrockMcaddonNestedAndDirectoryPacks(t *testing.T) {
	h := newHarness(t)
	addon := zipOf(
		"Addon_BP.mcpack", string(packZip("", bpID, "data")),
		"Addon_RP/manifest.json", packManifest(rpID, "resources"),
		"Addon_RP/sub/manifest.json", "{}")
	h.addBedrockPackage(bedrockAsset{"mcaddon", "https://example.com/a.mcaddon", addon})
	h.must(h.install("pkg.zip"))
	for _, rel := range []string{"behavior_packs/" + bpID + "/pack_icon.png",
		"resource_packs/" + rpID + "/manifest.json", "resource_packs/" + rpID + "/sub/manifest.json"} {
		if !h.exists(rel) {
			t.Errorf("%s is missing", rel)
		}
	}
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_behavior_packs.json"), bpID)
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_resource_packs.json"), rpID)
}

func TestBedrockInvalidContentFailsAndChangesNothing(t *testing.T) {
	for name, asset := range map[string]bedrockAsset{
		"mcaddon without pack": {"mcaddon", "https://example.com/a.mcaddon", zipOf("x.txt", "x")},
		"mcpack without uuid": {"mcpack", "https://example.com/p.mcpack",
			zipOf("manifest.json", `{ "header": { "uuid": "x", "version": [1, 0, 0] } }`)},
		"mcworld without level.dat": {"mcworld", "https://example.com/w.mcworld", zipOf("db/x", "x")},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.addBedrockPackage(asset)
			before := h.snapshot()
			if err := h.install("pkg.zip"); err == nil {
				t.Fatal("installed")
			}
			if after := h.snapshot(); !reflect.DeepEqual(before, after) {
				t.Errorf("changed:\n%v\n%v", before, after)
			}
		})
	}
}

func TestBedrockMcworldAndPackActivateInBoth(t *testing.T) {
	h := newHarness(t)
	world := zipOf(
		"Castle/level.dat", "level",
		"Castle/levelname.txt", "Castle: Siege\nsecond line",
		"Castle/db/CURRENT", "db",
		"Castle/world_behavior_packs.json", `[ { "pack_id": "own", "version": [0, 1, 0] } ]`)
	h.addBedrockPackage(
		bedrockAsset{"mcworld", "https://example.com/castle.mcworld", world},
		bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("", bpID, "data")})
	h.must(h.install("pkg.zip"))
	if got := h.read("worlds/Castle_ Siege/db/CURRENT"); got != "db" {
		t.Errorf("world file %q", got)
	}
	assertIDs(t, h.packIDs("worlds/Castle_ Siege/world_behavior_packs.json"), "own", bpID)
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_behavior_packs.json"), bpID)
}

func TestBedrockExistingWorldIsKept(t *testing.T) {
	h := newHarness(t)
	h.addFile("worlds/castle/level.dat", "played")
	h.addBedrockPackage(bedrockAsset{"mcworld", "https://example.com/dl/castle.mcworld?x=1",
		zipOf("level.dat", "new", "db/x", "x")})
	h.must(h.install("pkg.zip"))
	if got := h.read("worlds/castle/level.dat"); got != "played" || h.exists("worlds/castle/db/x") {
		t.Errorf("the existing world changed: %q", got)
	}
}

func TestBedrockUninstallKeepsWorldAndDeactivatesPacks(t *testing.T) {
	h := newHarness(t)
	h.addFile("worlds/Bedrock level/world_behavior_packs.json", `[ { "pack_id": "other", "version": [1, 2, 3] } ]`)
	h.addBedrockPackage(
		bedrockAsset{"mcworld", "https://example.com/castle.mcworld", zipOf("level.dat", "l", "levelname.txt", "Castle")},
		bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("", bpID, "data")},
		bedrockAsset{"mcpack", "https://example.com/rp.mcpack", packZip("", rpID, "resources")})
	h.must(h.install("pkg.zip"))
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_behavior_packs.json"), "other", bpID)
	// The state file says which world came from the package; a new process
	// reads it back.
	h.restart()
	installed, err := h.e.Packages(context.Background())
	if err != nil || len(installed) != 1 || !reflect.DeepEqual(installed[0].Worlds, []string{"worlds/Castle"}) {
		t.Fatalf("installed %+v, %v; want the world worlds/Castle", installed, err)
	}

	h.must(h.uninstall(bedrockPkg))
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_behavior_packs.json"), "other")
	assertIDs(t, h.packIDs("worlds/Bedrock level/world_resource_packs.json"))
	if h.exists("behavior_packs/"+bpID+"/manifest.json") || !h.exists("worlds/Castle/level.dat") {
		t.Error("uninstalling deletes the packs and keeps the world")
	}
}

func TestBedrockListedPackGetsNewVersion(t *testing.T) {
	h := newHarness(t)
	h.addFile("worlds/Bedrock level/world_behavior_packs.json",
		`[ { "pack_id": "`+strings.ToUpper(bpID)+`", "version": [0, 9, 0] } ]`)
	h.addBedrockPackage(bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("", bpID, "data")})
	h.must(h.install("pkg.zip"))
	var list []map[string]any
	if err := json.Unmarshal([]byte(h.read("worlds/Bedrock level/world_behavior_packs.json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || fmt.Sprint(list[0]["version"]) != "[1 0 0]" {
		t.Errorf("list %v", list)
	}
}

func TestBedrockPackListNotAnArrayIsUndone(t *testing.T) {
	h := newHarness(t)
	h.addFile("worlds/Bedrock level/world_behavior_packs.json", `{ "not": "a list" }`)
	h.addBedrockPackage(bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("", bpID, "data")})
	before := h.snapshot()
	err := h.install("pkg.zip")
	if err == nil || !strings.Contains(err.Error(), "not a JSON array") {
		t.Fatalf("err %v", err)
	}
	if after := h.snapshot(); !reflect.DeepEqual(before, after) {
		t.Errorf("changed:\n%v\n%v", before, after)
	}
}

func TestBedrockClientLayout(t *testing.T) {
	h := newHarness(t)
	const com = "Minecraft Bedrock/Users/Shared/games/com.mojang"
	const player = "Minecraft Bedrock/Users/123/games/com.mojang/minecraftWorlds"
	h.addFile(player+"/abc/level.dat", "mine")
	h.e.inst.Layout = &install.BedrockLayout{
		BehaviorPacks: com + "/behavior_packs",
		ResourcePacks: com + "/resource_packs",
		SkinPacks:     com + "/skin_packs",
		Worlds:        player,
		TargetWorlds: func(string) ([]string, error) {
			return []string{player + "/abc"}, nil
		},
	}
	h.addBedrockPackage(
		bedrockAsset{"mcpack", "https://example.com/bp.mcpack", packZip("", bpID, "data")},
		bedrockAsset{"mcpack", "https://example.com/s.mcpack", packZip("", mixedID, "skin_pack")},
		bedrockAsset{"mcworld", "https://example.com/castle.mcworld", zipOf("level.dat", "l", "levelname.txt", "Castle")})
	h.must(h.install("pkg.zip"))
	if !h.exists(com+"/behavior_packs/"+bpID+"/manifest.json") || !h.exists(com+"/skin_packs/"+mixedID+"/manifest.json") {
		t.Error("packs are not in the client layout")
	}
	if h.exists("worlds") || h.exists("behavior_packs") {
		t.Error("the server layout was used")
	}
	assertIDs(t, h.packIDs(player+"/abc/world_behavior_packs.json"), bpID)
	assertIDs(t, h.packIDs(player+"/Castle/world_behavior_packs.json"), bpID)
}
