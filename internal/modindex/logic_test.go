package modindex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/types"
)

func ids(pkgs []*Package) []string {
	out := []string{}
	for _, p := range pkgs {
		out = append(out, p.Name)
	}
	return out
}

func TestSearch(t *testing.T) {
	idx := fixtureIndex(t)
	db := fixtureDB()
	// CrashLogger is hidden; relevance without a search is the index order.
	got := ids(Search(idx.Packages, Query{}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney", "LHolo", "LegacyScriptEngine"}) {
		t.Fatalf("all = %v", got)
	}
	for _, p := range idx.Packages {
		p.Percentile = map[string]float64{"LegacyScriptEngine": 0, "LegacyMoney": 0.25, "LHolo": 0.5}[p.Name]
	}
	got = ids(Search(idx.Packages, Query{Sort: SortPopularity}))
	if !reflect.DeepEqual(got, []string{"LegacyScriptEngine", "LegacyMoney", "LHolo"}) {
		t.Fatalf("popularity = %v", got)
	}
	// Game version: the catalogue's game versions, any of them.
	got = ids(Search(idx.Packages, Query{GameVersions: []string{"1.26.51"}}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney", "LHolo"}) {
		t.Fatalf("game 1.26.51 = %v", got)
	}
	// LeviLamina: the preferred variant must accept it.
	got = ids(Search(idx.Packages, Query{LoaderVersion: "v26.60.4", DB: db}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney", "LHolo"}) {
		t.Fatalf("loader 26.60.4 = %v", got)
	}
	// Without the database the LeviLamina filter is off.
	if n := len(Search(idx.Packages, Query{LoaderVersion: "26.60.4"})); n != 3 {
		t.Fatalf("no db: %d results", n)
	}
	got = ids(Search(idx.Packages, Query{Text: "ECONOMY"}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney"}) {
		t.Fatalf("keyword = %v", got)
	}
	got = ids(Search(idx.Packages, Query{Sort: SortUpdated}))
	if got[0] != "LHolo" {
		t.Fatalf("updated = %v", got)
	}
	got = ids(Search(idx.Packages, Query{Tags: TagFacet([]string{"money"})}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney"}) {
		t.Fatalf("tag money (economy) = %v", got)
	}
	got = ids(Search(idx.Packages, Query{Authors: []string{"liteldev"}}))
	if !reflect.DeepEqual(got, []string{"LegacyMoney", "LegacyScriptEngine"}) {
		t.Fatalf("author = %v", got)
	}
	got = ids(Search(idx.Packages, Query{License: []string{LicenseCopyleft}}))
	if !reflect.DeepEqual(got, []string{"LHolo"}) {
		t.Fatalf("license = %v", got)
	}
	if n := len(Search(idx.Packages, Query{Deps: []string{"GITHUB.COM/liteldev/levilamina"}})); n != 3 {
		t.Fatalf("deps: %d results", n)
	}
	// license= reads families in any case and SPDX ids as a mod spells them.
	known, unknown := LicenseValues([]string{"Permissive", "mit", "MIT", "WTFPL", "NONE"},
		FacetOptions{License: []LicenseOption{{Family: LicensePermissive, IDs: []string{"MIT"}}, {Family: LicenseNone}}})
	if !reflect.DeepEqual(known, []string{"permissive", "MIT", "none"}) || !reflect.DeepEqual(unknown, []string{"WTFPL"}) {
		t.Fatalf("license values = %v %v", known, unknown)
	}
	if !reflect.DeepEqual(Sorts, []string{"relevance", "popularity", "updated", "newest"}) {
		t.Fatalf("sorts = %v", Sorts)
	}
}

func TestMapperAndListing(t *testing.T) {
	idx := fixtureIndex(t)
	m := NewMapper(idx)
	mods := []types.ModInfo{
		{Name: "LegacyMoney", Version: "0.9.1", Folder: "LegacyMoney"},
		{Name: "LegacyScriptEngine-lua", Version: "0.9.0", Folder: "client_lua"},
		{Name: "LSE QuickJs", Version: "0.9.0", Folder: "legacy-script-engine-client_quickjs"},
		{Name: "MyTool", Version: "1.0.0", Folder: "MyTool"},
		{Name: "LeviLamina", Version: "26.60.4", Folder: "LeviLamina"},
	}
	mapped := m.Map(mods)
	if st := mapped["LegacyMoney"]; st.Source != SourceUnique || st.Mapping != MappingName || st.TargetVersion != "0.9.2" || !st.CanUpdate {
		t.Fatalf("LegacyMoney = %+v", st)
	}
	if st := mapped["client_lua"]; st.Source != SourceUnique || st.Mapping != MappingSelfVariant || st.MatchedAlias != "client_lua" || st.CanUpdate {
		t.Fatalf("client_lua (exact alias) = %+v", st)
	}
	if st := mapped["legacy-script-engine-client_quickjs"]; st.Source != SourceUnique || st.MatchedAlias != "client_quickjs" {
		t.Fatalf("quickjs (fuzzy alias) = %+v", st)
	}
	if st := mapped["MyTool"]; st.Source != SourceNone {
		t.Fatalf("MyTool = %+v", st)
	}
	if st := mapped["LeviLamina"]; st.Source != SourceLeviLamina {
		t.Fatalf("LeviLamina = %+v", st)
	}
	cands := Candidates(mapped)
	if !reflect.DeepEqual(cands, []string{"github.com/LiteLDev/LegacyMoney", "github.com/LiteLDev/LegacyScriptEngine"}) {
		t.Fatalf("candidates = %v", cands)
	}
	visible := mods[:4]
	states := map[string]InstallState{
		LookupKey("github.com/LiteLDev/LegacyMoney"): {Installed: true, Explicit: true, InstalledVersion: "0.9.1"},
		// LSE is not installed through the package manager: its folders stay local.
		LookupKey("github.com/LiteLDev/LegacyScriptEngine"): {},
	}
	enabled := map[string]bool{"LegacyMoney": true, "client_lua": true}
	l := BuildListing(visible, mapped, states, enabled)
	if len(l.Groups) != 1 || l.Groups[0].PackageName != "LegacyMoney" || !l.Groups[0].CanUpdate || !l.Groups[0].AllEnabled {
		t.Fatalf("groups = %+v", l.Groups)
	}
	var names []string
	for _, it := range l.Items {
		names = append(names, it.Mod.Name)
	}
	if !reflect.DeepEqual(names, []string{"LegacyScriptEngine-lua", "LSE QuickJs", "MyTool"}) {
		t.Fatalf("items = %v", names)
	}
	// A failed query keeps self-variant groups (as the window does).
	states[LookupKey("github.com/LiteLDev/LegacyScriptEngine")] = InstallState{Error: "ERR_PKG_QUERY_FAILED"}
	l = BuildListing(visible, mapped, states, enabled)
	if len(l.Groups) != 2 || l.Groups[1].AllEnabled || !l.Groups[1].AnyEnabled ||
		!reflect.DeepEqual(l.Groups[1].ChildLabels, []string{"client_lua", "client_quickjs"}) {
		t.Fatalf("groups with query error = %+v", l.Groups)
	}
	// Two packages with one name are ambiguous.
	dup := Build([]*Detail{detail(t, fixtureMoney), detail(t, `{"id":"github.com/Other/LegacyMoney","name":"LegacyMoney",
		"versions":[{"version":"1.0.0","variants":{"client":[{"side":"client","platform":"win-x64","deps":{}}]}}]}`)})
	if st := NewMapper(dup).Map(mods[:1])["LegacyMoney"]; st.Source != SourceAmbiguous {
		t.Fatalf("ambiguous = %+v", st)
	}
	// Update targets follow the instance's game (#320): on the newest game
	// the newest version, on an older game the newest version it supports.
	db := fixtureDB()
	older := []types.ModInfo{{Name: "LegacyMoney", Version: "0.9.0", Folder: "LegacyMoney"}}
	if st := NewMapper(idx).ForGame("1.26.60.05", db).Map(older)["LegacyMoney"]; st.TargetVersion != "0.9.2" || !st.CanUpdate {
		t.Fatalf("newest game = %+v", st)
	}
	if st := NewMapper(idx).ForGame("1.26.51.01", db).Map(older)["LegacyMoney"]; st.TargetVersion != "0.9.1" || !st.CanUpdate {
		t.Fatalf("older game = %+v", st)
	}
	// Nothing newer runs on the game: no update, and never a downgrade.
	if st := NewMapper(idx).ForGame("1.26.51.01", db).Map(mods[:1])["LegacyMoney"]; st.TargetVersion != "0.9.1" || st.CanUpdate {
		t.Fatalf("up to date on older game = %+v", st)
	}
	newer := []types.ModInfo{{Name: "LegacyMoney", Version: "0.9.2", Folder: "LegacyMoney"}}
	if st := NewMapper(idx).ForGame("1.26.51.01", db).Map(newer)["LegacyMoney"]; st.CanUpdate {
		t.Fatalf("downgrade offered = %+v", st)
	}
	if st := NewMapper(idx).ForGame("1.21.50.07", db).Map(older)["LegacyMoney"]; st.TargetVersion != "" || st.CanUpdate {
		t.Fatalf("unsupported game = %+v", st)
	}
	l = BuildListing(mods[:1], NewMapper(idx).ForGame("1.26.51.01", db).Map(mods[:1]), states, enabled)
	if len(l.Groups) != 1 || l.Groups[0].TargetVersion != "0.9.1" || l.Groups[0].CanUpdate {
		t.Fatalf("group on older game = %+v", l.Groups)
	}
	// Without the database the target is the catalogue's latest version.
	if st := NewMapper(idx).ForGame("1.26.51.01", nil).Map(older)["LegacyMoney"]; st.TargetVersion != "0.9.2" || !st.CanUpdate {
		t.Fatalf("no db = %+v", st)
	}
	// Without a catalogue nothing maps.
	var none *Mapper
	if st := none.Map(mods[:1])["LegacyMoney"]; st.Source != SourceNone {
		t.Fatalf("nil mapper = %+v", st)
	}
}

func moneyVariant(t *testing.T) Variant {
	p, _ := ParsePackage(detail(t, fixtureMoney))
	v, _ := p.DefaultVariant()
	return v
}

func TestDecide(t *testing.T) {
	v := moneyVariant(t)
	db := fixtureDB()
	// No LeviLamina: the newest version for the game, with the newest
	// stable LeviLamina that fits.
	p := Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: db})
	if p.Blocker != "" || p.Version != "0.9.2" || !p.NeedsLoader || p.ReplacesLoader || p.LoaderVersion != "26.60.4" || p.Action != ActionInstall {
		t.Fatalf("fresh = %+v", p)
	}
	// An older game picks an older version.
	p = Decide(PlanInput{Variant: v, GameVersion: "1.26.51.01", DB: db, Loader: InstallState{Installed: true, InstalledVersion: "26.51.1"}})
	if p.Version != "0.9.1" || p.NeedsLoader || !p.LoaderCompatible {
		t.Fatalf("older game = %+v", p)
	}
	// Asking for a version the game cannot run.
	p = Decide(PlanInput{Variant: v, Version: "0.9.2", GameVersion: "1.26.51.01", DB: db})
	if p.Blocker != BlockGameUnsupported || !reflect.DeepEqual(p.SupportedGames, []string{"1.26.60.05"}) {
		t.Fatalf("incompatible = %+v", p)
	}
	// Replacing a LeviLamina that does not fit.
	p = Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: db,
		Loader: InstallState{Installed: true, InstalledVersion: "26.61.0"}, LoaderVersion: "26.60.0"})
	if !p.ReplacesLoader || p.LoaderVersion != "26.60.0" || !p.LoaderDowngrade {
		t.Fatalf("replace = %+v", p)
	}
	p = Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: db, LoaderVersion: "9.9.9"})
	if p.Blocker != BlockLoaderVersionInvalid {
		t.Fatalf("bad loader version = %+v", p)
	}
	// Action kinds.
	for _, c := range []struct {
		pkg  InstallState
		want string
	}{
		{InstallState{Installed: true, Explicit: true, InstalledVersion: "0.9.1"}, ActionUpgrade},
		{InstallState{Installed: true, Explicit: true, InstalledVersion: "1.0.0"}, ActionDowngrade},
		{InstallState{Installed: true, Explicit: true, InstalledVersion: "0.9.2"}, ActionReinstall},
		{InstallState{Installed: true, InstalledVersion: "0.9.2"}, ActionPromote},
		{InstallState{Installed: true}, ActionReinstall},
	} {
		p = Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: db, Pkg: c.pkg,
			Loader: InstallState{Installed: true, InstalledVersion: "26.60.4"}})
		if p.Action != c.want || p.NeedsLoader {
			t.Errorf("pkg %+v: action %s, want %s", c.pkg, p.Action, c.want)
		}
	}
	// Without the database a mod needing LeviLamina cannot be planned.
	if p = Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05"}); p.Blocker != BlockLoaderDBUnavailable {
		t.Fatalf("no db = %+v", p)
	}
	// A failed LeviLamina check blocks rather than reinstalling it.
	if p = Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: db, Loader: InstallState{Error: "ERR_X"}}); p.Blocker != BlockLoaderCheckFailed {
		t.Fatalf("check failed = %+v", p)
	}
	if p = Decide(PlanInput{Variant: v, Version: "7.0.0", DB: db}); p.Blocker != BlockVersionNotFound {
		t.Fatalf("missing version = %+v", p)
	}
}

func TestDecidePrerelease(t *testing.T) {
	v := Variant{Files: []File{{Version: "0.9.0"}, {Version: "1.0.0-rc.1"}, {Version: "1.0.0"}}}
	// No version asked: the release, not its own pre-release.
	if p := Decide(PlanInput{Variant: v}); p.Version != "1.0.0" || p.Action != ActionInstall {
		t.Fatalf("default = %+v", p)
	}
	// Only pre-releases: the newest of them.
	if p := Decide(PlanInput{Variant: Variant{Files: []File{{Version: "1.0.0-rc.1"}}}}); p.Version != "1.0.0-rc.1" {
		t.Fatalf("pre-release only = %+v", p)
	}
	// The release over its pre-release is an upgrade, the other way a
	// downgrade.
	rc := InstallState{Installed: true, Explicit: true, InstalledVersion: "1.0.0-rc.1"}
	if p := Decide(PlanInput{Variant: v, Version: "1.0.0", Pkg: rc}); p.Action != ActionUpgrade {
		t.Fatalf("rc -> release = %s", p.Action)
	}
	rel := InstallState{Installed: true, Explicit: true, InstalledVersion: "1.0.0"}
	if p := Decide(PlanInput{Variant: v, Version: "1.0.0-rc.1", Pkg: rel}); p.Action != ActionDowngrade {
		t.Fatalf("release -> rc = %s", p.Action)
	}
	if d := comparePlanVersions("1.0", "0.9.5"); d <= 0 {
		t.Fatalf("dotted fallback = %d", d)
	}
}

func TestRanksMatchTheSharedHeatFixture(t *testing.T) {
	// testdata/heat.json is the fixture every client of the catalogue
	// checks (frontend/scripts/modCatalog.test.mjs reads the same bytes).
	var doc struct {
		Mods []struct {
			ID         string   `json:"id"`
			Stars      float64  `json:"stars"`
			Downloads  *float64 `json:"downloads"`
			Percentile float64  `json:"percentile"`
			Heat       int64    `json:"heat"`
		} `json:"mods"`
	}
	b, err := os.ReadFile(filepath.Join("testdata", "heat.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	stars := make([]float64, len(doc.Mods))
	downloads := make([]float64, len(doc.Mods))
	for i, m := range doc.Mods {
		stars[i] = m.Stars
		if m.Downloads != nil {
			downloads[i] = *m.Downloads
		}
	}
	got := Ranks(stars, downloads)
	for i, m := range doc.Mods {
		if want := (Rank{Percentile: m.Percentile, Heat: m.Heat}); got[i] != want {
			t.Errorf("%s: got %+v, want %+v", m.ID, got[i], want)
		}
	}
	if len(Ranks(nil, nil)) != 0 {
		t.Fatal("no mods, no ranks")
	}
}

func TestIndexStatsRankTheWholeIndex(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	doc := indexDoc{}
	add := func(id string, stars float64, downloads *float64) {
		doc.Mods = append(doc.Mods, struct {
			ID          string   `json:"id"`
			Description string   `json:"description"`
			Side        []string `json:"side"`
			Platform    []string `json:"platform"`
			Stars       float64  `json:"stars"`
			Downloads   *float64 `json:"downloads"`
		}{ID: id, Stars: stars, Downloads: downloads})
	}
	add("a", 10, f(100))
	add("b", 1, nil)
	add("", 99, f(999)) // no id: not a mod
	add("c", 5, f(50))
	got := doc.stats()
	if len(got) != 3 || got["a"].Percentile != 0 || got["b"].Downloads != 0 || got["c"].Downloads != 50 {
		t.Fatalf("stats %+v", got)
	}
	if got["b"].Percentile != 2.0/3 || got["c"].Percentile != 1.0/3 {
		t.Fatalf("percentiles %+v", got)
	}
}

func TestSortPopularity(t *testing.T) {
	list := []*Package{
		{Identifier: "a", Percentile: 0.5, Updated: "2024-01-01T00:00:00Z"},
		{Identifier: "b", Percentile: 0.1, Updated: "2023-01-01T00:00:00Z"},
		{Identifier: "c", Percentile: 0.5, Updated: "2025-01-01T00:00:00Z"},
		{Identifier: "D", Percentile: 0.5, Updated: "2025-01-01T00:00:00Z"},
	}
	order := func() []string {
		out := []string{}
		for _, p := range list {
			out = append(out, p.Identifier)
		}
		return out
	}
	sortPackages(list, SortPopularity, nil)
	if got := order(); !reflect.DeepEqual(got, []string{"b", "c", "D", "a"}) {
		t.Fatalf("popularity %v", got)
	}
	sortPackages(list, SortStars, nil)
	if got := order(); !reflect.DeepEqual(got, []string{"b", "c", "D", "a"}) {
		t.Fatalf("stars (an alias of popularity) %v", got)
	}
	list[0].Percentile = 0.9 // b
	sortPackages(list, SortUpdated, nil)
	if got := order(); !reflect.DeepEqual(got, []string{"c", "D", "a", "b"}) {
		t.Fatalf("updated %v", got)
	}
}

func TestDecideClientGame(t *testing.T) {
	db := fixtureDB()
	gameOnly := Variant{Files: []File{
		{Version: "2.0.0", GameRanges: []string{"1.26.60"}},
		{Version: "1.0.0", GameRanges: []string{"1.26.51"}},
	}}
	// A version for the client game alone needs neither LeviLamina nor its
	// database.
	p := Decide(PlanInput{Variant: gameOnly, GameVersion: "1.26.51.01"})
	if p.Blocker != "" || p.Version != "1.0.0" || !p.GameCompatible || p.RequiresLoader || p.NeedsLoader {
		t.Fatalf("game only = %+v", p)
	}
	p = Decide(PlanInput{Variant: gameOnly, Version: "2.0.0", GameVersion: "1.26.51.01"})
	if p.Blocker != BlockGameUnsupported || p.GameCompatible {
		t.Fatalf("game only, other game = %+v", p)
	}
	// A version for both: the game must satisfy both.
	both := Variant{Files: []File{{Version: "1.0.0", LLRanges: []string{">=26.51.0"}, GameRanges: []string{"1.26.60"}}}}
	p = Decide(PlanInput{Variant: both, GameVersion: "1.26.60.05", DB: db})
	if p.Blocker != "" || !p.GameCompatible || !reflect.DeepEqual(p.SupportedGames, []string{"1.26.60.05"}) {
		t.Fatalf("both = %+v", p)
	}
	// LeviLamina 26.51.* runs on 1.26.51.01, but the game range excludes it.
	p = Decide(PlanInput{Variant: both, GameVersion: "1.26.51.01", DB: db})
	if p.Blocker != BlockGameUnsupported || !reflect.DeepEqual(p.SupportedGames, []string{"1.26.60.05"}) {
		t.Fatalf("both, other game = %+v", p)
	}
}
