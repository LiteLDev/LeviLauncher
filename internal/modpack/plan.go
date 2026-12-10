package modpack

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// LeviLaminaID is the package id of the loader, whose dependency makes an
// exported pack a modpack.
const LeviLaminaID = "github.com/LiteLDev/LeviLamina"

// ClientGameID is the client game (lip-package(7), "The client game"): a
// modpack depends on it, its game dependency, and also on LeviLamina when it
// needs the loader; a dependency on either makes a package a modpack that
// sets up a new instance (mcservice.PrepareModpackImport).
const ClientGameID = pkgmodel.ClientGameID

// Kind is what an item of a plan is.
type Kind string

const (
	// KindDependency is a package installed from outside the instance,
	// exported as an exact-version dependency.
	KindDependency Kind = "dependency"
	// KindConfig is the configuration files of a mod of a package.
	KindConfig Kind = "config"
	// KindWorld is a world that no package installed.
	KindWorld Kind = "world"
	// KindBehaviorPack, KindResourcePack and KindSkinPack are packs that no
	// package installed.
	KindBehaviorPack Kind = "behaviorPack"
	KindResourcePack Kind = "resourcePack"
	KindSkinPack     Kind = "skinPack"
	// KindMod is a mod folder that no package installed.
	KindMod Kind = "mod"
	// KindLocalPackage is the files of a package installed from a local file.
	KindLocalPackage Kind = "localPackage"
)

// Item is one thing an export can share.
type Item struct {
	// ID identifies the item in a selection, e.g. "world:My World".
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// Name is the name to show: the package id, world or pack name, or mod
	// folder.
	Name string `json:"name"`
	// Detail is the version of a dependency or pack, or the folder of a
	// world.
	Detail string `json:"detail,omitempty"`
	// Size is the size in bytes of the files put into the archive; 0 for a
	// dependency.
	Size int64 `json:"size"`
	// Files are the workspace-relative files put into the archive, for
	// configuration and local packages.
	Files []string `json:"files,omitempty"`
	// Required is true for an item that cannot be left out: a dependency.
	Required bool `json:"required"`

	// Owner is, for configuration, the dependency item of the package whose
	// mod it configures; leaving that dependency out leaves it out.
	Owner string `json:"owner,omitempty"`

	dir string       // the source folder of a world, pack or mod
	dep pkgmodel.Dep // the dependency of a KindDependency item
}

// Plan is what exporting an instance shares.
type Plan struct {
	Items []Item `json:"items"`
	// Modpack is whether the pack is a modpack that sets up a new instance:
	// the instance has LeviLamina, which the pack depends on. A pack without
	// it is content any instance can take.
	Modpack bool `json:"modpack"`
	// LeviLamina is the version of LeviLamina the pack depends on.
	LeviLamina string `json:"leviLamina,omitempty"`
	// Game is the range of the dependency of a modpack on the client game,
	// its game dependency: the version a.b.c of the game of the instance
	// (Source.GameVersion); "" when that is unknown.
	Game string `json:"game,omitempty"`
}

// Source is the instance an export reads.
type Source struct {
	// InstanceDir is the instance folder, the package workspace.
	InstanceDir string
	// Lock is the package state of the instance; nil when it has none.
	Lock *pkgmodel.LockFile
	// Platform is the platform of the exported entry, e.g. "win-x64".
	Platform string
	// GameVersion is the game version of the instance ("1.21.130.3"), which
	// a modpack depends on as the client game.
	GameVersion string
	// BehaviorPacks, ResourcePacks and SkinPacks are the shared pack
	// folders; WorldsDir is the worlds folder of the exported player. A
	// folder that is "" is not exported.
	BehaviorPacks, ResourcePacks, SkinPacks, WorldsDir string
}

// BuildPlan reads what exporting the instance shares.
func BuildPlan(src Source) (*Plan, error) {
	plan := &Plan{}
	remoteFiles := map[string]bool{}  // folded workspace-relative files of remote packages
	remoteWorlds := map[string]bool{} // folded world folders of remote packages
	localFiles := map[string]bool{}   // folded files of local packages
	var locals []*pkgmodel.LockedPackage
	remotes := map[string]*pkgmodel.LockedPackage{} // by folded id
	fileOwner := map[string]string{}                // folded file -> identity of its remote package
	var packages []pkgmodel.LockedPackage
	if src.Lock != nil {
		packages = src.Lock.Packages
	}
	for i := range packages {
		p := &packages[i]
		if isLocal(p) {
			locals = append(locals, p)
			for _, f := range p.Files {
				localFiles[fold(f)] = true
			}
			continue
		}
		remotes[fold(lockedID(p))] = p
		for _, f := range p.Files {
			remoteFiles[fold(f)] = true
			fileOwner[fold(f)] = install.LockedIdentity(p)
		}
		for _, w := range p.Worlds {
			remoteWorlds[fold(strings.TrimSuffix(w, "/"))] = true
		}
	}

	// Dependencies: every explicit remote package, and the remote packages a
	// local package depends on, each at its installed version.
	pinned := map[string]bool{}
	pin := func(p *pkgmodel.LockedPackage) {
		identity := install.LockedIdentity(p)
		if pinned[fold(identity)] {
			return
		}
		pinned[fold(identity)] = true
		version := install.LockedVersion(p)
		loader := strings.EqualFold(lockedID(p), LeviLaminaID)
		plan.Items = append(plan.Items, Item{
			ID: "dependency:" + identity, Kind: KindDependency, Name: displayIdentity(identity), Detail: version,
			Required: loader, dep: pkgmodel.Dep{Key: identity, Range: version},
		})
		if loader {
			plan.Modpack = true
			plan.LeviLamina = version
		}
	}
	for i := range packages {
		if p := &packages[i]; p.Explicit && !isLocal(p) {
			pin(p)
		}
	}
	for _, p := range locals {
		for _, d := range localDeps(p, src.Platform) {
			id := d
			if k := strings.IndexByte(id, '#'); k >= 0 {
				id = id[:k]
			}
			if r, ok := remotes[fold(id)]; ok {
				pin(r)
			}
		}
	}
	// LeviLamina is a dependency even when only a mod needed it.
	if r, ok := remotes[fold(LeviLaminaID)]; ok {
		pin(r)
	}
	sort.SliceStable(plan.Items, func(i, j int) bool {
		return depOrder(plan.Items[i].Name) < depOrder(plan.Items[j].Name)
	})
	if plan.Modpack {
		plan.Game, _, _ = pkgmodel.ClientGameVersions(src.GameVersion)
	}

	rel := func(abs string) string {
		r, err := filepath.Rel(src.InstanceDir, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return ""
		}
		return filepath.ToSlash(r)
	}
	ownedDir := func(set map[string]bool, relDir string) bool {
		if relDir == "" {
			return false
		}
		prefix := fold(relDir) + "/"
		for f := range set {
			if strings.HasPrefix(f, prefix) {
				return true
			}
		}
		return false
	}

	// Mods: a folder of a package has its configuration exported; a folder
	// no package installed is exported whole.
	modsDir := filepath.Join(src.InstanceDir, "mods")
	for _, folder := range subdirs(modsDir) {
		dir := filepath.Join(modsDir, folder)
		relDir := "mods/" + folder
		if ownedDir(remoteFiles, relDir) || ownedDir(localFiles, relDir) {
			configs := ModConfigFiles(dir)
			if len(configs) == 0 {
				continue
			}
			item := Item{ID: "config:" + folder, Kind: KindConfig, Name: folder}
			prefix := fold(relDir) + "/"
			for f, owner := range fileOwner {
				if strings.HasPrefix(f, prefix) && pinned[fold(owner)] {
					item.Owner = "dependency:" + owner
					break
				}
			}
			for _, c := range configs {
				item.Files = append(item.Files, relDir+"/"+c)
				item.Size += fileSize(filepath.Join(dir, filepath.FromSlash(c)))
			}
			plan.Items = append(plan.Items, item)
			continue
		}
		plan.Items = append(plan.Items, Item{
			ID: "mod:" + folder, Kind: KindMod, Name: folder, Detail: modVersion(dir),
			Size: dirSize(dir), dir: dir,
		})
	}

	// Local packages: their files, but not configuration (above).
	for _, p := range locals {
		identity := install.LockedIdentity(p)
		item := Item{ID: "localPackage:" + identity, Kind: KindLocalPackage, Name: displayIdentity(identity),
			Detail: install.LockedVersion(p)}
		for _, f := range p.Files {
			if IsConfigPath(f) || strings.HasPrefix(f, pkgmodel.MetaDir+"/") {
				continue
			}
			size := fileSize(filepath.Join(src.InstanceDir, filepath.FromSlash(f)))
			if size < 0 {
				continue // gone
			}
			item.Files = append(item.Files, f)
			item.Size += size
		}
		if len(item.Files) > 0 {
			plan.Items = append(plan.Items, item)
		}
	}

	// Packs and worlds that no package installed.
	for _, packs := range []struct {
		dir  string
		kind Kind
	}{{src.BehaviorPacks, KindBehaviorPack}, {src.ResourcePacks, KindResourcePack}, {src.SkinPacks, KindSkinPack}} {
		if packs.dir == "" {
			continue
		}
		for _, folder := range subdirs(packs.dir) {
			dir := filepath.Join(packs.dir, folder)
			r := rel(dir)
			if ownedDir(remoteFiles, r) || ownedDir(localFiles, r) || !isFile(filepath.Join(dir, "manifest.json")) {
				continue
			}
			name, version := packHeader(dir)
			if name == "" {
				name = folder
			}
			plan.Items = append(plan.Items, Item{
				ID: string(packs.kind) + ":" + folder, Kind: packs.kind, Name: name, Detail: version,
				Size: dirSize(dir), dir: dir,
			})
		}
	}
	if src.WorldsDir != "" {
		for _, folder := range subdirs(src.WorldsDir) {
			dir := filepath.Join(src.WorldsDir, folder)
			if r := rel(dir); r != "" && remoteWorlds[fold(r)] || !isFile(filepath.Join(dir, "level.dat")) {
				continue
			}
			name := levelName(dir)
			if name == "" {
				name = folder
			}
			plan.Items = append(plan.Items, Item{
				ID: "world:" + folder, Kind: KindWorld, Name: name, Detail: folder,
				Size: dirSize(dir), dir: dir,
			})
		}
	}
	return plan, nil
}

// depOrder puts LeviLamina first among the dependencies.
func depOrder(name string) int {
	if strings.EqualFold(strings.SplitN(name, "#", 2)[0], LeviLaminaID) {
		return 0
	}
	return 1
}

func isLocal(p *pkgmodel.LockedPackage) bool {
	return strings.HasPrefix(strings.ToLower(p.Ref), "file:")
}

func lockedID(p *pkgmodel.LockedPackage) string {
	return strings.SplitN(install.LockedIdentity(p), "#", 2)[0]
}

// localDeps are the dependency keys of the client entry of a local package.
func localDeps(p *pkgmodel.LockedPackage, platform string) []string {
	parsed, err := pkgfile.Parse(p.Manifest)
	if err != nil {
		return nil
	}
	entry := parsed.SelectEntry(p.Variant, pkgmodel.SideClient, platform)
	if entry == nil {
		return nil
	}
	keys := make([]string, 0, len(entry.Deps))
	for _, d := range entry.Deps {
		keys = append(keys, d.Key)
	}
	return keys
}

func fold(s string) string { return strings.ToLower(s) }

func subdirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// fileSize is the size of a regular file, or -1 when there is none.
func fileSize(p string) int64 {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return -1
	}
	return info.Size()
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// levelName is the first line of the levelname.txt of a world.
func levelName(dir string) string {
	f, err := os.Open(filepath.Join(dir, "levelname.txt"))
	if err != nil {
		return ""
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadString('\n')
	return strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
}

// packHeader is the header.name and header.version of the manifest.json of a
// pack.
func packHeader(dir string) (name, version string) {
	obj := readLenientObject(filepath.Join(dir, "manifest.json"))
	header, _ := memberObject(obj, "header")
	name, _ = memberString(header, "name")
	return name, versionText(header)
}

// modVersion is the "version" of the manifest.json of a mod.
func modVersion(dir string) string {
	v, _ := memberString(readLenientObject(filepath.Join(dir, "manifest.json")), "version")
	return v
}

func readLenientObject(p string) *doc.Object {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	v, err := install.ParseLenientJSON(b)
	if err != nil {
		return nil
	}
	obj, _ := v.(*doc.Object)
	return obj
}

func memberObject(obj *doc.Object, key string) (*doc.Object, bool) {
	if obj == nil {
		return nil, false
	}
	v, ok := obj.Get(key)
	if !ok {
		return nil, false
	}
	o, ok := v.(*doc.Object)
	return o, ok
}

func memberString(obj *doc.Object, key string) (string, bool) {
	if obj == nil {
		return "", false
	}
	v, ok := obj.Get(key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// versionText is header.version, a string or an array of numbers, as text.
func versionText(header *doc.Object) string {
	if header == nil {
		return ""
	}
	v, ok := header.Get("version")
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, n := range t {
			if i, ok := doc.IntegerMember(n); ok {
				parts = append(parts, strconv.FormatInt(i, 10))
			}
		}
		return strings.Join(parts, ".")
	}
	return ""
}

// displayIdentity is an identity as the launcher shows it (as
// modindex.DisplayIdentity, which this package cannot import): a tooth.json's
// legacy client variant as the variant the catalogue folds it into,
// "<id>#client" as "<id>", "<id>#client_<y>" as "<id>#<y>". The dependency
// key written keeps the identity.
func displayIdentity(identity string) string {
	id, variant, found := strings.Cut(identity, "#")
	switch {
	case !found:
		return identity
	case variant == "client":
		return id
	case strings.HasPrefix(variant, "client_") && len(variant) > len("client_"):
		return id + "#" + strings.TrimPrefix(variant, "client_")
	}
	return identity
}
