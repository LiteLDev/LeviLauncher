package pkgmgr

import (
	"context"
	"strings"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/versions"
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

func (p launcherGameProvider) Installed(_ context.Context, workspace string) (*versions.GameVersion, error) {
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
	if gv, ok := versions.ParseGame(raw); ok {
		return &gv, nil
	}
	return &versions.GameVersion{Build: raw}, nil
}

func (p launcherGameProvider) Install(_ context.Context, _ string, _ versions.GameVersion, _ string, _ host.Reporter) error {
	return &lip.Error{
		Code:    lip.CodeGameVersionUnsupported,
		Message: "installing or changing the game version is managed by LeviLauncher",
	}
}
