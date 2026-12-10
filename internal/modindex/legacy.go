package modindex

import (
	"sort"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	pkgref "github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// Legacy client variants. A release read from a tooth.json (format 3 and
// older) keeps its server build in the variant "" and its client build in
// "client", or in "client_<y>" next to "<y>". A release read from a lip.toml
// (format 4) has no such role variants: both builds are entries of "" (or
// "<y>"). The catalogue (levimc.org/api/v5/mods) folds them: a tooth.json
// version's "client" with a client entry is part of "", its "client_<y>"
// part of "<y>". Version 4 of the catalogue, and the cache it filled, still
// list them; Detail folds them as it decodes, so the launcher shows the same
// variants for both and never names a legacy client variant to the user.
// Installing such a version asks for the legacy variant again
// (InstallVariant): that is where the tooth.json keeps the client build.

// tomlFormat is the "format" of a version read from a lip.toml.
const tomlFormat = 4

// legacyClientVariant is the tooth.json label of the client build.
const legacyClientVariant = "client"

// LegacyClientBase is the variant a legacy client variant stands for
// ("client" -> "", "client_<y>" -> "<y>"); ok is false for any other name.
func LegacyClientBase(name string) (base string, ok bool) {
	if name == legacyClientVariant {
		return "", true
	}
	if rest, found := strings.CutPrefix(name, legacyClientVariant+"_"); found && pkgref.IsValidVariant(rest) {
		return rest, true
	}
	return "", false
}

// LegacyClientVariant is the legacy client variant of a variant ("" ->
// "client", "<y>" -> "client_<y>").
func LegacyClientVariant(variant string) string {
	if variant == "" {
		return legacyClientVariant
	}
	return legacyClientVariant + "_" + variant
}

// FoldVariantName is the variant a name is shown as: a legacy client
// variant's base, else the name.
func FoldVariantName(name string) string {
	if base, ok := LegacyClientBase(name); ok {
		return base
	}
	return name
}

// SameVariant reports whether two variant names are the same variant once
// legacy client variants are folded ("client" is "", "client_lua" is "lua").
func SameVariant(a, b string) bool {
	return strings.EqualFold(FoldVariantName(a), FoldVariantName(b))
}

// DisplayIdentity is an identity ("<id>[#<variant>]") as the launcher shows
// it: without the domain levimc.internal (pkgmodel.DisplayID),
// "<id>#client" as "<id>", "<id>#client_<y>" as "<id>#<y>". The identity
// itself (what the workspace records) is never rewritten, and the result is
// never a key to look a package up by.
func DisplayIdentity(identity string) string {
	identity = pkgmodel.DisplayID(identity)
	id, variant, found := strings.Cut(identity, "#")
	if !found {
		return identity
	}
	if base, ok := LegacyClientBase(variant); ok {
		if base == "" {
			return id
		}
		return id + "#" + base
	}
	return identity
}

func hasClientEntry(entries []Entry) bool {
	for _, e := range entries {
		if e.Side == SideClient {
			return true
		}
	}
	return false
}

// foldVersion folds the legacy client variants of a version read from a
// tooth.json: a "client" or "client_<y>" with a client entry becomes part of
// its base, its client entries taking the place of the base's on their
// platforms, its server entries left out. One without a client entry stays.
// A version already folded (or read from a lip.toml) is left as it is.
func foldVersion(v *DetailVersion) {
	if v.Format >= tomlFormat || len(v.Variants) == 0 {
		return
	}
	names := make([]string, 0, len(v.Variants))
	for name := range v.Variants {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		base, ok := LegacyClientBase(name)
		entries := v.Variants[name]
		if !ok || !hasClientEntry(entries) {
			continue
		}
		platforms := map[string]bool{}
		var client []Entry
		for _, e := range entries {
			if e.Side == SideClient {
				client = append(client, e)
				platforms[strings.ToLower(e.Platform)] = true
			}
		}
		var kept []Entry
		for _, e := range v.Variants[base] {
			if e.Side == SideClient && platforms[strings.ToLower(e.Platform)] {
				continue
			}
			kept = append(kept, e)
		}
		v.Variants[base] = append(kept, client...)
		delete(v.Variants, name)
	}
}

// foldLegacy folds every version of the detail (see foldVersion).
func (d *Detail) foldLegacy() {
	for i := range d.Versions {
		foldVersion(&d.Versions[i])
	}
	if d.Latest != nil {
		d.Latest.Variant = FoldVariantName(d.Latest.Variant)
	}
}

// InstallVariant is the variant to ask the package engine for, for a
// variant of the catalogue at version: the legacy client variant that holds
// the client build when the version was read from a tooth.json, else the
// variant. fallback is set when the release may not have that label (the
// engine then installs variant itself). A version the detail does not have
// (or no detail) is asked for as named, and so is a legacy client variant
// named as such.
func InstallVariant(d *Detail, version, variant string) (request string, fallback bool) {
	if _, legacy := LegacyClientBase(variant); legacy || d == nil {
		return variant, false
	}
	want := NormalizeSemverInput(version)
	if want == "" {
		return variant, false
	}
	legacy := LegacyClientVariant(variant)
	for _, v := range d.Versions {
		if !strings.EqualFold(NormalizeSemverInput(v.Version), want) {
			continue
		}
		if v.Format >= tomlFormat {
			return variant, false
		}
		// a client variant the catalogue did not fold is a variant of its own
		if _, own := v.Variants[legacy]; own {
			return variant, false
		}
		return legacy, true
	}
	return variant, false
}
