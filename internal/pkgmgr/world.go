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

// UninstallLocalPack detaches only a standalone pack owned entirely by the
// selected directory. A single pack inside an add-on isn't the whole add-on.
func UninstallLocalPack(dir, target string) string {
	return detachLocalContent(dir, target, pkgmodel.AssetMcpack)
}

func detachLocalContent(dir, target string, kind pkgmodel.AssetType) string {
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
		if pkgmodel.ContentType(id) != kind {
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
		} else if len(p.Worlds) != 0 || !ownsPackDirectory(dir, target, p.Files) {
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

// ownsPackDirectory reports whether every file of a package is in the pack
// folder and the folder holds its manifest: a pack beside others of an
// add-on isn't the whole add-on.
func ownsPackDirectory(dir, target string, files []string) bool {
	manifest := false
	for _, file := range files {
		rel, err := filepath.Rel(target, contentPath(dir, file))
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return false
		}
		if rel == "manifest.json" {
			manifest = true
		}
	}
	return manifest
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
