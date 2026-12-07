package mcservice

import (
	"context"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/gdkversions"
	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/modpack"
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
// sets up (LiteLDev/LeviLauncher#311): the game and LeviLamina versions, as
// lip-install(1) "Setting up" picks them (modindex.SetupTarget, limited to
// the release GDK builds), and whether the installer is downloaded already.
// A package that is no modpack has no game set up: it is imported into an
// instance the user picks.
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
		if strings.TrimSpace(d.Info.Name) != "" {
			info.Name = d.Info.Name
		}
		info.Description = d.Info.Description
	}
	entry := resimport.ClientEntry(d)
	if entry == nil {
		info.ErrorCode = "ERR_MODPACK_NO_CLIENT_ENTRY"
		return info
	}
	info.Modpack = entry.Modpack
	var ranges []string
	for _, dep := range entry.Deps {
		if strings.EqualFold(strings.SplitN(dep.Key, "#", 2)[0], modpack.LeviLaminaID) {
			ranges = append(ranges, dep.Range)
		}
	}
	info.LeviLaminaRange = strings.Join(ranges, " ")
	if !info.Modpack {
		return info
	}
	if len(ranges) == 0 {
		info.ErrorCode = "ERR_MODPACK_NO_LEVILAMINA"
		return info
	}
	db, err := modpackLoaderDB()
	if err != nil {
		info.ErrorCode = "ERR_MODPACK_LOADER_DB"
		return info
	}
	builds := modpackReleaseBuilds()
	build := func(game string) *gdkversions.Version {
		for i := range builds {
			if modindex.VersionEqual(strings.TrimSpace(strings.TrimPrefix(builds[i].Version, "Release")), game) {
				return &builds[i]
			}
		}
		return nil
	}
	var available func(string) bool
	if len(builds) > 0 {
		available = func(game string) bool { return build(game) != nil }
	}
	game, loader, ok := modindex.SetupTarget(ranges, db, available)
	if !ok {
		info.ErrorCode = "ERR_MODPACK_NO_GAME"
		return info
	}
	info.GameVersion, info.LeviLamina = game, loader
	info.InstallerPath = modpackDownloadedInstaller(game)
	if b := build(game); b != nil {
		info.DownloadURLs, info.MD5 = b.URLs, b.MD5
	}
	return info
}
