package mcservice

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/explorer"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

func OpenWorldsExplorer(name string, isPreview bool) error {
	roots := getContentRoots(name, isPreview)
	if roots.Worlds != "" {
		return explorer.OpenPath(roots.Worlds)
	}
	users := strings.TrimSpace(roots.UsersRoot)
	if users != "" {
		ents := ListDir(users)
		var firstPlayer string
		for _, e := range ents {
			if e.IsDir {
				nm := strings.TrimSpace(e.Name)
				if nm != "" && !strings.EqualFold(nm, "Shared") {
					firstPlayer = nm
					break
				}
			}
		}
		if firstPlayer != "" {
			wp := filepath.Join(users, firstPlayer, "games", "com.mojang", "minecraftWorlds")
			if utils.DirExists(wp) {
				return explorer.OpenPath(wp)
			}
		}
		if utils.DirExists(users) {
			return explorer.OpenPath(users)
		}
	}
	if roots.Base == "" {
		return errors.New("Minecraft data directory is unavailable")
	}
	return explorer.OpenPath(filepath.Join(roots.Base, "worlds"))
}

func OpenGameDataExplorer(isPreview bool) error {
	base := GetMinecraftGDKDataPath(isPreview)
	return explorer.OpenPath(base)
}
