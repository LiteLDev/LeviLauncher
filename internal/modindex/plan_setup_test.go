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
		available    func(string) bool
		game, loader string
		ok           bool
	}{
		{"newest stable loader and its newest game", []string{">=1.6.0"}, nil, "1.21.130.3", "1.7.0", true},
		{"stable before pre-release", []string{">=1.7.0-0"}, nil, "1.21.130.3", "1.7.0", true},
		{"loader of several games", []string{"1.6.1"}, nil, "1.21.124.2", "1.6.1", true},
		{"skips games that cannot be downloaded", []string{"1.6.1"},
			func(g string) bool { return g != "1.21.124.2" }, "1.21.120.4", "1.6.1", true},
		{"next loader when no game of the first is available", []string{"1.6.*"},
			func(g string) bool { return g == "1.21.120.4" }, "1.21.120.4", "1.6.1", true},
		{"only a pre-release", []string{"26.60.*"}, nil, "1.26.60.2", "26.60.2-rc.1", true},
		{"none satisfies", []string{">=100.0.0"}, nil, "", "", false},
		{"no ranges", nil, nil, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			game, loader, ok := SetupTarget(c.ranges, db, c.available)
			if game != c.game || loader != c.loader || ok != c.ok {
				t.Fatalf("SetupTarget(%v) = %q, %q, %v; want %q, %q, %v", c.ranges, game, loader, ok, c.game, c.loader, c.ok)
			}
		})
	}
}
