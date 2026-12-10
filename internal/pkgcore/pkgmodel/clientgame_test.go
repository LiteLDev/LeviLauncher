package pkgmodel

import (
	"strings"
	"testing"
)

func TestIsClientGame(t *testing.T) {
	for key, want := range map[string]bool{
		"github.com/LiteLDev/minecraft":        true,
		"GITHUB.COM/liteldev/Minecraft":        true,
		"github.com/LiteLDev/minecraft#client": true,
		"github.com/LiteLDev/minecraft@v1.0.0": true,
		"github.com/LiteLDev/minecraft-extra":  false,
		"github.com/LiteLDev/LeviLamina":       false,
		"github.com/LiteLDev/bds":              false,
		"@modpack":                             false,
		"":                                     false,
	} {
		if got := IsClientGame(key); got != want {
			t.Errorf("IsClientGame(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestClientGameVersions(t *testing.T) {
	cases := []struct {
		game, release, patch string
		ok                   bool
	}{
		{"1.21.50.07", "1.21.50", "1.21.50-patch.7", true},
		{"v1.21.130.3", "1.21.130", "1.21.130-patch.3", true},
		{"1.21.13001.0", "1.21.130", "1.21.130-patch.1", true},
		{"1.26.60", "1.26.60", "", true},
		{"1.21", "", "", false},
		{"1.21.x.1", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		release, patch, ok := ClientGameVersions(c.game)
		if release != c.release || patch != c.patch || ok != c.ok {
			t.Errorf("ClientGameVersions(%q) = %q, %q, %v; want %q, %q, %v", c.game, release, patch, ok,
				c.release, c.patch, c.ok)
		}
	}
}

func TestClientGameSatisfies(t *testing.T) {
	// A matcher of exact versions and ">=" bounds is enough to tell which
	// versions are tried.
	var tried []string
	contains := func(version, rng string) bool {
		tried = append(tried, version)
		if strings.HasPrefix(rng, ">=") {
			return version >= rng[2:]
		}
		return version == rng
	}
	cases := []struct {
		game, rng string
		want      bool
		tried     []string
	}{
		{"1.21.50.07", "1.21.50", true, []string{"1.21.50"}},
		{"1.21.50.07", "1.21.60", false, []string{"1.21.50"}},
		{"1.21.50.07", "1.21.50-patch.7", true, []string{"1.21.50", "1.21.50-patch.7"}},
		{"1.21.50.08", "1.21.50-patch.7", false, []string{"1.21.50", "1.21.50-patch.8"}},
		{"1.21.50", "1.21.50-patch.7", false, []string{"1.21.50"}},
		{"nonsense", "*", false, nil},
	}
	for _, c := range cases {
		tried = nil
		if got := ClientGameSatisfies(c.game, c.rng, contains); got != c.want || strings.Join(tried, ",") != strings.Join(c.tried, ",") {
			t.Errorf("ClientGameSatisfies(%q, %q) = %v trying %v; want %v trying %v", c.game, c.rng, got, tried, c.want, c.tried)
		}
	}
}
