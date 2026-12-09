package pkgmodel

import "testing"

func TestPlacementForm(t *testing.T) {
	for src, want := range map[string]PlacementForm{
		"":          PlacementDirectory,
		"a/":        PlacementDirectory,
		"a":         PlacementFile,
		"a/b.dll":   PlacementFile,
		"*.dll":     PlacementGlob,
		"a?/":       PlacementGlob,
		"[ab]/c":    PlacementGlob,
		"a/**/b":    PlacementGlob,
		"dir.v1/x/": PlacementDirectory,
	} {
		if got := (Placement{Src: src}).Form(); got != want {
			t.Errorf("Form(%q) = %v, want %v", src, got, want)
		}
	}
}

func TestSelectEntry(t *testing.T) {
	d := &Document{Variants: []VariantEntries{
		{Name: "", Entries: []Entry{
			{Side: SideServer, Platform: "win-x64"},
			{Side: SideClient, Platform: "win-x64", Assets: []Asset{{Type: AssetZip}, {Type: AssetMcmod}}},
		}},
		{Name: "lua", Entries: []Entry{{Side: SideClient, Platform: "linux-x64"}}},
	}}
	e := d.SelectEntry("", SideClient, "win-x64")
	if e == nil || e.Side != SideClient || e.McmodAsset() != 1 {
		t.Errorf("SelectEntry = %+v", e)
	}
	if d.SelectEntry("lua", SideClient, "win-x64") != nil || d.SelectEntry("x", SideClient, "win-x64") != nil {
		t.Error("SelectEntry matched a wrong entry")
	}
	if (&Entry{}).McmodAsset() != -1 {
		t.Error("McmodAsset of no assets")
	}
	if _, ok := d.EntriesOf("lua"); !ok {
		t.Error("EntriesOf(lua)")
	}
}

func TestExpandBare(t *testing.T) {
	for in, want := range map[string]string{
		"bds":                            "github.com/LiteLDev/bds",
		"minecraft":                      "github.com/LiteLDev/minecraft",
		"LeviLamina#client":              "github.com/LiteLDev/LeviLamina#client",
		"github.com/LiteLDev/LeviLamina": "github.com/LiteLDev/LeviLamina",
		"example.com/x":                  "example.com/x",
		"@modpack":                       "@modpack",
		"":                               "",
	} {
		if got := ExpandBare(in); got != want {
			t.Errorf("ExpandBare(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGameDependencies(t *testing.T) {
	for key, want := range map[string]bool{
		MinecraftID: true, BDSID: true, "github.com/liteldev/BDS": true,
		"github.com/LiteLDev/bds#x": false, "github.com/LiteLDev/LeviLamina": false,
	} {
		if IsGameDependency(key) != want {
			t.Errorf("IsGameDependency(%q) != %v", key, want)
		}
	}
}

func TestContentPackageIDs(t *testing.T) {
	id := ContentPackageID(AssetMcpack, "0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61")
	if id != "levimc.internal/mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61" || ContentType(id) != AssetMcpack {
		t.Fatalf("%q %q", id, ContentType(id))
	}
	for in, want := range map[string]string{
		id:                                 "mcpack/0d6f8c2a-91b4-4c5e-a1f0-3b2c9d8e7f61",
		"LEVIMC.internal/mcmod/Foo#client": "mcmod/Foo#client",
		"github.com/LiteLDev/LeviLamina":   "github.com/LiteLDev/LeviLamina",
		"levimc.internals/x":               "levimc.internals/x",
	} {
		if got := DisplayID(in); got != want {
			t.Errorf("DisplayID(%q) = %q, want %q", in, got, want)
		}
	}
	if ContentType("levimc.internal/other/x") != "" || ContentType("github.com/a/b") != "" ||
		ContentType("levimc.internal/mcworld/") != "" || !IsInternalID("levimc.internal/x") {
		t.Error("ContentType of other ids")
	}
}
