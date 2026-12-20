package mcservice

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/gdkversions"
	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/modpack"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// modpackReleaseBuilds are the release GDK builds an import can set up;
// replaced in tests.
var modpackReleaseBuilds = func() []gdkversions.Version {
	return gdkVersionCatalog.Fetch(context.Background(), utils.IsMirrorEnabled(), apppath.GDKPendingVersionsPath()).ReleaseVersions
}

// modpackDownloadedInstaller is a downloaded release installer of the game
// version; replaced in tests.
var modpackDownloadedInstaller = func(game string) string {
	return ResolveDownloadedMsixvc("Release "+game, "release")
}

// PrepareModpackImport reads a modpack and works out the new instance it
// sets up (LiteLDev/LeviLauncher#311), as lip-install(1) "Setting up" picks
// it from the game dependency (lip-package(7), "Resolution"): with a
// dependency on LeviLamina, the game and LeviLamina versions
// (modindex.SetupTarget, limited to the release GDK builds and to the range
// of a dependency on the client game); with a dependency on the client game
// alone, the newest release GDK build that satisfies it, without LeviLamina
// (modindex.GameSetupTarget). It also tells whether the installer is
// downloaded already. Only the client entry is read. A .mcmodpack file must
// be a modpack with a game dependency (ERR_NOT_A_MODPACK). A package that is
// no modpack has no game set up: it is imported into an instance the user
// picks.
func PrepareModpackImport(path string) types.ModpackImportInfo {
	info := types.ModpackImportInfo{Path: strings.TrimSpace(path)}
	d, err := resimport.ReadPackage(info.Path)
	if err != nil {
		info.ErrorCode = "ERR_MODPACK_READ"
		return info
	}
	info.ID, info.Version = d.ID, d.Version
	info.Name = d.ID
	if d.Info != nil {
		if d.Info.Name != nil && strings.TrimSpace(*d.Info.Name) != "" {
			info.Name = *d.Info.Name
		}
		if d.Info.Description != nil {
			info.Description = *d.Info.Description
		}
	}
	entry := resimport.ClientEntry(d)
	if entry == nil {
		info.ErrorCode = "ERR_MODPACK_NO_CLIENT_ENTRY"
		return info
	}
	info.Modpack = entry.Modpack
	if strings.EqualFold(filepath.Ext(info.Path), ModpackFileExtension) && (!entry.Modpack || !resimport.EntryHasClientGame(entry)) {
		info.ErrorCode = resimport.ErrNotAModpack
		return info
	}
	var ranges, gameRanges []string
	for _, dep := range entry.Deps {
		ck, err := ids.ClassifyDependency(dep.Key, dep.Range)
		if err != nil {
			continue
		}
		switch ck.Kind {
		case "virtual":
			gameRanges = append(gameRanges, dep.Range)
		case "normal":
			if ck.ID != nil && strings.EqualFold(*ck.ID, modpack.LeviLaminaID) {
				ranges = append(ranges, dep.Range)
			}
		}
	}
	info.LeviLaminaRange = strings.Join(ranges, " ")
	info.GameRange = strings.Join(gameRanges, " ")
	if !info.Modpack {
		return info
	}
	if len(ranges) == 0 && len(gameRanges) == 0 {
		info.ErrorCode = "ERR_MODPACK_NO_GAME_DEPENDENCY"
		return info
	}
	builds := modpackReleaseBuilds()
	build := func(game string) *gdkversions.Version {
		for i := range builds {
			if modindex.VersionEqual(releaseBuildVersion(builds[i]), game) {
				return &builds[i]
			}
		}
		return nil
	}
	var game string
	if len(ranges) == 0 {
		// No LeviLamina: the newest release build of the game range.
		games := make([]string, 0, len(builds))
		for _, b := range builds {
			games = append(games, releaseBuildVersion(b))
		}
		g, ok := modindex.GameSetupTarget(gameRanges, games)
		if !ok {
			info.ErrorCode = "ERR_MODPACK_NO_GAME"
			return info
		}
		game = g
	} else {
		db, err := modpackLoaderDB()
		if err != nil {
			info.ErrorCode = "ERR_MODPACK_LOADER_DB"
			return info
		}
		var available func(string) bool
		if len(builds) > 0 {
			available = func(game string) bool { return build(game) != nil }
		}
		g, loader, ok := modindex.SetupTarget(ranges, gameRanges, db, available)
		if !ok {
			info.ErrorCode = "ERR_MODPACK_NO_GAME"
			return info
		}
		game, info.LeviLamina = g, loader
	}
	info.GameVersion = game
	info.InstallerPath = modpackDownloadedInstaller(game)
	if b := build(game); b != nil {
		info.DownloadURLs, info.MD5 = b.URLs, b.MD5
	}
	return info
}

// releaseBuildVersion is the game version of a release GDK build
// ("Release 1.21.130.3" -> "1.21.130.3").
func releaseBuildVersion(b gdkversions.Version) string {
	return strings.TrimSpace(strings.TrimPrefix(b.Version, "Release"))
}
