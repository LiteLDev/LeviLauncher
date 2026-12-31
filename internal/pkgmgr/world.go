package pkgmgr

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

// UninstallLocalWorld reverses adoption of a single standalone save. Its
// package owns no files. Detach it without running the general solver or
// opening unrelated remote packages.
func UninstallLocalWorld(dir, target string) string {
	return detachLocalContent(dir, target, "mcworld")
}

// UninstallLocalPack detaches a standalone local pack, or an add-on whose
// last folder this deletion takes, before the folder is deleted.
func UninstallLocalPack(dir, target string) string {
	return detachLocalContent(dir, target, "mcpack", "mcaddon")
}

func detachLocalContent(dir, target string, kinds ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	defer unlock()

	statePath := filepath.Join(dir, filepath.FromSlash(packagefile.StateFileName))
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		return ""
	}
	// A pending transaction owns the staged state. Never overwrite it.
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(packagefile.JournalFileName))); err == nil {
		return "ERR_PKG_UNINSTALL_FAILED"
	}
	sf, err := packagefile.ReadState(dir)
	if err != nil {
		return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}
	if sf == nil {
		return ""
	}
	selected, err := os.Lstat(target)
	if err != nil || !selected.IsDir() {
		return "ERR_INVALID_PATH"
	}
	for i := range sf.Packages {
		p := &sf.Packages[i]
		if p.Manifest == nil {
			continue
		}
		id := ids.Identity(p.Manifest.ID, p.Variant)
		kind := localContentType(id)
		if !slices.Contains(kinds, kind) {
			continue
		}
		worlds := ReadWorldsFromAssetData(p.AssetData)
		if kind == "mcworld" {
			if len(worlds) != 1 || len(p.Files) != 0 {
				continue
			}
			info, err := os.Lstat(contentPath(dir, worlds[0]))
			if err != nil || !os.SameFile(selected, info) {
				continue
			}
		} else if len(worlds) != 0 || !removesPackContent(dir, target, p.Files) {
			continue
		}
		if code := checkStandaloneContent(sf, i, id, kind); code != "" {
			return code
		}
		eng, err := engine.Open(dir, engine.EngineOptions{
			Side:               sf.Side,
			Platform:           sf.Platform,
			LegacyRoleVariants: true,
			ProtectedDirs:      []string{modsDirName},
		}, host.Host{
			Reporter:       logReporter{},
			ConfigProvider: liphost.NewConfigProvider(),
			Environment:    liphost.NewEnvironment(liphost.PackageCacheDir(), nil),
		})
		if err != nil {
			return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
		}
		uninstallErr := eng.Uninstall(ctx, []string{id}, engine.OperationOptions{NoDependencies: true})
		_ = eng.Close()
		if uninstallErr != nil {
			return ErrorResult("ERR_PKG_UNINSTALL_FAILED", uninstallErr)
		}
		break
	}
	return ""
}

func localContentType(id string) string {
	lower := strings.ToLower(id)
	rest, ok := strings.CutPrefix(lower, "levimc.internal/")
	if !ok {
		return ""
	}
	typ, key, ok := strings.Cut(rest, "/")
	if !ok || key == "" || strings.Contains(key, "/") {
		return ""
	}
	switch typ {
	case "mcmod", "mcpack", "mcaddon", "mcworld":
		return typ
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

func checkStandaloneContent(sf *packagefile.StateFile, index int, id, kind string) string {
	if !sf.Packages[index].Explicit {
		return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
	}
	for i := range sf.Packages {
		p := &sf.Packages[i]
		if p.Manifest == nil {
			return "ERR_PKG_UNINSTALL_FAILED"
		}
		entry := p.Manifest.SelectEntry(p.Variant, sf.Side, sf.Platform)
		if entry == nil {
			return "ERR_PKG_UNINSTALL_FAILED"
		}
		if i == index {
			// Only a standalone local content package with a single embedded asset can
			// be detached without executing any other package operations.
			if sf.Side != "client" || p.Variant != "" || len(p.Overrides) != 0 ||
				len(entry.Assets) != 1 || entry.Assets[0].Type != kind ||
				entry.Assets[0].Src == nil || *entry.Assets[0].Src == "" ||
				entry.Modpack || len(entry.Deps)+len(entry.Purge)+len(entry.Hooks.PreUninstall)+len(entry.Hooks.PostUninstall) != 0 {
				return "ERR_PKG_UNINSTALL_FAILED"
			}
			continue
		}
		for _, dep := range entry.Deps {
			classified, err := ids.ClassifyDependency(dep.Key, dep.Range)
			if err != nil {
				return ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
			}
			if classified.ID != nil && ids.PackageKey(*classified.ID) == ids.PackageKey(id) {
				return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
			}
		}
	}
	return ""
}
