package cli

import (
	"fmt"

	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/modindex"
)

// modSetupTarget is the game version and LeviLamina version of a new GDK
// instance on which a mod version with the LeviLamina ranges ranges and the
// ranges gameRanges of the client game runs, the game versions limited to
// the release GDK builds of the build catalogue when it can be read: with
// LeviLamina ranges, modindex.SetupTarget; with game ranges alone, the newest
// release build that satisfies them (modindex.GameSetupTarget, the games of
// db when the catalogue cannot be read) and loader "", as such a version
// needs no LeviLamina. ok is false when there is none.
func modSetupTarget(c *Ctx, ranges, gameRanges []string, db modindex.LoaderDB) (game, loader string, ok bool) {
	if len(ranges) == 0 && len(gameRanges) == 0 || len(ranges) > 0 && len(db) == 0 {
		return "", "", false
	}
	releases := modReleaseGames(c)
	if len(ranges) == 0 {
		games := releases
		if releases == nil {
			games = db.GameVersions()
		}
		game, ok = modindex.GameSetupTarget(gameRanges, games)
		return game, "", ok
	}
	var available func(string) bool
	if releases != nil {
		available = func(g string) bool {
			for _, r := range releases {
				if catalog.VersionEqual(r, g) {
					return true
				}
			}
			return false
		}
	}
	return modindex.SetupTarget(ranges, gameRanges, db, available)
}

// modReleaseGames are the game versions of the release GDK builds of the
// build catalogue, or nil when it cannot be read.
func modReleaseGames(c *Ctx) []string {
	loaded, err := giLoadCatalog(c, catalog.TypeGDK)
	if err != nil {
		c.Verbosef("%v", err)
		return nil
	}
	if loaded.GDKMissing {
		return nil
	}
	releases := []string{}
	for _, b := range catalog.Select(loaded.Builds, catalog.Filter{Channels: []string{catalog.ChannelRelease}, Type: catalog.TypeGDK}) {
		releases = append(releases, b.Version)
	}
	return releases
}

// modSetupHint is a hint that creates a new instance with the game (and the
// LeviLamina version, when it needs one) that the mod version needs and
// installs it there, or "" when there is no such game.
func modSetupHint(c *Ctx, ranges, gameRanges []string, db modindex.LoaderDB, id, version string) string {
	game, loader, ok := modSetupTarget(c, ranges, gameRanges, db)
	if !ok {
		return ""
	}
	loaderFlag := ""
	if loader != "" {
		loaderFlag = " --loader-version " + loader
	}
	return fmt.Sprintf("to run it on a new instance: %s instance create %s%s --name <name>, then %s mod install %s@%s --instance <name>",
		ProgramName, game, loaderFlag, ProgramName, id, version)
}
