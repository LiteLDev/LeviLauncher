//go:build darwin

package pkgmgr

import (
	"github.com/liteldev/LeviLauncher/internal/gameruntime"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
)

func configureHostEngine(options *engine.Options) {
	options.Platform = "win-x64"
	options.RunCommand = gameruntime.RunHook
}
