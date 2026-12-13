package pkgmgr

import (
	"context"
	"os"
	"path/filepath"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
)

// UninstallLocalWorld only considers an existing record for the exact save.
// Running adoption here would archive unrelated saves (or even the save being
// deleted). Use the validated player instead of resolving the signed-in user.
func UninstallLocalWorld(dir, target, player string) string {
	ctx, cancel := normalizeCtx(WithPlayer(context.Background(), player))
	defer cancel()
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	defer unlock()

	lf, exists, err := pkgfile.LoadWorkspace(dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	if !exists {
		return ""
	}
	selected, err := os.Lstat(target)
	if err != nil {
		return "ERR_INVALID_PATH"
	}
	for i := range lf.Packages {
		p := &lf.Packages[i]
		id := install.LockedIdentity(p)
		if pkgmodel.ContentType(id) != pkgmodel.AssetMcworld || len(p.Worlds) != 1 {
			continue
		}
		world := filepath.FromSlash(p.Worlds[0])
		if !filepath.IsAbs(world) {
			world = filepath.Join(dir, world)
		}
		if info, err := os.Lstat(world); err != nil || !os.SameFile(selected, info) {
			continue
		}
		if !p.Explicit {
			return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
		}
		// Keep dependency resolution, workspace locking and journal recovery
		// in the engine. A dependency demotion must leave the save intact.
		result := ""
		err := callEngine(ctx, dir, logReporter{}, true, func(ctx context.Context, e packageEngine) error {
			if err := e.Uninstall(ctx, []string{id}, false, skipHooks(ctx), false); err != nil {
				return err
			}
			remaining, err := e.Packages(ctx)
			if err != nil {
				return err
			}
			for _, pkg := range remaining {
				if ref.NamesEqual(pkg.Identity, id) {
					result = "ERR_PKG_DEMOTED_TO_DEPENDENCY"
					if pkg.Explicit {
						result = "ERR_PKG_UNINSTALL_FAILED"
					}
					break
				}
			}
			return nil
		})
		if err != nil {
			return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
		}
		return result
	}
	return ""
}
