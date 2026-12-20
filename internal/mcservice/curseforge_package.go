package mcservice

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

func curseForgePackageID(projectID int64) string {
	return "curseforge.com/" + strconv.FormatInt(projectID, 10)
}

func CurseForgeInstallsAsPackage(targetName, fileName string) bool {
	targetDir, errCode := pkgResolveTargetDir(targetName)
	if errCode != "" {
		return false
	}
	return curseForgeLayoutPlaces(pkgBedrockLayout(targetDir, ""), fileName)
}

func curseForgeLayoutPlaces(layout *pkgmgr.BedrockLayout, fileName string) bool {
	if layout == nil || (layout.UnavailableReason != nil && *layout.UnavailableReason != "") {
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

func InstallCurseForgeFile(ctx context.Context, targetName string, projectID, fileID, releaseType int64) string {
	if projectID <= 0 || fileID <= 0 {
		return "ERR_PKG_INVALID_IDENTIFIER"
	}
	return InstallPackage(ctx, targetName, curseForgePackageID(projectID),
		pkgmgr.CurseForgeFileVersion(fileID, releaseType))
}

func CurseForgeFileGroups(files []cftypes.File) map[int64][]int64 {
	infos := make([]pkgmgr.CurseForgeFileInfo, 0, len(files))
	for _, f := range files {
		if !f.IsAvailable || !strings.HasPrefix(f.DownloadURL, "https://") {
			continue
		}
		infos = append(infos, pkgmgr.CurseForgeFileInfo{
			ID:           int64(f.ID),
			FileName:     f.FileName,
			ReleaseType:  int64(f.ReleaseType),
			GameVersions: f.GameVersions,
			FileDate:     f.FileDate,
		})
	}
	return pkgmgr.CurseForgeFileGroups(infos)
}
