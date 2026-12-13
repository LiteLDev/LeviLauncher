package mcservice

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/localcontent"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// ErrWorldExistsSkipped is the result of importing a world when a world of
// its name is in the instance already: the package engine records the
// world's content package but leaves the world there as it is.
const ErrWorldExistsSkipped = "ERR_WORLD_EXISTS_SKIPPED"

// ErrContentUnreadable is the error code of a mod, pack, add-on or world
// whose identity cannot be read to make its content package: its manifest
// (or level.dat) is missing or invalid.
const ErrContentUnreadable = "ERR_INVALID_MANIFEST"

// contentTypes are the asset types of the content packages of the kinds of
// import.
var contentTypes = map[types.ImportKind]pkgmodel.AssetType{
	types.ImportKindMod:   pkgmodel.AssetMcmod,
	types.ImportKindPack:  pkgmodel.AssetMcpack,
	types.ImportKindAddon: pkgmodel.AssetMcaddon,
	types.ImportKindWorld: pkgmodel.AssetMcworld,
}

// readLocalContent reads a mod, pack, add-on or world (a file or folder that
// is no LeviMC package; resimport.Classify) as its content package of
// levimc.internal, with an entry for the platform. The error is an error
// code.
func readLocalContent(path, platform string) (*localcontent.Package, string) {
	item := resimport.Classify(path)
	if item.Err != "" {
		return nil, item.Err
	}
	typ, ok := contentTypes[item.Kind]
	if !ok {
		return nil, "ERR_PKG_LOCAL_NOT_A_PACKAGE"
	}
	abs, err := filepath.Abs(item.Path)
	if err != nil {
		return nil, "ERR_PKG_LOCAL_NOT_FOUND"
	}
	c := localcontent.Content{Type: typ, Name: filepath.Base(abs)}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		c.Folder = true
		src, err := archive.NewDirectorySource(abs)
		if err != nil {
			return nil, "ERR_OPEN_ZIP"
		}
		c.Src = src
	} else {
		src, err := archive.OpenZipFile(abs)
		if err != nil {
			return nil, "ERR_OPEN_ZIP"
		}
		c.Src = src
	}
	if typ == pkgmodel.AssetMcmod {
		dir, code := resimport.ModManifestDir(abs)
		if code != "" {
			return nil, code
		}
		c.Dir = dir
	}
	p, err := localcontent.Read(c, platform)
	if err != nil {
		log.Printf("readLocalContent: %s: %v", abs, err)
		return nil, ErrContentUnreadable
	}
	return p, ""
}

// localContentArgument makes the content package of a mod, pack, add-on or
// world and stores its archive in the instance targetDir
// (.lip/local/<sha256>), returning the package argument that installs it
// and whether it is a world that is in the instance already (worldExists,
// with the player whose worlds get it, "" for the layout's).
func localContentArgument(targetDir, path, player string) (arg string, worldExists bool, code string) {
	p, code := readLocalContent(path, pkgmgr.WorkspacePlatform(targetDir))
	if code != "" {
		return "", false, code
	}
	if p.Type == pkgmodel.AssetMcworld {
		worldExists = worldOfPackageExists(targetDir, p, player)
	}
	stored, err := p.Store(targetDir)
	if err != nil {
		log.Printf("localContentArgument: storing %s in %s: %v", path, targetDir, err)
		return "", false, "ERR_WRITE_FILE"
	}
	return stored, worldExists, ""
}

// worldOfPackageExists reports whether the world of the content package of
// a world is in the worlds folder it installs to.
func worldOfPackageExists(targetDir string, p *localcontent.Package, player string) bool {
	layout := pkgBedrockLayout(targetDir, player)
	if layout == nil || layout.Worlds == "" {
		return false
	}
	_, levelName, ok, err := install.FindWorld(p.ContentSource())
	if err != nil || !ok {
		return false
	}
	dir := layout.Worlds + "/" + install.WorldName(levelName, p.Src())
	full := filepath.FromSlash(dir)
	if !filepath.IsAbs(full) {
		full = filepath.Join(targetDir, full)
	}
	_, statErr := os.Stat(full)
	return statErr == nil
}

// installLocalContent installs a mod, pack, add-on or world into an
// instance as its content package. The error is an error code; a world that
// is there already is ErrWorldExistsSkipped once its package is installed.
func installLocalContent(ctx context.Context, targetName, player, path string) string {
	targetDir, code := pkgResolveTargetDir(targetName)
	if code == "ERR_UWP_UNSUPPORTED_FEATURE" && !isModPath(path) {
		// A UWP instance holds no mods, but packs, add-ons and worlds go to
		// its shared game data like those of any other instance.
		targetDir, code = contentTargetDir(targetName)
	}
	if code != "" {
		return code
	}
	arg, worldExists, code := localContentArgument(targetDir, path, player)
	if code != "" {
		return code
	}
	if code := installArgument(pkgmgr.WithPlayer(ctx, player), targetName, targetDir, arg); code != "" {
		return code
	}
	if worldExists {
		return ErrWorldExistsSkipped
	}
	return ""
}

// IsLocalContentKind reports whether an import of the kind installs a
// content package (a mod, pack, add-on or world).
func IsLocalContentKind(kind types.ImportKind) bool {
	_, ok := contentTypes[kind]
	return ok
}

// isNotAPackage reports whether an error code of localPackageArgument says
// the path is no LeviMC package, which may still be content.
func isNotAPackage(code string) bool {
	return strings.EqualFold(code, "ERR_PKG_LOCAL_NOT_A_PACKAGE")
}

// isModPath reports whether a path picked for import is a mod.
func isModPath(path string) bool {
	return resimport.Classify(path).Kind == types.ImportKindMod
}

// contentTargetDir is the folder of an instance, whatever its kind: the
// package workspace of its content packages.
func contentTargetDir(targetName string) (string, string) {
	vdir, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vdir) == "" {
		return "", "ERR_ACCESS_VERSIONS_DIR"
	}
	name := strings.TrimSpace(targetName)
	dir := filepath.Join(vdir, name)
	if name == "" || !utils.DirExists(dir) {
		return "", "ERR_TARGET_NOT_FOUND"
	}
	return dir, ""
}

// UninstallLocalWorld removes the bookkeeping of a standalone local world
// before an explicit world deletion. Uninstalling a package alone preserves
// saves. Never uninstall a modpack or a different player's same-named world.
func UninstallLocalWorld(name, target string) string {
	dir, code := contentTargetDir(name)
	if code != "" {
		return code
	}
	return UninstallLocalWorldIn(dir, target)
}

// UninstallLocalWorldIn uses the instance already resolved by the CLI.
func UninstallLocalWorldIn(dir, target string) string {
	lf, exists, err := pkgfile.LoadWorkspace(dir)
	if err != nil {
		return "ERR_PKG_UNINSTALL_FAILED"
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
		if info, err := os.Lstat(world); err == nil && os.SameFile(selected, info) {
			return uninstallPackageByID(context.Background(), "UninstallLocalWorld", filepath.Base(dir), dir, id, id)
		}
	}
	return ""
}
