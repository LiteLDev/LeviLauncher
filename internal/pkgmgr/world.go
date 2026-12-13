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
	return detachLocalContent(dir, target, pkgmodel.AssetMcworld)
}

// UninstallLocalPack detaches a standalone local pack, or an add-on whose
// last folder this deletion takes, before the folder is deleted.
func UninstallLocalPack(dir, target string) string {
	return detachLocalContent(dir, target, pkgmodel.AssetMcpack, pkgmodel.AssetMcaddon)
}

func detachLocalContent(dir, target string, kinds ...pkgmodel.AssetType) string {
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
		kind := pkgmodel.ContentType(id)
		if !slices.Contains(kinds, kind) {
			continue
		}
		if kind == pkgmodel.AssetMcworld {
			if len(p.Worlds) != 1 || len(p.Files) != 0 {
				continue
			}
			info, err := os.Lstat(contentPath(dir, p.Worlds[0]))
			if err != nil || !os.SameFile(selected, info) {
				continue
			}
		} else if len(p.Worlds) != 0 || !removesPackContent(dir, target, p.Files) {
			continue
		}
		if code := checkStandaloneContent(lf, i, id, kind); code != "" {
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

// contentPath is the path of a file the state records, absolute or relative
// to the workspace.
func contentPath(dir, file string) string {
	path := filepath.FromSlash(file)
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// removesPackContent reports whether deleting the pack folder takes the
// package's content with it: the folder holds some of its files and every
// other file is gone already, as when the other folders of an add-on were
// deleted first.
func removesPackContent(dir, target string, files []string) bool {
	deletes := false
	var outside []string
	for _, file := range files {
		path := contentPath(dir, file)
		rel, err := filepath.Rel(target, path)
		if err == nil && filepath.IsLocal(rel) {
			deletes = true
			continue
		}
		outside = append(outside, path)
	}
	// A folder of no file of the package is no reason to look at its others.
	if !deletes {
		return false
	}
	for _, path := range outside {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func checkStandaloneContent(lf *pkgmodel.LockFile, index int, id string, kind pkgmodel.AssetType) string {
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
			// Only localcontent.makeManifest's single embedded asset can
			// be detached without executing any other package operations.
			if lf.Side != pkgmodel.SideClient || p.Variant != "" || len(p.Overrides) != 0 ||
				len(entry.Assets) != 1 || entry.Assets[0].Type != kind || !entry.Assets[0].Embedded() ||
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
