package pkgmodel

import (
	"strconv"
	"strings"
)

// ClientGameID is the source that names the client of Minecraft
// (lip-package(7), "The client game"): a virtual package. No program reads a
// git repository for it; a launcher defines its packages, one for each
// version of the game it can set up, and satisfies a dependency on it with
// the game of the instance, whose version must satisfy the range.
const ClientGameID = "github.com/LiteLDev/minecraft"

// IsClientGame reports whether a dependency key or a source names the client
// game: its location (without "#<variant>" and "@<ref>") is ClientGameID,
// compared ASCII case-insensitively.
func IsClientGame(key string) bool {
	location := strings.TrimSpace(key)
	if i := strings.IndexAny(location, "#@"); i >= 0 {
		location = location[:i]
	}
	return strings.EqualFold(location, ClientGameID)
}

// ClientGameVersions are the versions of the package of the client game that
// a game version of an instance is, written as lip-package(7), "The server",
// writes the versions of a build a.b.c.d: a.b.c (release) and
// a.b.c-patch.d (patch). The game version is "1.21.50.07" or "v1.21.50.07",
// leading zeros dropped, or "1.21.13001.0", where the third number packs the
// patch and the hotfix (130 and 1); patch is "" when the game version has no
// fourth number. ok is false when it is not of these forms.
func ClientGameVersions(game string) (release, patch string, ok bool) {
	s := strings.TrimSpace(game)
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		s = s[1:]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 3 || len(parts) > 4 {
		return "", "", false
	}
	nums := make([]uint64, len(parts))
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return "", "", false
		}
		nums[i] = n
	}
	c := nums[2]
	hotfix, hasHotfix := uint64(0), false
	switch {
	case c >= 1000:
		c, hotfix, hasHotfix = c/100, c%100, true
	case len(nums) == 4:
		hotfix, hasHotfix = nums[3], true
	}
	release = strconv.FormatUint(nums[0], 10) + "." + strconv.FormatUint(nums[1], 10) + "." + strconv.FormatUint(c, 10)
	if hasHotfix {
		patch = release + "-patch." + strconv.FormatUint(hotfix, 10)
	}
	return release, patch, true
}

// ClientGameSatisfies reports whether the game version of an instance
// satisfies the range of a dependency on the client game, contains(version,
// rng) telling whether a version satisfies a range: its release version
// does, or, for a range that names a patch version ("-patch."), its patch
// version does.
func ClientGameSatisfies(game, rng string, contains func(version, rng string) bool) bool {
	release, patch, ok := ClientGameVersions(game)
	if !ok {
		return false
	}
	if contains(release, rng) {
		return true
	}
	return patch != "" && strings.Contains(strings.ToLower(rng), "-patch") && contains(patch, rng)
}
