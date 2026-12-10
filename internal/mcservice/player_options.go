package mcservice

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/gameoptions"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// PlayerOptionsPath is the options.txt of a player of an instance: on GDK
// <Users>/<player>/games/com.mojang/minecraftpe/options.txt, on UWP (which
// has no players; player is ignored) <com.mojang>/minecraftpe/options.txt.
// The error is an error code.
func PlayerOptionsPath(name, player string) (string, string) {
	roots := GetContentRoots(name)
	if strings.EqualFold(roots.PackageType, "uwp") {
		if strings.TrimSpace(roots.ComMojangRoot) == "" {
			return "", "ERR_ACCESS_VERSIONS_DIR"
		}
		return filepath.Join(roots.ComMojangRoot, "minecraftpe", gameoptions.FileName), ""
	}
	player = strings.TrimSpace(player)
	if player == "" || player == "." || player == ".." || strings.ContainsAny(player, `/\:`) {
		return "", "ERR_PLAYER_NOT_FOUND"
	}
	if strings.TrimSpace(roots.UsersRoot) == "" {
		return "", "ERR_ACCESS_VERSIONS_DIR"
	}
	return filepath.Join(roots.UsersRoot, player, "games", "com.mojang", "minecraftpe", gameoptions.FileName), ""
}

// GetPlayerOptions reads the options.txt of a player.
func GetPlayerOptions(name, player string) types.PlayerOptions {
	path, code := PlayerOptionsPath(name, player)
	result := types.PlayerOptions{Path: path, ErrorCode: code, Options: []types.GameOption{}}
	if code != "" {
		return result
	}
	entries, err := gameoptions.Read(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			result.ErrorCode = "ERR_OPTIONS_NOT_FOUND"
		} else {
			result.ErrorCode = "ERR_READ_FILE"
		}
		return result
	}
	for _, e := range entries {
		result.Options = append(result.Options, types.GameOption{Key: e.Key, Value: e.Value})
	}
	return result
}

// SetPlayerOptions sets values in the options.txt of a player, saving the
// previous file to options.txt.backup first. It returns an error code.
func SetPlayerOptions(name, player string, values map[string]string) string {
	path, code := PlayerOptionsPath(name, player)
	if code != "" {
		return code
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "ERR_OPTIONS_NOT_FOUND"
		}
		return "ERR_READ_FILE"
	}
	switch err := gameoptions.Write(path, values); {
	case err == nil:
		return ""
	case errors.Is(err, gameoptions.ErrInvalidKey), errors.Is(err, gameoptions.ErrInvalidValue):
		return "ERR_OPTIONS_INVALID"
	default:
		return "ERR_WRITE_FILE"
	}
}
