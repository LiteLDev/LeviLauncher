package modindex

import (
	"reflect"
	"testing"
)

func TestGamesDecideCompatibility(t *testing.T) {
	// A mod that depends on no LeviLamina and no game itself; the catalogue
	// worked out games.client along its dependencies.
	d := detail(t, `{
  "id": "github.com/a/addon", "name": "Addon",
  "games": {"server": ["1.21.130"], "client": ["1.26.60"]},
  "versions": [
    {"version": "2.0.0", "games": {"client": ["1.26.60"]}, "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/a/lib": "2.x"}}]}},
    {"version": "1.0.0", "games": {"server": ["1.21.130"], "client": ["1.26.51"]}, "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/a/lib": "1.x"}}]}}
  ]
}`)
	if d.Games == nil || !reflect.DeepEqual(d.Games.Client, []string{"1.26.60"}) {
		t.Fatalf("detail games %+v", d.Games)
	}
	idx := Build([]*Detail{d})
	p, _ := idx.Find("github.com/a/addon")
	v, _ := p.DefaultVariant()
	if !reflect.DeepEqual(v.Files[0].Games, []string{"1.26.60"}) || !reflect.DeepEqual(v.Files[1].Games, []string{"1.26.51"}) {
		t.Fatalf("file games %+v", v.Files)
	}
	plan := Decide(PlanInput{Variant: v, GameVersion: "1.26.51.01", DB: fixtureDB()})
	if plan.Version != "1.0.0" || plan.Blocker != "" || !plan.GameCompatible {
		t.Fatalf("1.26.51 = %+v", plan)
	}
	plan = Decide(PlanInput{Variant: v, Version: "2.0.0", GameVersion: "1.26.51.01", DB: fixtureDB()})
	if plan.Blocker != BlockGameUnsupported || !reflect.DeepEqual(plan.SupportedGames, []string{"1.26.60"}) {
		t.Fatalf("2.0.0 on 1.26.51 = %+v", plan)
	}
}

func TestGamesOverrideOwnGameRanges(t *testing.T) {
	d := detail(t, `{
  "id": "github.com/a/b", "name": "B",
  "versions": [{"version": "1.0.0", "games": {"client": ["1.26.60"]}, "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/LiteLDev/minecraft": "1.26.51"}}]}}]
}`)
	v, _ := Build([]*Detail{d}).Packages[0].DefaultVariant()
	if p := Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: fixtureDB()}); !p.GameCompatible || p.Blocker != "" {
		t.Fatalf("games say 1.26.60: %+v", p)
	}
	if p := Decide(PlanInput{Variant: v, GameVersion: "1.26.51.01", DB: fixtureDB()}); p.GameCompatible {
		t.Fatalf("games do not list 1.26.51: %+v", p)
	}
}

func TestRangesInheritedAlongDependencies(t *testing.T) {
	// No games from the catalogue: addon -> lib -> core, which needs
	// LeviLamina 26.60.*.
	addon := detail(t, `{"id": "github.com/a/addon", "versions": [
  {"version": "1.0.0", "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/a/lib": "1.x"}}]}}]}`)
	lib := detail(t, `{"id": "github.com/a/lib", "versions": [
  {"version": "1.2.0", "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/a/core": "1.x"}}]}}]}`)
	core := detail(t, `{"id": "github.com/a/core", "versions": [
  {"version": "2.0.0", "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/LiteLDev/LeviLamina#client": "26.61.*"}}]}},
  {"version": "1.5.0", "variants": {"": [{"side": "client", "platform": "win-x64", "deps": {"github.com/LiteLDev/LeviLamina#client": "26.60.*", "github.com/LiteLDev/minecraft": "1.26.60"}}]}}]}`)
	idx := Build([]*Detail{addon, lib, core})
	p, _ := idx.Find("github.com/a/addon")
	v, _ := p.DefaultVariant()
	f := v.Files[0]
	if !f.Inherited || !reflect.DeepEqual(f.LLRanges, []string{"26.60.*"}) || !reflect.DeepEqual(f.GameRanges, []string{"1.26.60"}) {
		t.Fatalf("inherited %+v", f)
	}
	if !reflect.DeepEqual(p.LLRanges, []string{"26.60.*"}) {
		t.Fatalf("package ranges %v", p.LLRanges)
	}
	if plan := Decide(PlanInput{Variant: v, GameVersion: "1.26.51.01", DB: fixtureDB()}); plan.Blocker != BlockGameUnsupported {
		t.Fatalf("addon on 1.26.51 = %+v", plan)
	}
	if plan := Decide(PlanInput{Variant: v, GameVersion: "1.26.60.05", DB: fixtureDB()}); plan.Blocker != "" || !plan.GameCompatible {
		t.Fatalf("addon on 1.26.60 = %+v", plan)
	}
}

func TestGamesInclude(t *testing.T) {
	for _, tc := range []struct {
		games []string
		game  string
		want  bool
	}{
		{[]string{"1.21.130"}, "1.21.130.3", true},
		{[]string{"1.21.130"}, "1.21.130-patch.3", true},
		{[]string{"1.21.130"}, "1.21.13", false},
		{[]string{"1.21.130"}, "", false},
		{nil, "1.21.130", false},
	} {
		if got := GamesInclude(tc.games, tc.game); got != tc.want {
			t.Errorf("GamesInclude(%v, %q) = %v", tc.games, tc.game, got)
		}
	}
}
