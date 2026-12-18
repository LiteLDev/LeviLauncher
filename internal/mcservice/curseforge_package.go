package mcservice

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/curseforge"
	"github.com/LiteLDev/lip/sdk/go/engine"
	cftypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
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

func curseForgeLayoutPlaces(layout *engine.BedrockLayout, fileName string) bool {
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
		curseforge.FileVersion(fileID, int(releaseType)))
}

func CurseForgeFileGroups(files []cftypes.File) map[int64][]int64 {
	infos := make([]curseforge.CurseForgeFile, 0, len(files))
	for _, f := range files {
		if !f.IsAvailable || !strings.HasPrefix(f.DownloadURL, "https://") {
			continue
		}
		infos = append(infos, curseforge.CurseForgeFile{
			ID:           int64(f.ID),
			FileName:     f.FileName,
			ReleaseType:  int(f.ReleaseType),
			GameVersions: f.GameVersions,
			FileDate:     f.FileDate,
		})
	}
	return curseforge.FileGroups(infos)
}
