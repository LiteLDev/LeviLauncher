package mcservice

import (
	"os"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/gameruntime"
)

func gdkRoamingAppData() string {
	if override := strings.TrimSpace(os.Getenv("APPDATA")); override != "" {
		return override
	}
	return gameruntime.RoamingAppDataDir()
}
