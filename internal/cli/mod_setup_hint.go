package cli

import (
	"fmt"

	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/modindex"
)

// modSetupTarget is the game version and LeviLamina version of a new GDK
// instance on which a mod version with the LeviLamina ranges ranges runs
// (modindex.SetupTarget), the game versions limited to the release GDK
// builds of the build catalogue when it can be read. ok is false when there
// is none.
func modSetupTarget(c *Ctx, ranges []string, db modindex.LoaderDB) (game, loader string, ok bool) {
	if len(ranges) == 0 || len(db) == 0 {
		return "", "", false
	}
	var available func(string) bool
	if loaded, err := giLoadCatalog(c, catalog.TypeGDK); err == nil && !loaded.GDKMissing {
		builds := catalog.Select(loaded.Builds, catalog.Filter{Channels: []string{catalog.ChannelRelease}, Type: catalog.TypeGDK})
		available = func(g string) bool {
			for _, b := range builds {
				if catalog.VersionEqual(b.Version, g) {
					return true
				}
			}
			return false
		}
	} else if err != nil {
		c.Verbosef("%v", err)
	}
	return modindex.SetupTarget(ranges, db, available)
}

// modSetupHint is a hint that creates a new instance with the game and the
// LeviLamina version that the mod version needs and installs it there, or
// "" when there is no such game.
func modSetupHint(c *Ctx, ranges []string, db modindex.LoaderDB, id, version string) string {
	game, loader, ok := modSetupTarget(c, ranges, db)
	if !ok {
		return ""
	}
	return fmt.Sprintf("to run it on a new instance: %s instance create %s --loader-version %s --name <name>, then %s mod install %s@%s --instance <name>",
		ProgramName, game, loader, ProgramName, id, version)
}
