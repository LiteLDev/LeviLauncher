package pkgmgr

import (
	"context"
	"strings"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/liteldev/LeviLauncher/internal/curseforge"
)

// GameVersionFor is the game version of an instance (an absolute workspace
// directory), which satisfies client game dependencies and selects CurseForge
// files; mcservice sets it.
var GameVersionFor func(workDir string) string

// curseForgeAPIKey is LeviLauncher's CurseForge API key; replaced in tests.
var curseForgeAPIKey = curseforge.APIKey

func optCurseForgeAPIKey() *string {
	key := strings.TrimSpace(curseForgeAPIKey())
	if key == "" {
		return nil
	}
	return &key
}

type launcherGameProvider struct {
	workDir string
}

func (p launcherGameProvider) Installed(_ context.Context, workspace string) (*lip.GameVersion, error) {
	if GameVersionFor == nil {
		return nil, nil
	}
	dir := workspace
	if dir == "" {
		dir = p.workDir
	}
	raw := strings.TrimSpace(GameVersionFor(dir))
	if raw == "" {
		return nil, nil
	}
	if gv, ok := lip.ParseGameVersion(raw); ok {
		return &gv, nil
	}
	return &lip.GameVersion{Build: raw}, nil
}

func (p launcherGameProvider) Install(_ context.Context, _ string, _ lip.GameVersion, _ string, _ lip.Reporter) error {
	return &lip.Error{
		Code:    lip.CodeGameVersionUnsupported,
		Message: "installing or changing the game version is managed by LeviLauncher",
	}
}
