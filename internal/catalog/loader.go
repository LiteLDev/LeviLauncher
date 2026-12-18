package catalog

import (
	"sort"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/versions"
)

// LoaderDB maps a game version ("1.21.132.01") to the LeviLamina versions that
// support it, newest first.
type LoaderDB map[string][]string

// Versions returns the LeviLamina versions of a game version (exact match
// after stripping a leading "v"), newest first; nil when unsupported.
func (db LoaderDB) Versions(gameVersion string) []string {
	return db[stripLeadingV(gameVersion)]
}

// Supports reports whether LeviLamina supports a game version.
func (db LoaderDB) Supports(gameVersion string) bool { return len(db.Versions(gameVersion)) > 0 }

// GameVersions lists the supported game versions, newest first.
func (db LoaderDB) GameVersions() []string {
	out := make([]string, 0, len(db))
	for g := range db {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if c := CompareVersions(out[i], out[j]); c != 0 {
			return c > 0
		}
		return out[i] > out[j]
	})
	return out
}

// ResolveGame finds the game version key matching spec: "latest", an exact
// version, or the newest key with spec as a dotted prefix on segment boundaries.
func (db LoaderDB) ResolveGame(spec string) (string, bool) {
	spec = stripLeadingV(spec)
	games := db.GameVersions()
	if strings.EqualFold(spec, "latest") {
		if len(games) == 0 {
			return "", false
		}
		return games[0], true
	}
	if _, ok := db[spec]; ok {
		return spec, true
	}
	for _, g := range games {
		if VersionEqual(g, spec) {
			return g, true
		}
	}
	for _, g := range games {
		if HasVersionPrefix(g, spec) {
			return g, true
		}
	}
	return "", false
}

func stripLeadingV(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		return s[1:]
	}
	return s
}

// NormalizeLoaderDB cleans the LeviLamina version database as the window does:
// game versions lose a leading "v", each version list is trimmed, de-duplicated
// and sorted newest first (releases above their pre-releases), and game
// versions without any version are dropped.
func NormalizeLoaderDB(raw map[string][]string) LoaderDB {
	out := make(LoaderDB, len(raw))
	for k, list := range raw {
		game := stripLeadingV(k)
		if game == "" {
			continue
		}
		seen := make(map[string]bool, len(list))
		clean := make([]string, 0, len(list))
		for _, v := range list {
			v = strings.TrimSpace(v)
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			clean = append(clean, v)
		}
		if len(clean) == 0 {
			continue
		}
		sort.SliceStable(clean, func(i, j int) bool {
			return CompareLoaderVersions(clean[i], clean[j]) > 0
		})
		out[game] = clean
	}
	return out
}

// LoaderLatest returns the newest version of list (sorted newest first),
// pre-releases included, as the instance settings page offers it.
func LoaderLatest(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// LoaderLatestStable returns the newest version of list that is not a
// pre-release, "" when there is none.
func LoaderLatestStable(list []string) string {
	for _, v := range list {
		if !IsPrerelease(v) {
			return v
		}
	}
	return ""
}

// FindLoaderVersion finds want in list, ignoring case and a leading "v".
func FindLoaderVersion(list []string, want string) (string, bool) {
	w := stripLeadingV(want)
	if w == "" {
		return "", false
	}
	for _, v := range list {
		t := strings.TrimSpace(v)
		if strings.EqualFold(t, w) || strings.EqualFold(stripLeadingV(t), w) {
			return t, true
		}
	}
	return "", false
}

// CompareLoaderVersions orders LeviLamina versions by semantic version, a
// release above its pre-releases; a version that is not semver sorts below
// every semver one, and two such versions compare as text.
func CompareLoaderVersions(a, b string) int {
	na, nb := stripLeadingV(a), stripLeadingV(b)
	_, okA := versions.Parse(na)
	_, okB := versions.Parse(nb)
	switch {
	case okA && okB:
		return versions.Compare(na, nb)
	case okA:
		return 1
	case okB:
		return -1
	}
	if c := strings.Compare(strings.ToLower(na), strings.ToLower(nb)); c != 0 {
		return c
	}
	return strings.Compare(nb, na)
}

// IsPrerelease reports whether a LeviLamina version is a pre-release.
func IsPrerelease(v string) bool {
	s := strings.ToLower(stripLeadingV(v))
	return versions.IsPrerelease(s) || strings.Contains(s, "rc") || strings.Contains(s, "alpha") || strings.Contains(s, "beta")
}

// Loader actions.
const (
	ActionInstall   = "install"
	ActionUpgrade   = "upgrade"
	ActionDowngrade = "downgrade"
	ActionReinstall = "reinstall"
	ActionChange    = "change" // versions that do not compare
)

// LoaderAction says what installing target over current ("" when none is
// installed) does.
func LoaderAction(current, target string) string {
	current, target = strings.TrimSpace(current), strings.TrimSpace(target)
	if current == "" {
		return ActionInstall
	}
	nc, nt := stripLeadingV(current), stripLeadingV(target)
	_, okC := versions.Parse(nc)
	_, okT := versions.Parse(nt)
	if !okC || !okT {
		if strings.EqualFold(nc, nt) {
			return ActionReinstall
		}
		return ActionChange
	}
	switch c := versions.Compare(nt, nc); {
	case c > 0:
		return ActionUpgrade
	case c < 0:
		return ActionDowngrade
	}
	return ActionReinstall
}
