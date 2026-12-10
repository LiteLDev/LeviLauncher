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
	var builds []catalog.Build
	loadedBuilds := false
	if loaded, err := giLoadCatalog(c, catalog.TypeGDK); err == nil && !loaded.GDKMissing {
		builds = catalog.Select(loaded.Builds, catalog.Filter{Channels: []string{catalog.ChannelRelease}, Type: catalog.TypeGDK})
		loadedBuilds = true
	} else if err != nil {
		c.Verbosef("%v", err)
	}
	if len(ranges) == 0 {
		var games []string
		if loadedBuilds {
			for _, b := range builds {
				games = append(games, b.Version)
			}
		} else {
			games = db.GameVersions()
		}
		game, ok = modindex.GameSetupTarget(gameRanges, games)
		return game, "", ok
	}
	var available func(string) bool
	if loadedBuilds {
		available = func(g string) bool {
			for _, b := range builds {
				if catalog.VersionEqual(b.Version, g) {
					return true
				}
			}
			return false
		}
	}
	return modindex.SetupTarget(ranges, gameRanges, db, available)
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
