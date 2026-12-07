package engine

import (
	"strings"
	"testing"
)

// Assets of the types "mcmod", "mcpack", "mcaddon" and "mcworld" whose
// content is a file of the archive of the package itself (lip.toml(5),
// "Assets": src).

func TestEmbeddedBedrockAssetsInstallFromTheArchive(t *testing.T) {
	h := newHarness(t)
	world := zipOf("level.dat", "level", "levelname.txt", "Castle", "db/CURRENT", "db")
	addon := zipOf("Addon_RP.mcpack", string(packZip("", rpID, "resources")))
	h.addZip("pack.zip",
		"lip.toml", pkgJSON(bedrockPkg, "1.0.0", `"assets": [
			{ "type": "mcworld", "src": "content/worlds/castle.mcworld" },
			{ "type": "mcpack", "src": "content/packs/bp.mcpack" },
			{ "type": "mcaddon", "src": "content/addon.mcaddon" } ]`),
		"content/worlds/castle.mcworld", string(world),
		"content/packs/bp.mcpack", string(packZip("BP/", bpID, "data")),
		"content/addon.mcaddon", string(addon))
	h.must(h.install("pack.zip"))

	if got := h.read("worlds/Castle/db/CURRENT"); got != "db" {
		t.Errorf("world file %q", got)
	}
	if !h.exists("behavior_packs/"+bpID+"/manifest.json") || !h.exists("resource_packs/"+rpID+"/manifest.json") {
		t.Error("the embedded packs were not installed")
	}
	for _, rel := range []string{"content/worlds/castle.mcworld", "content/packs/bp.mcpack"} {
		if h.exists(rel) {
			t.Errorf("%s was written as a file of the package", rel)
		}
	}
}

func TestEmbeddedWorldIsNamedAfterItsFile(t *testing.T) {
	h := newHarness(t)
	h.addZip("pack.zip",
		"lip.toml", pkgJSON(bedrockPkg, "1.0.0", `"assets": [ { "type": "mcworld", "src": "w/Sky Island.mcworld" } ]`),
		"w/Sky Island.mcworld", string(zipOf("level.dat", "x")))
	h.must(h.install("pack.zip"))
	if !h.exists("worlds/Sky Island/level.dat") {
		t.Error("the world is not named after its file")
	}
}

func TestEmbeddedAssetMissingFailsAndChangesNothing(t *testing.T) {
	h := newHarness(t)
	h.addZip("pack.zip",
		"lip.toml", pkgJSON(bedrockPkg, "1.0.0", `"assets": [ { "type": "mcpack", "src": "missing.mcpack" } ]`))
	before := h.snapshot()
	err := h.install("pack.zip")
	if err == nil || !strings.Contains(err.Error(), "missing.mcpack") {
		t.Fatalf("err = %v", err)
	}
	if after := h.snapshot(); len(before) != len(after) {
		t.Error("the workspace changed")
	}
}

func TestEmbeddedAssetOfABarePackageFileFails(t *testing.T) {
	h := newHarness(t)
	h.addFile("pack.toml", pkgJSON(bedrockPkg, "1.0.0", `"assets": [ { "type": "mcpack", "src": "p.mcpack" } ]`))
	if err := h.install("./pack.toml"); err == nil {
		t.Fatal("installed an embedded asset of a package file alone")
	}
}
