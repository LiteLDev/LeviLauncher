package mcservice

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
)

// curseForgePackageID is the package of a CurseForge project, whose
// packages the package engine defines from the files of the project.
func curseForgePackageID(projectID int64) string {
	return "curseforge.com/" + strconv.FormatInt(projectID, 10)
}

// CurseForgeInstallsAsPackage reports whether InstallCurseForgeFile can
// install the CurseForge file fileName into the instance targetName: the
// instance holds packages (an isolated GDK instance) and the package engine
// places the content of the file there. When it cannot, the file is
// imported instead, which the package manager does not track.
func CurseForgeInstallsAsPackage(targetName, fileName string) bool {
	targetDir, errCode := pkgResolveTargetDir(targetName)
	if errCode != "" {
		return false
	}
	return curseForgeLayoutPlaces(pkgBedrockLayout(targetDir, ""), fileName)
}

// curseForgeLayoutPlaces reports whether the package engine places the
// content of a file named fileName with layout: a world needs the player
// whose worlds get it, and a .mcpack, which can be a skin pack, needs the
// skin pack folder of the instance (games above 1.26.0; on older games a
// skin pack is imported for a player).
func curseForgeLayoutPlaces(layout *install.BedrockLayout, fileName string) bool {
	if layout == nil || layout.Unavailable != "" {
		return false
	}
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(fileName))) {
	case ".mcaddon":
		return true
	case ".mcpack":
		return layout.SkinPacks != ""
	case ".mcworld":
		return layout.Worlds != ""
	}
	return false
}

// InstallCurseForgeFile installs the file fileID of the CurseForge project
// projectID, of the release type releaseType, into the instance targetName
// as the package curseforge.com/<projectID>, which the package manager
// tracks; the required dependencies of the file are installed with it, and
// an installed file of the project is replaced.
func InstallCurseForgeFile(ctx context.Context, targetName string, projectID, fileID, releaseType int64) string {
	if projectID <= 0 || fileID <= 0 {
		return "ERR_PKG_INVALID_IDENTIFIER"
	}
	return InstallPackage(ctx, targetName, curseForgePackageID(projectID),
		engine.CurseForgeFileVersion(fileID, releaseType))
}

// CurseForgeFileGroups maps the id of each file of files that is installed
// together with other files of the project (the behavior pack and the
// resource pack of an add-on released as two files) to the ids of all of
// them, as the package engine groups them (engine.CurseForgeFileGroups).
// Files that cannot be installed through the API are left out.
func CurseForgeFileGroups(files []cftypes.File) map[int64][]int64 {
	infos := make([]engine.CurseForgeFileInfo, 0, len(files))
	for _, f := range files {
		if !f.IsAvailable || !strings.HasPrefix(f.DownloadURL, "https://") {
			continue
		}
		infos = append(infos, engine.CurseForgeFileInfo{ID: int64(f.ID), FileName: f.FileName,
			ReleaseType: int64(f.ReleaseType), GameVersions: f.GameVersions, FileDate: f.FileDate})
	}
	return engine.CurseForgeFileGroups(infos)
}
