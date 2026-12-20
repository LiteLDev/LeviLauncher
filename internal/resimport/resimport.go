// Package resimport recognises the files and directories a user picks for
// import: LeviMC packages, mods and Minecraft content (worlds, packs and
// add-ons), so one import entry point takes any of them.
package resimport

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/content"
	"github.com/liteldev/LeviLauncher/internal/mods"
	"github.com/liteldev/LeviLauncher/internal/packages"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

const packageFileName = "lip.toml"

// Extensions are the file extensions an import accepts; directories are
// accepted too.
var Extensions = []string{".mcworld", ".mctemplate", ".mcpack", ".mcaddon", ".mcmod", ".mcmodpack", ".zip", ".toml", ".dll"}

// ErrUnsupported is the error code of a file or directory that is none of
// the importable kinds.
const ErrUnsupported = "ERR_UNSUPPORTED_FILE"

// ErrNotAModpack is the error code of a .mcmodpack file that is no modpack
// (IsMcmodpack): no ZIP archive, no lip.toml at its root, or a client entry
// without the "@modpack" dependency or the game dependency.
const ErrNotAModpack = "ERR_NOT_A_MODPACK"

// maxSkeletonEntry caps the size of a file whose content a directory
// skeleton keeps (manifests and nested .mcpack files).
const maxSkeletonEntry = 64 << 20

// IsImportExtension reports whether a file name has an importable extension,
// ignoring case.
func IsImportExtension(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range Extensions {
		if ext == e {
			return true
		}
	}
	return false
}

// Classify recognises one path. A .zip archive or a directory is, in this
// order, a LeviMC package (lip.toml at its root), a mod (a mod manifest), a
// world (level.dat), a pack or an add-on (pack manifests). A .mcmodpack file
// must be a modpack (IsMcmodpack); any other is rejected with
// ErrNotAModpack. The other extensions name their kind.
func Classify(p string) types.ImportItem {
	p = strings.TrimSpace(p)
	item := types.ImportItem{Path: p, Name: filepath.Base(p), Kind: types.ImportKindUnsupported}
	info, err := os.Stat(p)
	if p == "" || err != nil {
		item.Err = "ERR_FILE_NOT_FOUND"
		return item
	}
	if info.IsDir() {
		zr, err := dirSkeleton(p)
		if err != nil {
			item.Err = "ERR_OPEN_ZIP"
			return item
		}
		classifyArchive(&item, zr)
		if item.Kind == types.ImportKindLeviMC {
			item.Modpack = IsModpack(p)
		}
		return item
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".toml":
		item.Kind = types.ImportKindLeviMC
		item.Modpack = IsModpack(p)
	case ".dll":
		item.Kind = types.ImportKindDll
	case ".mcworld", ".mctemplate":
		// A world template imports as a world (Android does the same).
		item.Kind = types.ImportKindWorld
	case ".mcpack", ".mcaddon":
		item.Kind = types.ImportKindPack
		if strings.EqualFold(filepath.Ext(p), ".mcaddon") {
			item.Kind = types.ImportKindAddon
		}
		if zr, err := openZip(p); err == nil {
			item.Skin = archiveHasSkin(zr)
		} else {
			item.Err = "ERR_OPEN_ZIP"
		}
	case ".mcmod":
		zr, err := openZip(p)
		if err != nil {
			item.Kind = types.ImportKindMod
			item.Err = "ERR_OPEN_MOD_PACKAGE"
			return item
		}
		if archiveIsLeviMC(zr) {
			item.Kind = types.ImportKindLeviMC
			item.Modpack = IsModpack(p)
			return item
		}
		item.Kind = types.ImportKindMod
		if _, _, code := mods.ValidateModArchive(zr); code != "" {
			item.Err = code
		}
	case ".mcmodpack":
		zr, err := openZip(p)
		if err != nil {
			item.Err = "ERR_OPEN_ZIP"
			return item
		}
		if !archiveIsLeviMC(zr) || !IsMcmodpack(p) {
			item.Err = ErrNotAModpack
			return item
		}
		item.Kind = types.ImportKindLeviMC
		item.Modpack = true
	case ".zip":
		zr, err := openZip(p)
		if err != nil {
			item.Err = "ERR_OPEN_ZIP"
			return item
		}
		classifyArchive(&item, zr)
		if item.Kind == types.ImportKindLeviMC {
			item.Modpack = IsModpack(p)
		}
	default:
		item.Err = ErrUnsupported
	}
	return item
}

// ClassifyAll recognises each path in order.
func ClassifyAll(paths []string) []types.ImportItem {
	items := make([]types.ImportItem, 0, len(paths))
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		items = append(items, Classify(p))
	}
	return items
}

func classifyArchive(item *types.ImportItem, zr *zip.Reader) {
	if archiveIsLeviMC(zr) {
		item.Kind = types.ImportKindLeviMC
		return
	}
	if _, _, code := mods.ValidateModArchive(zr); code == "" {
		item.Kind = types.ImportKindMod
		return
	} else if mods.ArchiveLooksLikeMod(zr) {
		// A mod manifest that is broken fails as a mod; it is not content.
		item.Kind = types.ImportKindMod
		item.Err = code
		return
	}
	if archiveHasLevelDat(zr) {
		item.Kind = types.ImportKindWorld
		return
	}
	packs, nested := archivePacks(zr)
	switch {
	case packs == 1 && nested == 0:
		item.Kind = types.ImportKindPack
	case packs+nested > 0:
		item.Kind = types.ImportKindAddon
	default:
		item.Err = ErrUnsupported
		return
	}
	item.Skin = archiveHasSkin(zr)
}

// Load reads what an import installs: the file itself, or a directory packed
// into an in-memory ZIP archive.
func Load(p string) ([]byte, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return content.ZipDir(p)
	}
	return os.ReadFile(p)
}

// IsDir reports whether a path is an existing directory.
func IsDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func openZip(p string) (*zip.Reader, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return zip.NewReader(bytes.NewReader(data), int64(len(data)))
}

func normalizeEntry(name string) string {
	n := strings.ReplaceAll(strings.TrimSpace(name), `\`, "/")
	n = strings.TrimPrefix(n, "./")
	return strings.TrimPrefix(n, "/")
}

// ArchiveIsLeviMC reports whether a ZIP archive is a LeviMC package: it has
// lip.toml at its root, with entry names normalised (backslashes as slashes,
// a leading "./" or "/" dropped).
func ArchiveIsLeviMC(zr *zip.Reader) bool {
	return archiveIsLeviMC(zr)
}

func archiveIsLeviMC(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if normalizeEntry(f.Name) == packageFileName {
			return true
		}
	}
	return false
}

func archiveHasLevelDat(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() && strings.EqualFold(path.Base(normalizeEntry(f.Name)), "level.dat") {
			return true
		}
	}
	return false
}

func readManifest(f *zip.File) (packages.RawManifest, bool) {
	var mf packages.RawManifest
	rc, err := f.Open()
	if err != nil {
		return mf, false
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxSkeletonEntry))
	if err != nil {
		return mf, false
	}
	if json.Unmarshal(utils.JsonCompatBytes(b), &mf) != nil {
		return mf, false
	}
	return mf, true
}

// archivePacks counts the pack manifests (manifest.json with modules) and the
// nested .mcpack archives of an archive.
func archivePacks(zr *zip.Reader) (packs int, nested int) {
	for _, f := range zr.File {
		name := normalizeEntry(f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		switch {
		case strings.EqualFold(path.Ext(name), ".mcpack"):
			nested++
		case strings.EqualFold(path.Base(name), "manifest.json"):
			if mf, ok := readManifest(f); ok && len(mf.Modules) > 0 {
				packs++
			}
		}
	}
	return packs, nested
}

// archiveHasSkin reports whether an archive, or a .mcpack nested in it,
// holds a skin pack.
func archiveHasSkin(zr *zip.Reader) bool {
	for _, f := range zr.File {
		name := normalizeEntry(f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		switch {
		case strings.EqualFold(path.Base(name), "manifest.json"):
			if mf, ok := readManifest(f); ok {
				for _, m := range mf.Modules {
					if strings.EqualFold(strings.TrimSpace(m.Type), "skin_pack") {
						return true
					}
				}
			}
		case strings.EqualFold(path.Ext(name), ".mcpack"):
			rc, err := f.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(rc, maxSkeletonEntry))
			_ = rc.Close()
			if err == nil && content.IsMcpackSkinPack(b) {
				return true
			}
		}
	}
	return false
}

// dirSkeleton builds an in-memory ZIP archive with every regular file of a
// directory, keeping the content of only the files recognition reads
// (manifests, lip.toml and nested .mcpack archives), so even a large world
// is cheap to recognise.
func dirSkeleton(dir string) (*zip.Reader, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		base := strings.ToLower(d.Name())
		if base != "manifest.json" && base != packageFileName && !strings.HasSuffix(base, ".mcpack") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxSkeletonEntry {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
}

// ModpackPlatform is the platform of the client entries the launcher
// installs.
const ModpackPlatform = "win-x64"

// ReadPackage reads the package file of a LeviMC package: lip.toml at the
// root of a ZIP archive or a directory, or a .toml file itself.
func ReadPackage(p string) (*packagefile.Document, error) {
	var data []byte
	info, err := os.Stat(p)
	switch {
	case err != nil:
		return nil, err
	case info.IsDir():
		data, err = os.ReadFile(filepath.Join(p, packageFileName))
	case strings.EqualFold(filepath.Ext(p), ".toml"):
		data, err = os.ReadFile(p)
	default:
		var zr *zip.Reader
		if zr, err = openZip(p); err == nil {
			err = fs.ErrNotExist
			for _, f := range zr.File {
				if normalizeEntry(f.Name) == packageFileName {
					var rc io.ReadCloser
					if rc, err = f.Open(); err == nil {
						data, err = io.ReadAll(rc)
						rc.Close()
					}
					break
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return packagefile.Parse(data)
}

// ClientEntry is the client entry of the default variant of a package.
func ClientEntry(d *packagefile.Document) *packagefile.Entry {
	return d.SelectEntry("", "client", ModpackPlatform)
}

// EntryHasClientGame reports whether e declares a virtual dependency on the
// client game (github.com/LiteLDev/minecraft or legacy alias bds with empty
// build hint).
func EntryHasClientGame(e *packagefile.Entry) bool {
	if e == nil {
		return false
	}
	for _, dep := range e.Deps {
		if ck, err := ids.ClassifyDependency(dep.Key, dep.Range); err == nil &&
			ck.Kind == "virtual" && (ck.BuildHint == nil || *ck.BuildHint == "") {
			return true
		}
	}
	return false
}

// IsMcmodpack reports whether the path is what a .mcmodpack file must be: a
// LeviMC package whose client entry is that of a modpack ("@modpack") with
// a game dependency. A server entry is ignored.
func IsMcmodpack(p string) bool {
	d, err := ReadPackage(p)
	if err != nil {
		return false
	}
	e := ClientEntry(d)
	return e != nil && e.Modpack && EntryHasClientGame(e)
}

// IsModpack reports whether the path is a LeviMC package whose client entry
// is that of a modpack.
func IsModpack(p string) bool {
	d, err := ReadPackage(p)
	if err != nil {
		return false
	}
	e := ClientEntry(d)
	return e != nil && e.Modpack
}

// ModManifestDir is the directory of the manifest.json of the mod a mod
// file (.mcmod or .zip) or folder holds ("" for its root), as importing it
// takes it (mods.ValidateModArchive); otherwise an error code.
func ModManifestDir(p string) (string, string) {
	var zr *zip.Reader
	var err error
	if IsDir(p) {
		zr, err = dirSkeleton(p)
	} else {
		zr, err = openZip(p)
	}
	if err != nil {
		return "", "ERR_OPEN_MOD_PACKAGE"
	}
	dir, _, code := mods.ValidateModArchive(zr)
	return dir, code
}
