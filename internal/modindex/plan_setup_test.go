package modindex

import "testing"

func TestSetupTarget(t *testing.T) {
	db := NormalizeLoaderDB(map[string][]string{
		"1.21.130.3": {"1.7.0", "1.7.1-rc.1"},
		"1.21.124.2": {"1.6.2", "1.6.1"},
		"1.21.120.4": {"1.6.1"},
		"1.26.60.2":  {"26.60.2-rc.1"},
	})
	cases := []struct {
		name         string
		ranges       []string
		gameRanges   []string
		available    func(string) bool
		game, loader string
		ok           bool
	}{
		{"newest stable loader and its newest game", []string{">=1.6.0"}, nil, nil, "1.21.130.3", "1.7.0", true},
		{"stable before pre-release", []string{">=1.7.0-0"}, nil, nil, "1.21.130.3", "1.7.0", true},
		{"loader of several games", []string{"1.6.1"}, nil, nil, "1.21.124.2", "1.6.1", true},
		{"skips games that cannot be downloaded", []string{"1.6.1"}, nil,
			func(g string) bool { return g != "1.21.124.2" }, "1.21.120.4", "1.6.1", true},
		{"next loader when no game of the first is available", []string{"1.6.*"}, nil,
			func(g string) bool { return g == "1.21.120.4" }, "1.21.120.4", "1.6.1", true},
		{"only a pre-release", []string{"26.60.*"}, nil, nil, "1.26.60.2", "26.60.2-rc.1", true},
		{"none satisfies", []string{">=100.0.0"}, nil, nil, "", "", false},
		{"no ranges", nil, nil, nil, "", "", false},
		{"game range limits the games", []string{"1.6.1"}, []string{"1.21.120"}, nil, "1.21.120.4", "1.6.1", true},
		{"game range limits the loaders", []string{">=1.6.0"}, []string{">=1.21.120 <1.21.130"}, nil, "1.21.124.2", "1.6.2", true},
		{"game range a patch", []string{">=1.6.0"}, []string{"1.21.124-patch.2"}, nil, "1.21.124.2", "1.6.2", true},
		{"game range no loader runs on", []string{"1.7.0"}, []string{"1.21.120"}, nil, "", "", false},
		{"game range alone is not enough", nil, []string{"1.21.120"}, nil, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			game, loader, ok := SetupTarget(c.ranges, c.gameRanges, db, c.available)
			if game != c.game || loader != c.loader || ok != c.ok {
				t.Fatalf("SetupTarget(%v, %v) = %q, %q, %v; want %q, %q, %v", c.ranges, c.gameRanges, game, loader, ok, c.game, c.loader, c.ok)
			}
		})
	}
}

func TestGameSetupTarget(t *testing.T) {
	games := []string{"1.21.120.4", "1.21.130.3", "v1.21.124.2", "1.26.60.2"}
	cases := []struct {
		name   string
		ranges []string
		game   string
		ok     bool
	}{
		{"newest game", []string{"*"}, "1.26.60.2", true},
		{"newest game in the range", []string{">=1.21.120 <1.21.130"}, "1.21.124.2", true},
		{"alternatives", []string{"1.21.120 || 1.21.130"}, "1.21.130.3", true},
		{"any of the ranges", []string{"1.21.120", "1.21.124"}, "1.21.124.2", true},
		{"a patch", []string{"1.21.120-patch.4"}, "1.21.120.4", true},
		{"another patch", []string{"1.21.120-patch.5"}, "", false},
		{"no game satisfies", []string{">=1.30.0"}, "", false},
		{"no ranges", nil, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			game, ok := GameSetupTarget(c.ranges, games)
			if game != c.game || ok != c.ok {
				t.Fatalf("GameSetupTarget(%v) = %q, %v; want %q, %v", c.ranges, game, ok, c.game, c.ok)
			}
		})
	}
}

func TestGameCompatible(t *testing.T) {
	cases := []struct {
		game   string
		ranges []string
		want   bool
	}{
		{"1.21.50.07", []string{"1.21.50"}, true},
		{"1.21.50.07", []string{">=1.21.50 <1.21.60"}, true},
		{"1.21.50.07", []string{"1.21.60"}, false},
		{"1.21.50.07", []string{"1.21.60", "1.21.50"}, true},
		{"1.21.50.07", []string{"1.21.50-patch.7"}, true},
		{"1.21.50.07", []string{"1.21.50-patch.6"}, false},
		{"1.21.13001.0", []string{"1.21.130"}, true},
		{"", []string{"*"}, false},
		{"1.21.50.07", nil, false},
	}
	for _, c := range cases {
		if got := GameCompatible(c.game, c.ranges); got != c.want {
			t.Errorf("GameCompatible(%q, %v) = %v, want %v", c.game, c.ranges, got, c.want)
		}
	}
}

// A modpack with a game dependency is set up as lip-install(1) "Setting up"
// does with its range as the range of the game: SetupTarget among the
// release games with LeviLamina, GameSetupTarget without it.
func TestSetupTargetOfAGameDependency(t *testing.T) {
	db := NormalizeLoaderDB(map[string][]string{
		"1.21.130.3": {"1.7.0", "1.7.1-rc.1"},
		"1.21.124.2": {"1.6.2", "1.6.1"},
		"1.21.120.4": {"1.6.1"},
		"1.26.60.2":  {"26.60.2-rc.1"},
	})
	releases := []string{"1.21.120.4", "1.21.130.3", "1.21.124.2", "1.21.131.1"}
	setup := func(loaders []string, gameRange string, releases []string) (string, string, bool) {
		if len(loaders) == 0 {
			game, ok := GameSetupTarget([]string{gameRange}, releases)
			return game, "", ok
		}
		var available func(string) bool
		if releases != nil {
			available = func(g string) bool {
				for _, r := range releases {
					if VersionEqual(r, g) {
						return true
					}
				}
				return false
			}
		}
		return SetupTarget(loaders, []string{gameRange}, db, available)
	}
	cases := []struct {
		name         string
		loaders      []string
		game         string
		releases     []string
		want, loader string
		ok           bool
	}{
		{"exact game with its loader", []string{">=1.6.0"}, "1.21.124", releases, "1.21.124.2", "1.6.2", true},
		{"loader order decides before the game", []string{">=1.6.0"}, ">=1.21.120", releases, "1.21.130.3", "1.7.0", true},
		{"next loader when the first supports no game in range", []string{"1.6.*"}, "1.21.120", releases, "1.21.120.4", "1.6.1", true},
		{"only releases", []string{"1.6.1"}, "*", []string{"1.21.120.4"}, "1.21.120.4", "1.6.1", true},
		{"every game of the database without releases", []string{"1.6.1"}, "*", nil, "1.21.124.2", "1.6.1", true},
		{"no loader supports a game in range", []string{"1.7.0"}, "1.21.124", releases, "", "", false},
		{"no game in range", []string{">=1.6.0"}, ">=2.0.0", releases, "", "", false},
		{"without a loader, the newest release in range", nil, ">=1.21.120 <1.21.131", releases, "1.21.130.3", "", true},
		{"without a loader, a release the database does not list", nil, "1.21.131", releases, "1.21.131.1", "", true},
		{"without a loader and releases", nil, "*", nil, "", "", false},
		{"without a loader, no release in range", nil, "1.22.0", releases, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			game, loader, ok := setup(c.loaders, c.game, c.releases)
			if game != c.want || loader != c.loader || ok != c.ok {
				t.Fatalf("setup(%v, %q) = %q, %q, %v; want %q, %q, %v", c.loaders, c.game, game, loader, ok, c.want, c.loader, c.ok)
			}
		})
	}
}
