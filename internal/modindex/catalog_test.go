package modindex

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The catalogue logic against the shared fixture's index (111 mods). The
// expected values are the site's (levimc.org mods/src/lib/{catalog-query,
// search}.ts) on these bytes, and the frontend's modCatalog.test.mjs
// checks the same ones.

func packageIDs(list []*Package) []string {
	out := []string{}
	for _, p := range list {
		out = append(out, p.Identifier)
	}
	return out
}

func TestSharedCatalogOptions(t *testing.T) {
	pkgs := sharedCatalog(t)
	if len(pkgs) != 111 {
		t.Fatalf("mods = %d", len(pkgs))
	}
	o := Options(pkgs)
	if got := o.Tags[:20]; !reflect.DeepEqual(got, []string{
		"adventure", "decoration", "economy", "food", "game-mechanics", "library", "management", "optimization",
		"storage", "technology", "transportation", "utility", "worldgen", "gmlib", "lse", "pland", "backpack",
		"building", "camera-editor", "carry",
	}) {
		t.Fatalf("tags = %q", got)
	}
	if contains(o.Tags, "magic") {
		t.Fatal("a featured tag no mod has is not offered")
	}
	if !reflect.DeepEqual(o.License, []LicenseOption{
		{LicensePermissive, []string{"MIT", "CC0-1.0", "Apache-2.0", "BSD-3-Clause", "Unlicense"}},
		{LicenseWeakCopyleft, []string{"LGPL-3.0"}},
		{LicenseCopyleft, []string{"GPL-3.0", "AGPL-3.0"}},
		{LicenseNone, nil},
	}) {
		t.Fatalf("license = %+v", o.License)
	}
	if got := o.Deps[:3]; !reflect.DeepEqual(got, []string{"github.com/LiteLDev/LeviLamina",
		"github.com/GroupMountain/GMLIB-Release", "github.com/GroupMountain/ModAPI-Release"}) {
		t.Fatalf("deps = %q", got)
	}
	if got := o.Authors[:3]; !reflect.DeepEqual(got, []string{"MiracleForest", "GroupMountain", "LiteLDev"}) {
		t.Fatalf("authors = %q", got)
	}
	if len(o.GameVersions) != 26 || !reflect.DeepEqual(o.GameVersions[:3], []string{"1.26.60", "1.26.51", "1.26.40"}) {
		t.Fatalf("game versions = %q", o.GameVersions)
	}
}

func TestSharedCatalogCounts(t *testing.T) {
	r := Run(sharedCatalog(t), Query{})
	if len(r.Matched) != 111 {
		t.Fatalf("matched = %d", len(r.Matched))
	}
	if got := packageIDs(r.Matched[:3]); !reflect.DeepEqual(got, []string{"github.com/LiteLDev/Arke",
		"github.com/LiteLDev/LegacyScriptEngine", "github.com/IceBlcokMC/PLand"}) {
		t.Fatalf("relevance without a search = %q, want the index order", got)
	}
	// visual and protocol count as utility, anticheat as management, teleport as transportation
	want := map[string]int{"adventure": 1, "decoration": 1, "economy": 2, "food": 1, "game-mechanics": 6, "library": 8,
		"management": 3, "optimization": 2, "storage": 1, "technology": 2, "transportation": 2, "utility": 15, "worldgen": 2,
		"visual": 0, "teleport": 0, "anticheat": 0, "protocol": 0, "gmlib": 6, "lse": 5, "pland": 2}
	for k, n := range want {
		if r.Counts.Tags[k] != n {
			t.Errorf("tags[%s] = %d, want %d", k, r.Counts.Tags[k], n)
		}
	}
	if !reflect.DeepEqual(r.Counts.License, map[string]int{
		"permissive": 38, "weak-copyleft": 20, "copyleft": 41, "other": 0, "none": 12,
		"MIT": 19, "CC0-1.0": 12, "Apache-2.0": 5, "BSD-3-Clause": 1, "Unlicense": 1, "LGPL-3.0": 20, "GPL-3.0": 31, "AGPL-3.0": 10,
	}) {
		t.Fatalf("license counts = %v", r.Counts.License)
	}
}

func TestSharedCatalogFilters(t *testing.T) {
	pkgs := sharedCatalog(t)
	run := func(q Query) []string { return packageIDs(Run(pkgs, q).Matched) }
	if got := run(Query{Tags: Facet{Inc: []string{"economy"}}}); !reflect.DeepEqual(got,
		[]string{"github.com/LiteLDev/LegacyMoney", "github.com/carefly/RLXMoney"}) {
		t.Fatalf("economy = %q", got)
	}
	if n := len(run(Query{Tags: Facet{Exc: []string{"library"}}})); n != 103 {
		t.Fatalf("-library = %d", n)
	}
	for q, n := range map[string]int{"permissive": 38, "GPL-3.0": 31, "none": 12} {
		if got := len(run(Query{License: []string{q}})); got != n {
			t.Errorf("license %s = %d, want %d", q, got, n)
		}
	}
	if n := len(run(Query{License: []string{"permissive", "LGPL-3.0"}})); n != 58 {
		t.Fatalf("license values are OR: %d", n)
	}
	if got := run(Query{Deps: []string{"github.com/liteldev/legacyscriptengine"}}); !reflect.DeepEqual(got,
		[]string{"github.com/copper-lamp/LitematicaBE", "github.com/superx101/CALL"}) {
		t.Fatalf("dep LSE = %q", got)
	}
	if n := len(run(Query{Authors: []string{"liteldev"}})); n != 7 {
		t.Fatalf("author = %d", n)
	}
	if n := len(run(Query{GameVersions: []string{"1.21.80"}})); n != 26 {
		t.Fatalf("game version = %d", n)
	}
	// The launcher's side and platform: the client on Windows x64.
	client := 0
	for _, p := range pkgs {
		if contains(p.Side, TargetSide) && contains(p.Platform, "win-x64") {
			client++
		}
	}
	if client != 62 {
		t.Fatalf("client win-x64 = %d", client)
	}
}

func TestSharedCatalogSearch(t *testing.T) {
	pkgs := sharedCatalog(t)
	run := func(text string) []string { return packageIDs(Run(pkgs, Query{Text: text}).Matched) }
	if got := run("land"); !reflect.DeepEqual(got, []string{"github.com/IceBlcokMC/PLand",
		"github.com/IceBlcokMC/PLand-LegacyRemoteCallApi", "github.com/lwenk/PlandProjectileFix"}) {
		t.Fatalf("land = %q", got)
	}
	if got := SearchCatalog(pkgs, "land"); !reflect.DeepEqual(got, map[string]int{"github.com/IceBlcokMC/PLand": 14,
		"github.com/IceBlcokMC/PLand-LegacyRemoteCallApi": 8, "github.com/lwenk/PlandProjectileFix": 5}) {
		t.Fatalf("land scores = %v", got)
	}
	if got := run("领地"); !reflect.DeepEqual(got, []string{"github.com/IceBlcokMC/PLand"}) {
		t.Fatalf("领地 = %q", got)
	}
	teleport := []string{"github.com/engsr6982/TeleportSystem", "github.com/MiracleForest/Bedstones"}
	if got := run("teleport"); !reflect.DeepEqual(got, teleport) {
		t.Fatalf("teleport = %q", got)
	}
	if got := run("交通运输"); !reflect.DeepEqual(got, teleport) {
		t.Fatalf("交通运输 = %q (featured labels in every language)", got)
	}
	if got := run("lse waila"); !reflect.DeepEqual(got, []string{"github.com/zimuya4153/LSE_Waila"}) {
		t.Fatalf("every word is required: %q", got)
	}
	if SearchCatalog(pkgs, "  ") != nil {
		t.Fatal("an empty search scores nothing")
	}
}

func TestSharedCatalogSorts(t *testing.T) {
	pkgs := sharedCatalog(t)
	first := func(sort string) []string { return packageIDs(Run(pkgs, Query{Sort: sort}).Matched[:3]) }
	for sort, want := range map[string][]string{
		SortPopularity: {"github.com/LiteLDev/LegacyScriptEngine", "github.com/GroupMountain/GMLIB-Release", "github.com/LiteLDev/LeviOptimize"},
		SortUpdated:    {"github.com/Ieckseyr/HologramLib", "github.com/neverforward/Insight", "github.com/MRUIAW/UtilityRenderDistanceExpansion"},
		SortNewest:     {"github.com/LiteLDev/Arke", "github.com/ch1-k-mc/BetterF3-Bedrock", "github.com/MRUIAW/UtilityRenderDistanceExpansion"},
	} {
		if got := first(sort); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %q, want %q", sort, got, want)
		}
	}
}

func TestTagsAndLicenses(t *testing.T) {
	if NormalizeTag(" Category:Utility ") != "utility" {
		t.Fatal("NormalizeTag")
	}
	if got := VisibleTags([]string{"platform:levilamina", "type:mod", "LeviLamina", "client", "Shader", "shader", "lse", "pland:library"}); !reflect.DeepEqual(got, []string{"shader", "lse", "pland:library"}) {
		t.Fatalf("visible = %q", got)
	}
	if TagKey("money") != "economy" || TagKey("pland:library") != "library" || TagKey("type:mod") != "" {
		t.Fatal("TagKey")
	}
	if got := TagFacet([]string{"tp", "-teleport", "money", "mod"}); !reflect.DeepEqual(got, Facet{Inc: []string{"economy"}, Exc: []string{"transportation"}}) {
		t.Fatalf("TagFacet = %+v", got)
	}
	f := FeaturedTagsOf([]string{"tp", "waystones", "money", "custom"})
	if len(f) != 2 || f[0].Tag.ID != "economy" || f[1].Tag.ID != "transportation" || !reflect.DeepEqual(f[1].Raw, []string{"tp", "waystones"}) {
		t.Fatalf("featured = %+v", f)
	}
	if got := PlainTagsOf([]string{"tp", "custom", "type:mod"}); !reflect.DeepEqual(got, []string{"custom"}) {
		t.Fatalf("plain = %q", got)
	}
	for spdx, fam := range map[string]string{"mit": LicensePermissive, "BSD-2-Clause": LicensePermissive, "LGPL-2.1": LicenseWeakCopyleft,
		"AGPL-3.0": LicenseCopyleft, "NOASSERTION": LicenseOther, "": LicenseNone} {
		if got := LicenseFamily(spdx); got != fam {
			t.Errorf("LicenseFamily(%q) = %s, want %s", spdx, got, fam)
		}
	}
	if LicenseOf("github.com/Copper-Lamp/BSChat", "NOASSERTION") != "AGPL-3.0" || LicenseOf("github.com/Ieckseyr/HologramLib", "") != "MIT" {
		t.Fatal("license overrides")
	}
	for in, want := range map[string]string{"1.21.50.07": "1.21.50", "1.26.051.1": "1.26.51", "latest": "latest"} {
		if got := CatalogGameVersion(in); got != want {
			t.Errorf("CatalogGameVersion(%q) = %q", in, got)
		}
	}
	games := []string{"1.26.60", "1.26.51", "1.21.132"}
	for in, want := range map[string]string{"latest": "1.26.60", "1.26.51": "1.26.51", "1.26.51.01": "1.26.51", "1.26": "1.26.60", "1.21": "1.21.132"} {
		if got, ok := ResolveGameVersion(games, in); !ok || got != want {
			t.Errorf("ResolveGameVersion(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := ResolveGameVersion(games, "1.20"); ok {
		t.Error("ResolveGameVersion(1.20) matched")
	}
}

func TestCategoryFilter(t *testing.T) {
	detail := func(id, latest string, versions string) *Detail {
		var d Detail
		doc := `{"id":"` + id + `","name":"` + id + `","side":["client"],"platform":["win-x64"],` + latest + `"versions":[` + versions + `]}`
		if err := json.Unmarshal([]byte(doc), &d); err != nil {
			t.Fatal(err)
		}
		return &d
	}
	entry := func(version, deps string) string {
		return `{"version":"` + version + `","variants":{"":[{"side":"client","platform":"win-x64","deps":{` + deps + `}}]}}`
	}
	pack := detail("github.com/a/pack", "", entry("2.0.0", `"@modpack":"*"`)+","+entry("1.0.0", ""))
	// A modpack before, a mod now: the latest version decides.
	former := detail("github.com/a/former", "", entry("2.0.0", "")+","+entry("1.0.0", `"@modpack":"*"`))
	// "latest" names the version the category is of.
	named := detail("github.com/a/named", `"latest":{"variant":"","version":"1.0.0"},`, entry("2.0.0-rc.1", "")+","+entry("1.0.0", `"@modpack":"*"`))
	mod := detail("github.com/a/mod", "", entry("1.0.0", `"github.com/a/b":"^1.0.0"`))
	idx := Build([]*Detail{pack, former, named, mod})
	if len(idx.Packages) != 4 {
		t.Fatalf("packages = %d", len(idx.Packages))
	}
	cats := []string{}
	for _, p := range idx.Packages {
		cats = append(cats, CategoryOf(p))
	}
	if !reflect.DeepEqual(cats, []string{"modpack", "mod", "modpack", "mod"}) {
		t.Fatalf("categories = %q", cats)
	}
	if o := Options(idx.Packages); !reflect.DeepEqual(o.Category, []string{"mod", "modpack", "addon", "world"}) {
		t.Fatalf("category options = %q", o.Category)
	}
	for _, tc := range []struct {
		category []string
		want     []string
	}{
		{nil, []string{"github.com/a/pack", "github.com/a/former", "github.com/a/named", "github.com/a/mod"}},
		{[]string{"modpack"}, []string{"github.com/a/pack", "github.com/a/named"}},
		{[]string{"mod"}, []string{"github.com/a/former", "github.com/a/mod"}},
		{[]string{"mod", "modpack"}, []string{"github.com/a/pack", "github.com/a/former", "github.com/a/named", "github.com/a/mod"}},
	} {
		r := Run(idx.Packages, Query{Category: tc.category})
		if got := packageIDs(r.Matched); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("category %q = %q, want %q", tc.category, got, tc.want)
		}
		// An OR group: each option counted as if it were the only one.
		if !reflect.DeepEqual(r.Counts.Category, map[string]int{"mod": 2, "modpack": 2, "addon": 0, "world": 0}) {
			t.Errorf("category %q counts = %v", tc.category, r.Counts.Category)
		}
	}
	// Other filters narrow the category counts.
	r := Run(idx.Packages, Query{Category: []string{"modpack"}, Deps: []string{"github.com/a/b"}})
	if len(r.Matched) != 0 || !reflect.DeepEqual(r.Counts.Category, map[string]int{"mod": 1, "modpack": 0, "addon": 0, "world": 0}) {
		t.Fatalf("with a dependency = %q %v", packageIDs(r.Matched), r.Counts.Category)
	}
	known, unknown := CategoryValues([]string{"MODPACK", " mod ", "modpack", "plugin"})
	if !reflect.DeepEqual(known, []string{"mod", "modpack"}) || !reflect.DeepEqual(unknown, []string{"plugin"}) {
		t.Fatalf("CategoryValues = %q %q", known, unknown)
	}
	if known, _ := CategoryValues([]string{"World", "addon"}); !reflect.DeepEqual(known, []string{"addon", "world"}) {
		t.Fatalf("CategoryValues(addon, world) = %q", known)
	}
}

func TestCategoryKinds(t *testing.T) {
	detail := func(id, kinds, deps string) *Detail {
		var d Detail
		doc := `{"id":"` + id + `","name":"` + id + `","side":["client"],"platform":["win-x64"],` + kinds +
			`"versions":[{"version":"1.0.0","variants":{"":[{"side":"client","platform":"win-x64","deps":{` + deps + `}}]}}]}`
		if err := json.Unmarshal([]byte(doc), &d); err != nil {
			t.Fatal(err)
		}
		return &d
	}
	idx := Build([]*Detail{
		detail("github.com/a/mod", `"kinds":["mod"],`, ""),
		detail("github.com/a/both", `"kinds":["addon","mod"],`, ""),
		detail("github.com/a/addon", `"kinds":["addon"],`, ""),
		detail("github.com/a/world", `"kinds":["world","skin"],`, ""),
		// a modpack is only a modpack; without kinds, the modpack flag decides
		detail("github.com/a/odd", `"kinds":["mod","modpack"],`, ""),
		detail("github.com/a/old", "", `"@modpack":"*"`),
		detail("github.com/a/none", `"kinds":[],`, ""),
	})
	got := [][]string{}
	for _, p := range idx.Packages {
		got = append(got, CategoriesOf(p))
	}
	want := [][]string{{"mod"}, {"mod", "addon"}, {"addon"}, {"world"}, {"modpack"}, {"modpack"}, {"mod"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kinds = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		category []string
		want     []string
	}{
		{[]string{"addon"}, []string{"github.com/a/both", "github.com/a/addon"}},
		{[]string{"mod"}, []string{"github.com/a/mod", "github.com/a/both", "github.com/a/none"}},
		{[]string{"world", "modpack"}, []string{"github.com/a/world", "github.com/a/odd", "github.com/a/old"}},
	} {
		r := Run(idx.Packages, Query{Category: tc.category})
		if got := packageIDs(r.Matched); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("category %q = %q, want %q", tc.category, got, tc.want)
		}
		if !reflect.DeepEqual(r.Counts.Category, map[string]int{"mod": 3, "modpack": 2, "addon": 2, "world": 1}) {
			t.Errorf("category %q counts = %v", tc.category, r.Counts.Category)
		}
	}
}
