package mcservice

import (
	"archive/zip"
	"bufio"
	"context"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// ErrWorldExistsSkipped is the result of importing a world when a world of
// its name is in the instance already: the package engine records the world's
// content package but leaves the world there as it is.
const ErrWorldExistsSkipped = "ERR_WORLD_EXISTS_SKIPPED"

// ErrContentUnreadable is the error code of a mod, pack, add-on or world whose
// identity cannot be read to make its content package: its manifest (or
// level.dat) is missing or invalid.
const ErrContentUnreadable = "ERR_INVALID_MANIFEST"

var contentKinds = map[types.ImportKind]bool{
	types.ImportKindMod:   true,
	types.ImportKindPack:  true,
	types.ImportKindAddon: true,
	types.ImportKindWorld: true,
}

// localContentArgument reads a mod, pack, add-on or world as a content package
// via lip SDK engine.ReadLocal and stores its archive in targetDir
// (.lip/local/<sha256>), returning the package argument that installs it and
// whether it is a world that is in the instance already.
func localContentArgument(ctx context.Context, targetDir, filePath, player string) (arg string, worldExists bool, code string) {
	item := resimport.Classify(filePath)
	if item.Err != "" {
		return "", false, item.Err
	}
	if !contentKinds[item.Kind] {
		return "", false, "ERR_PKG_LOCAL_NOT_A_PACKAGE"
	}
	abs, err := filepath.Abs(item.Path)
	if err != nil {
		return "", false, "ERR_PKG_LOCAL_NOT_FOUND"
	}
	readPath := abs
	if item.Kind == types.ImportKindMod {
		dir, c := resimport.ModManifestDir(abs)
		if c != "" {
			return "", false, c
		}
		if dir != "" {
			staged, cleanup, err := stageModSubdir(abs, dir)
			if err != nil {
				log.Printf("readLocalContent: stage %s (%s): %v", abs, dir, err)
				return "", false, ErrContentUnreadable
			}
			defer cleanup()
			readPath = staged
		}
	}
	p, err := pkgmgr.ReadLocalPackage(ctx, targetDir, readPath)
	if err != nil {
		log.Printf("readLocalContent: %s: %v", abs, err)
		return "", false, ErrContentUnreadable
	}
	if p.Type == "mcworld" {
		worldExists = worldOfPathExists(targetDir, abs, player)
	}
	stored, err := pkgmgr.StoreLocalPackage(ctx, targetDir, p)
	if err != nil {
		log.Printf("localContentArgument: storing %s in %s: %v", filePath, targetDir, err)
		return "", false, "ERR_WRITE_FILE"
	}
	return stored, worldExists, ""
}

// worldOfPathExists reports whether the world archive or directory at abs
// maps to a world folder that already exists in targetDir's worlds directory.
func worldOfPathExists(targetDir, abs, player string) bool {
	layout := pkgBedrockLayout(targetDir, player)
	if layout == nil || layout.Worlds == "" {
		return false
	}
	levelName, ok := readWorldLevelName(abs)
	if !ok {
		return false
	}
	name := cleanWorldName(levelName)
	if name == "" {
		base := filepath.Base(abs)
		ext := filepath.Ext(base)
		name = cleanWorldName(strings.TrimSuffix(base, ext))
	}
	if name == "" {
		name = "world"
	}
	dir := layout.Worlds + "/" + name
	full := filepath.FromSlash(dir)
	if !filepath.IsAbs(full) {
		full = filepath.Join(targetDir, full)
	}
	_, statErr := os.Stat(full)
	return statErr == nil
}

func cleanWorldName(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\uFEFF"))
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	return strings.TrimRight(strings.TrimSpace(s), ". ")
}

func readWorldLevelName(abs string) (string, bool) {
	info, err := os.Stat(abs)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		var bestDir string
		bestDepth := -1
		_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.EqualFold(d.Name(), "level.dat") {
				return nil
			}
			rel, err := filepath.Rel(abs, filepath.Dir(p))
			if err != nil {
				return nil
			}
			depth := 0
			if rel != "." {
				depth = strings.Count(filepath.ToSlash(rel), "/") + 1
			}
			if bestDepth < 0 || depth < bestDepth || (depth == bestDepth && rel < bestDir) {
				bestDepth = depth
				bestDir = filepath.Dir(p)
			}
			return nil
		})
		if bestDepth < 0 {
			return "", false
		}
		if f, err := os.Open(filepath.Join(bestDir, "levelname.txt")); err == nil {
			defer f.Close()
			line, _ := bufio.NewReader(f).ReadString('\n')
			return line, true
		}
		return "", true
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return "", false
	}
	defer zr.Close()
	bestPrefix := ""
	bestDepth := -1
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(strings.TrimPrefix(strings.ReplaceAll(f.Name, `\`, "/"), "./"), "/")
		if !strings.EqualFold(path.Base(norm), "level.dat") {
			continue
		}
		dir := path.Dir(norm)
		depth := 0
		prefix := ""
		if dir != "." {
			depth = strings.Count(dir, "/") + 1
			prefix = dir + "/"
		}
		if bestDepth < 0 || depth < bestDepth || (depth == bestDepth && prefix < bestPrefix) {
			bestDepth = depth
			bestPrefix = prefix
		}
	}
	if bestDepth < 0 {
		return "", false
	}
	want := bestPrefix + "levelname.txt"
	for _, f := range zr.File {
		norm := strings.TrimPrefix(strings.TrimPrefix(strings.ReplaceAll(f.Name, `\`, "/"), "./"), "/")
		if strings.EqualFold(norm, want) {
			if rc, err := f.Open(); err == nil {
				line, _ := bufio.NewReader(rc).ReadString('\n')
				_ = rc.Close()
				return line, true
			}
		}
	}
	return "", true
}

func installLocalContent(ctx context.Context, targetName, player, path string) string {
	targetDir, code := pkgResolveTargetDir(targetName)
	if code == "ERR_UWP_UNSUPPORTED_FEATURE" && !isModPath(path) {
		targetDir, code = contentTargetDir(targetName)
	}
	if code != "" {
		return code
	}
	// Adopt unmanaged content before staging the new archive into .lip/local/
	// so Adopt's pruneLocal pass does not delete the newly staged archive
	// before InstallPackages reads it.
	pkgmgr.AdoptContent(pkgmgr.WithPlayer(ctx, player), targetDir)
	arg, worldExists, code := localContentArgument(ctx, targetDir, path, player)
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

func IsLocalContentKind(kind types.ImportKind) bool {
	return contentKinds[kind]
}

func isNotAPackage(code string) bool {
	return strings.EqualFold(code, "ERR_PKG_LOCAL_NOT_A_PACKAGE")
}

func isModPath(path string) bool {
	return resimport.Classify(path).Kind == types.ImportKindMod
}

// stageModSubdir materializes a mod whose manifest.json sits in a subdirectory
// dir inside abs (a directory or ZIP archive) with manifest.json at its root so
// engine.ReadLocal reads it per prot/lip-package.7.scd.
func stageModSubdir(abs, dir string) (string, func(), error) {
	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return filepath.Join(abs, filepath.FromSlash(dir)), func() {}, nil
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return "", nil, err
	}
	defer zr.Close()
	tmpDir, err := os.MkdirTemp("", "levi-mcmod-*")
	if err != nil {
		return "", nil, err
	}
	outPath := filepath.Join(tmpDir, filepath.Base(abs))
	if !strings.EqualFold(filepath.Ext(outPath), ".mcmod") {
		outPath += ".mcmod"
	}
	out, err := os.Create(outPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	zw := zip.NewWriter(out)
	prefix := strings.Trim(dir, "/") + "/"
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(strings.TrimPrefix(strings.ReplaceAll(f.Name, `\`, "/"), "./"), "/")
		if !strings.HasPrefix(norm, prefix) {
			continue
		}
		rel := strings.TrimPrefix(norm, prefix)
		if rel == "" {
			continue
		}
		w, err := zw.Create(rel)
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			_ = os.RemoveAll(tmpDir)
			return "", nil, err
		}
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			_ = os.RemoveAll(tmpDir)
			return "", nil, err
		}
		_, copyErr := io.Copy(w, rc)
		_ = rc.Close()
		if copyErr != nil {
			_ = zw.Close()
			_ = out.Close()
			_ = os.RemoveAll(tmpDir)
			return "", nil, copyErr
		}
	}
	if err := zw.Close(); err != nil {
		_ = out.Close()
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	if err := out.Close(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	return outPath, func() { _ = os.RemoveAll(tmpDir) }, nil
}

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
	return pkgmgr.UninstallLocalWorld(dir, target)
}

// UninstallLocalPack removes the bookkeeping of a standalone local pack
// before an explicit deletion of its folder. A pack of an add-on keeps its
// record: deleting one folder doesn't remove the add-on.
func UninstallLocalPack(name, target string) string {
	dir, code := contentTargetDir(name)
	if code != "" {
		return code
	}
	return pkgmgr.UninstallLocalPack(dir, target)
}
