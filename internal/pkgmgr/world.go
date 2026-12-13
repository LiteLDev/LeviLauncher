package pkgmgr

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

// UninstallLocalWorld reverses adoption of a single standalone save. Its
// package owns no files. Running the general solver here would download
// unrelated mods just to discover their names. Use only the locked manifests.
func UninstallLocalWorld(dir, target string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	defer unlock()

	if _, err := os.Stat(filepath.Join(dir, txn.MetaDirectory)); os.IsNotExist(err) {
		return ""
	}
	mutex, err := txn.Lock(dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	defer mutex.Close()
	// A pending transaction owns the staged state. Never overwrite it.
	if txn.HasJournal(dir) {
		return "ERR_PKG_UNINSTALL_FAILED"
	}
	lf, exists, err := pkgfile.LoadWorkspace(dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	if !exists {
		return ""
	}
	selected, err := os.Lstat(target)
	if err != nil || !selected.IsDir() {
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
		if code := checkStandaloneWorld(lf, i, id); code != "" {
			return code
		}
		lf.Packages = slices.Delete(lf.Packages, i, i+1)
		if err := pkgfile.SaveWorkspace(dir, lf); err != nil {
			return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
		}
		break
	}
	return ""
}

func checkStandaloneWorld(lf *pkgmodel.LockFile, index int, id string) string {
	if !lf.Packages[index].Explicit {
		return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
	}
	for i := range lf.Packages {
		p := &lf.Packages[i]
		doc, err := pkgfile.Parse(p.Manifest)
		if err != nil {
			return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
		}
		entry := doc.SelectEntry(p.Variant, lf.Side, lf.Platform)
		if entry == nil {
			return "ERR_PKG_UNINSTALL_FAILED"
		}
		if i == index {
			// Only localcontent.makeManifest's single embedded world can
			// be detached without executing any other package operations.
			if lf.Side != pkgmodel.SideClient || p.Variant != "" || len(p.Files)+len(p.Overrides) != 0 ||
				len(entry.Assets) != 1 || entry.Assets[0].Type != pkgmodel.AssetMcworld || !entry.Assets[0].Embedded() ||
				entry.Modpack || len(entry.Deps)+len(entry.Purge)+len(entry.Hooks.PreUninstall)+len(entry.Hooks.PostUninstall) != 0 {
				return "ERR_PKG_UNINSTALL_FAILED"
			}
			continue
		}
		for _, dep := range entry.Deps {
			source, err := ref.Parse(dep.Key, false)
			if err != nil {
				return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
			}
			if ref.NamesEqual(source.Target, id) {
				return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
			}
		}
	}
	return ""
}
