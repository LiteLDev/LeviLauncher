package cli

import (
	"fmt"

	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

// modSetupTarget is the game version and LeviLamina version of a new GDK
// instance on which a mod version with loaderRanges and gameRanges runs.
func modSetupTarget(c *Ctx, ranges, gameRanges []string, db catalog.LoaderDB) (game, loader string, ok bool) {
	if len(ranges) == 0 && len(gameRanges) == 0 || len(ranges) > 0 && len(db) == 0 {
		return "", "", false
	}
	releases := modReleaseGames(c)
	games := releases
	if releases == nil {
		games = db.GameVersions()
	}
	loaders := liphost.LoaderListFromDB(db)
	target, found := lipcatalog.FindSetupTarget(ranges, gameRanges, loaders, liphost.ParseGameBuilds(games))
	if !found {
		return "", "", false
	}
	if target.Loader != nil {
		loader = *target.Loader
	}
	return target.Game.Build, loader, true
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
func modSetupHint(c *Ctx, ranges, gameRanges []string, db catalog.LoaderDB, id, version string) string {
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
