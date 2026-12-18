package modindex

import (
	"sort"
	"strings"
)

// Install actions.
const (
	ActionInstall   = "install"
	ActionUpgrade   = "upgrade"
	ActionDowngrade = "downgrade"
	ActionReinstall = "reinstall"
	// ActionPromote installs a package that is present only as a dependency
	// at the same version, marking it as explicitly installed.
	ActionPromote = "promote"
)

// Reasons a plan cannot run.
const (
	BlockLoaderDBUnavailable  = "ERR_FETCH_LL_DB"
	BlockGameUnsupported      = "ERR_PKG_GAME_VERSION_UNSUPPORTED"
	BlockLoaderCheckFailed    = "ERR_PKG_QUERY_FAILED"
	BlockNoCompatibleLoader   = "ERR_LL_NO_COMPATIBLE_VERSION"
	BlockLoaderVersionInvalid = "ERR_LL_VERSION_UNSUPPORTED"
	BlockVersionNotFound      = "ERR_PKG_VERSION_NOT_FOUND"
)

// PlanInput is what deciding an install needs (the install dialog of ModPackagePage.tsx).
type PlanInput struct {
	Variant Variant
	// Version is the requested version; "" picks the newest version the
	// instance's game supports, else the newest.
	Version string
	// GameVersion is the instance's game version ("1.21.50.07").
	GameVersion string
	// DB is the LeviLamina version database; nil when it could not be
	// loaded.
	DB LoaderDB
	// Loader and Pkg are the workspace states of LeviLamina and the package.
	Loader InstallState
	Pkg    InstallState
	// LoaderVersion is the requested LeviLamina version ("" = default).
	LoaderVersion string
}

// Plan is the decision for one install.
type Plan struct {
	Version string
	File    File
	// RequiresLoader: the version depends on LeviLamina.
	RequiresLoader bool
	// GameCompatible: the instance's game satisfies the version's
	// dependencies on the client game (File.GameRanges), and has a
	// LeviLamina version the package accepts (or it needs none).
	GameCompatible bool
	// SupportedGames are the game versions the chosen version supports,
	// for a version that depends on LeviLamina: those of the LeviLamina
	// database that satisfy its dependencies on the client game too.
	SupportedGames []string
	// LoaderCompatible: the installed LeviLamina satisfies the version.
	LoaderCompatible bool
	// NeedsLoader: LeviLamina must be installed or changed first, to
	// LoaderVersion; ReplacesLoader when one is installed already.
	NeedsLoader      bool
	ReplacesLoader   bool
	LoaderDowngrade  bool
	LoaderOptions    []string
	LoaderVersion    string
	InstalledLoader  string
	Action           string
	InstalledVersion string
	// Blocker is set when the install cannot run (a Block* code).
	Blocker string
}

func (in PlanInput) supportsGame(f File, game string) bool {
	// The catalogue's games, worked out along every dependency, decide;
	// a LeviLamina the version needs must still exist for the game when the
	// database is at hand.
	if len(f.Games) > 0 {
		if !GamesInclude(f.Games, game) {
			return false
		}
		if len(f.LLRanges) == 0 || len(in.DB) == 0 {
			return true
		}
		return contains(SupportedGameVersions(f.LLRanges, in.DB), game)
	}
	if len(f.GameRanges) > 0 && !GameCompatible(game, f.GameRanges) {
		return false
	}
	if len(f.LLRanges) == 0 {
		return true
	}
	if len(in.DB) == 0 || game == "" {
		return false
	}
	return contains(SupportedGameVersions(f.LLRanges, in.DB), game)
}

// filterGames keeps the games that satisfy ranges of dependencies on the
// client game (all of them when there are none).
func filterGames(games, ranges []string) []string {
	if len(ranges) == 0 {
		return games
	}
	out := []string{}
	for _, g := range games {
		if GameCompatible(g, ranges) {
			out = append(out, g)
		}
	}
	return out
}

// UpdateTarget is the version an update of pkg installs on an instance of
// the game version game: the version Decide picks for the default variant
// (the newest stable version the game supports), or "" when no version runs
// on the game. Without the game version or the LeviLamina database it is
// the catalogue's latest version (PickTargetVersion).
func UpdateTarget(pkg *Package, game string, db LoaderDB) string {
	if pkg == nil {
		return ""
	}
	v, ok := pkg.DefaultVariant()
	if strings.TrimSpace(game) == "" || len(db) == 0 || !ok || len(v.Files) == 0 {
		return PickTargetVersion(pkg.Versions)
	}
	p := Decide(PlanInput{Variant: v, GameVersion: game, DB: db})
	if p.Blocker != "" || !p.GameCompatible {
		return ""
	}
	return p.Version
}

// SortedFiles returns a variant's files newest first by dotted compare, as
// the install dialog lists them.
func SortedFiles(v Variant) []File {
	files := append([]File(nil), v.Files...)
	sort.SliceStable(files, func(i, j int) bool { return CompareVersions(files[i].Version, files[j].Version) > 0 })
	return files
}

// comparePlanVersions orders two versions by semantic version precedence
// when both parse, so a pre-release ranks below its release, and by the
// window's dotted compare otherwise.
func comparePlanVersions(a, b string) int {
	if _, ok := ParseSemver(a); ok {
		if _, ok := ParseSemver(b); ok {
			return CompareSemverLike(a, b)
		}
	}
	return CompareVersions(a, b)
}

// Decide works out what installing a package version means for an
// instance.
func Decide(in PlanInput) Plan {
	game := NormalizeSemverInput(in.GameVersion)
	files := SortedFiles(in.Variant)
	var p Plan
	var file *File
	want := strings.TrimSpace(in.Version)
	if want != "" {
		for i := range files {
			if strings.EqualFold(NormalizeSemverInput(files[i].Version), NormalizeSemverInput(want)) {
				file = &files[i]
				break
			}
		}
		if file == nil {
			p.Version = want
			p.Blocker = BlockVersionNotFound
			return p
		}
	} else {
		// Prefer a stable release, so a pre-release the dotted order ranks
		// above its own release (1.0.0-rc.1 > 1.0.0) is not picked.
		for i := range files {
			if IsStable(files[i].Version) && in.supportsGame(files[i], game) {
				file = &files[i]
				break
			}
		}
		for i := 0; file == nil && i < len(files); i++ {
			if in.supportsGame(files[i], game) {
				file = &files[i]
			}
		}
		if file == nil && len(files) > 0 {
			file = &files[0]
		}
		if file == nil {
			p.Blocker = BlockVersionNotFound
			return p
		}
	}
	p.File, p.Version = *file, file.Version
	p.RequiresLoader = len(file.LLRanges) > 0
	p.GameCompatible = in.supportsGame(*file, game)
	if len(file.Games) > 0 {
		p.SupportedGames = append([]string{}, file.Games...)
	} else if p.RequiresLoader && len(in.DB) > 0 {
		p.SupportedGames = filterGames(SupportedGameVersions(file.LLRanges, in.DB), file.GameRanges)
	}
	p.InstalledLoader = strings.TrimSpace(in.Loader.InstalledVersion)
	llInstalled := in.Loader.Installed
	p.LoaderCompatible = llInstalled && p.InstalledLoader != "" && Compatible(p.InstalledLoader, file.LLRanges)
	checkFailed := p.RequiresLoader && !llInstalled && strings.TrimSpace(in.Loader.Error) != ""
	p.NeedsLoader = p.RequiresLoader && !checkFailed && !p.LoaderCompatible
	p.ReplacesLoader = p.NeedsLoader && llInstalled
	if p.RequiresLoader && game != "" && len(in.DB) > 0 {
		for _, v := range in.DB.Versions(game) {
			if Compatible(v, file.LLRanges) {
				p.LoaderOptions = append(p.LoaderOptions, v)
			}
		}
	}
	if p.NeedsLoader {
		if want := strings.TrimSpace(in.LoaderVersion); want != "" {
			for _, v := range p.LoaderOptions {
				if strings.EqualFold(NormalizeSemverInput(v), NormalizeSemverInput(want)) {
					p.LoaderVersion = v
				}
			}
		} else {
			for _, v := range p.LoaderOptions {
				if !IsReleaseCandidate(v) {
					p.LoaderVersion = v
					break
				}
			}
			if p.LoaderVersion == "" && len(p.LoaderOptions) > 0 {
				p.LoaderVersion = p.LoaderOptions[0]
			}
		}
		p.LoaderDowngrade = p.ReplacesLoader && p.InstalledLoader != "" && p.LoaderVersion != "" &&
			comparePlanVersions(p.LoaderVersion, p.InstalledLoader) < 0
	}
	p.InstalledVersion = strings.TrimSpace(in.Pkg.InstalledVersion)
	switch {
	case !in.Pkg.Installed:
		p.Action = ActionInstall
	case p.InstalledVersion == "":
		p.Action = ActionReinstall
	default:
		switch d := comparePlanVersions(p.Version, p.InstalledVersion); {
		case d > 0:
			p.Action = ActionUpgrade
		case d < 0:
			p.Action = ActionDowngrade
		case !in.Pkg.Explicit:
			p.Action = ActionPromote
		default:
			p.Action = ActionReinstall
		}
	}
	switch {
	case p.RequiresLoader && len(in.DB) == 0:
		p.Blocker = BlockLoaderDBUnavailable
	case (p.RequiresLoader || len(file.GameRanges) > 0 || len(file.Games) > 0) && !p.GameCompatible:
		p.Blocker = BlockGameUnsupported
	case checkFailed:
		p.Blocker = BlockLoaderCheckFailed
	case p.NeedsLoader && len(p.LoaderOptions) == 0:
		p.Blocker = BlockNoCompatibleLoader
	case p.NeedsLoader && p.LoaderVersion == "":
		p.Blocker = BlockLoaderVersionInvalid
	}
	return p
}

// SetupTarget is the game version and the LeviLamina version of a new
// instance on which a package version with the LeviLamina ranges ranges and
// the ranges gameRanges of dependencies on the client game (none: any game)
// runs, as the package manager sets up the game and the loader of a pack
// (lip-install(1), "Setting up"): the first pair (loader, game) found by
// searching the LeviLamina versions of db that satisfy ranges, stable ones
// first and then newest first, and taking for each the newest game version
// db lists it for that satisfies gameRanges and that available accepts (nil
// accepts every one). ok is false when there is none. A version that
// depends on the client game alone is set up by GameSetupTarget.
func SetupTarget(ranges, gameRanges []string, db LoaderDB, available func(game string) bool) (game, loader string, ok bool) {
	if len(ranges) == 0 || len(db) == 0 {
		return "", "", false
	}
	games := filterGames(db.GameVersions(), gameRanges)
	for _, l := range setupLoaders(ranges, db) {
		for _, g := range games {
			if (available == nil || available(g)) && contains(db[g], l) {
				return g, l, true
			}
		}
	}
	return "", "", false
}

// setupLoaders are the LeviLamina versions of db that satisfy ranges, in the
// order lip-install(1) "Setting up" tries them: stable ones first, then
// newest first.
func setupLoaders(ranges []string, db LoaderDB) []string {
	seen := map[string]bool{}
	var loaders []string
	for _, g := range db.GameVersions() {
		for _, v := range db[g] {
			if !seen[v] && Compatible(v, ranges) {
				seen[v] = true
				loaders = append(loaders, v)
			}
		}
	}
	sort.SliceStable(loaders, func(i, j int) bool {
		if a, b := IsStable(loaders[i]), IsStable(loaders[j]); a != b {
			return a
		}
		return comparePlanVersions(loaders[i], loaders[j]) > 0
	})
	return loaders
}

// GameSetupTarget is the game version of a new instance on which a package
// version that depends on the client game with the ranges gameRanges, and on
// no LeviLamina, runs: the newest of games (the release game versions the
// launcher can set up) that satisfies them. LeviLamina is not set up for it.
// ok is false when there are no ranges or no such game.
func GameSetupTarget(gameRanges, games []string) (game string, ok bool) {
	if len(gameRanges) == 0 {
		return "", false
	}
	sorted := make([]string, 0, len(games))
	for _, g := range games {
		if g = NormalizeSemverInput(g); g != "" {
			sorted = append(sorted, g)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return CompareVersions(sorted[i], sorted[j]) > 0 })
	for _, g := range sorted {
		if GameCompatible(g, gameRanges) {
			return g, true
		}
	}
	return "", false
}
