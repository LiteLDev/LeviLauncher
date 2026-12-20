package modpack

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
)

// LeviLaminaID is the package id of the loader, an optional dependency of an
// exported modpack.
const LeviLaminaID = "github.com/LiteLDev/LeviLamina"

const (
	minecraftID = "github.com/LiteLDev/minecraft"
	modpackKey  = "@modpack"
	sideClient  = "client"
	metaDir     = ".lip"
)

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
	// KindMod is a mod folder that no package installed, or a mod
	// imported as its content package.
	KindMod Kind = "mod"
	// KindAddon is an add-on imported as its content package.
	KindAddon Kind = "addon"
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

	dir string                 // the source folder of a world, pack or mod
	dep packagefile.Dependency // the dependency of a KindDependency item
	// archive and src are, for a content package of levimc.internal, its
	// archive in the instance (.lip/local/<sha256>) and the path in it of
	// its embedded asset, which the export embeds as it is (unless dir is
	// set: a world is exported as it is now).
	archive, src string
}

// Plan is what exporting an instance shares. Every export is a modpack
// ("@modpack") whose game dependency (github.com/LiteLDev/minecraft) is the
// game version of the instance, with LeviLamina when the instance has it.
type Plan struct {
	Items []Item `json:"items"`
	// Game is the version of the game dependency, the game version of the
	// instance as a SemVer version (Source.Game).
	Game string `json:"game"`
	// LeviLamina is the version of LeviLamina the pack depends on, "" when
	// the instance has none.
	LeviLamina string `json:"leviLamina,omitempty"`
}

// Source is the instance an export reads.
type Source struct {
	// InstanceDir is the instance folder, the package workspace.
	InstanceDir string
	// Lock is the package state of the instance; nil when it has none.
	Lock *packagefile.StateFile
	// Platform is the platform of the exported entry, e.g. "win-x64".
	Platform string
	// Game is the game version of the instance as a SemVer version a.b.c,
	// the version of the game dependency of the export; an export without one
	// fails with ErrNoGameVersion.
	Game string
	// BehaviorPacks, ResourcePacks and SkinPacks are the shared pack
	// folders; WorldsDir is the worlds folder of the exported player. A
	// folder that is "" is not exported.
	BehaviorPacks, ResourcePacks, SkinPacks, WorldsDir string
}

// BuildPlan reads what exporting the instance shares. Mods, packs, add-ons
// and worlds, whether no package installed them or they are content
// packages of levimc.internal (imported by hand), are embedded as assets of
// their type ("mcmod", "mcpack", "mcaddon", "mcworld"): never dependencies,
// never files under files/.
func BuildPlan(src Source) (*Plan, error) {
	plan := &Plan{Game: src.Game}
	remoteFiles := map[string]bool{} // folded files of remote packages
	ownedWorlds := map[string]bool{} // folded world folders of packages
	localFiles := map[string]bool{}  // folded files of local packages
	var locals, contents []*packagefile.StatePackage
	remotes := map[string]*packagefile.StatePackage{} // by folded id
	fileOwner := map[string]string{}                  // folded file -> identity of its remote package
	var packages []packagefile.StatePackage
	if src.Lock != nil {
		packages = src.Lock.Packages
	}
	for i := range packages {
		p := &packages[i]
		for _, w := range worldsOfStatePackage(p) {
			ownedWorlds[fold(strings.TrimSuffix(w, "/"))] = true
		}
		if isContent(p) || isLocal(p) {
			if isContent(p) {
				contents = append(contents, p)
			} else {
				locals = append(locals, p)
			}
			for _, f := range p.Files {
				localFiles[fold(f)] = true
			}
			continue
		}
		remotes[fold(lockedID(p))] = p
		for _, f := range p.Files {
			remoteFiles[fold(f)] = true
			fileOwner[fold(f)] = stateIdentity(p)
		}
	}

	// Dependencies: every explicit remote package, and the remote packages a
	// local package depends on, each at its installed version.
	pinned := map[string]bool{}
	pin := func(p *packagefile.StatePackage) {
		identity := stateIdentity(p)
		if pinned[fold(identity)] {
			return
		}
		pinned[fold(identity)] = true
		version := stateVersion(p)
		loader := strings.EqualFold(lockedID(p), LeviLaminaID)
		plan.Items = append(plan.Items, Item{
			ID: "dependency:" + identity, Kind: KindDependency, Name: displayIdentity(identity), Detail: version,
			Required: loader, dep: packagefile.Dependency{Key: identity, Range: version},
		})
		if loader {
			plan.LeviLamina = version
		}
	}
	for i := range packages {
		if p := &packages[i]; p.Explicit && !isLocal(p) && !isContent(p) {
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

	// key is a folder as the state file records the files below it:
	// relative to the instance, or else by its absolute path (a pack folder
	// shared by instances).
	key := func(abs string) string {
		r, err := filepath.Rel(src.InstanceDir, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
			return filepath.ToSlash(abs)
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
	// no package installed is exported whole, as an asset of type "mcmod".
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
		if !isFile(filepath.Join(dir, "manifest.json")) {
			continue // a disabled mod, or no mod
		}
		plan.Items = append(plan.Items, Item{
			ID: "mod:" + folder, Kind: KindMod, Name: folder, Detail: modVersion(dir),
			Size: dirSize(dir), dir: dir,
		})
	}

	// Content packages: their own content, as the asset they were made of.
	for _, p := range contents {
		if item, ok := contentItem(p, src, key); ok {
			plan.Items = append(plan.Items, item)
		}
	}

	// Local packages: their files, but not configuration (above).
	for _, p := range locals {
		identity := stateIdentity(p)
		item := Item{ID: "localPackage:" + identity, Kind: KindLocalPackage, Name: displayIdentity(identity),
			Detail: stateVersion(p)}
		for _, f := range p.Files {
			if IsConfigPath(f) || strings.HasPrefix(f, metaDir+"/") || filepath.IsAbs(filepath.FromSlash(f)) {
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
			r := key(dir)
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
			if ownedWorlds[fold(key(dir))] || !isFile(filepath.Join(dir, "level.dat")) {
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

// contentItem is the item of a content package of levimc.internal: its
// embedded asset, from the archive the instance keeps; a world as it is now
// when it is still there.
func contentItem(p *packagefile.StatePackage, src Source, key func(string) string) (Item, bool) {
	if p == nil || p.Manifest == nil {
		return Item{}, false
	}
	identity := stateIdentity(p)
	typ := contentTypeOfID(lockedID(p))
	parsed := p.Manifest
	item := Item{ID: "package:" + identity, Name: ids.DisplayID(identity), Detail: stateVersion(p)}
	if parsed.Info != nil && parsed.Info.Name != nil && strings.TrimSpace(*parsed.Info.Name) != "" {
		item.Name = strings.TrimSpace(*parsed.Info.Name)
	}
	if local, ok := localPathFromFileRef(p.Ref); ok && isFile(local) {
		item.archive = local
	}
	if entry := parsed.SelectEntry(p.Variant, sideClient, src.Platform); entry != nil {
		for _, a := range entry.Assets {
			if a.Type == typ && a.Src != nil && *a.Src != "" {
				item.src = *a.Src
				break
			}
		}
	}
	switch typ {
	case "mcmod":
		item.Kind = KindMod
	case "mcaddon":
		item.Kind = KindAddon
	case "mcworld":
		item.Kind = KindWorld
		for _, w := range worldsOfStatePackage(p) {
			dir := filepath.FromSlash(w)
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(src.InstanceDir, dir)
			}
			if isFile(filepath.Join(dir, "level.dat")) {
				item.dir = dir
				item.Size = dirSize(dir)
				break
			}
		}
	default:
		item.Kind = packKindOf(p.Files, src, key)
	}
	if item.dir == "" {
		if item.archive == "" || item.src == "" {
			return Item{}, false
		}
		item.Size = embeddedSize(item.archive, item.src)
	}
	return item, true
}

func worldsOfStatePackage(p *packagefile.StatePackage) []string {
	if p == nil || len(p.AssetData) == 0 {
		return nil
	}
	raw, ok := p.AssetData["mcworld"]
	if !ok || len(raw) == 0 {
		return nil
	}
	var doc struct {
		Worlds []string `json:"worlds"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	return doc.Worlds
}

func localPathFromFileRef(rawRef string) (string, bool) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawRef)), "file:") {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(rawRef))
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return `\\` + u.Host + filepath.FromSlash(p), true
		}
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
	}
	return filepath.FromSlash(p), p != ""
}

func stateIdentity(p *packagefile.StatePackage) string {
	if p == nil || p.Manifest == nil {
		return ""
	}
	return ids.Identity(p.Manifest.ID, p.Variant)
}

func stateVersion(p *packagefile.StatePackage) string {
	if p == nil || p.Manifest == nil {
		return ""
	}
	return p.Manifest.Version
}

func contentTypeOfID(id string) string {
	lower := strings.ToLower(id)
	rest, ok := strings.CutPrefix(lower, "levimc.internal/")
	if !ok {
		return ""
	}
	typ, key, ok := strings.Cut(rest, "/")
	if !ok || key == "" {
		return ""
	}
	switch typ {
	case "mcmod", "mcpack", "mcaddon", "mcworld":
		return typ
	}
	return ""
}

func isInternalID(id string) bool {
	return strings.HasPrefix(strings.ToLower(id), "levimc.internal/")
}

// packKindOf is the kind of a pack by the folders its files are in.
func packKindOf(files []string, src Source, key func(string) string) Kind {
	for _, k := range []struct {
		dir  string
		kind Kind
	}{{src.BehaviorPacks, KindBehaviorPack}, {src.ResourcePacks, KindResourcePack}, {src.SkinPacks, KindSkinPack}} {
		if k.dir == "" {
			continue
		}
		prefix := fold(key(k.dir)) + "/"
		for _, f := range files {
			if strings.HasPrefix(fold(f), prefix) {
				return k.kind
			}
		}
	}
	return KindResourcePack
}

// embeddedSize is the size of the file src of the archive at path.
func embeddedSize(path, src string) int64 {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == src {
			return int64(f.UncompressedSize64)
		}
	}
	return 0
}

// depOrder puts LeviLamina first among the dependencies.
func depOrder(name string) int {
	if strings.EqualFold(strings.SplitN(name, "#", 2)[0], LeviLaminaID) {
		return 0
	}
	return 1
}

func isLocal(p *packagefile.StatePackage) bool {
	return strings.HasPrefix(strings.ToLower(p.Ref), "file:")
}

// isContent reports whether a package is a content package of
// levimc.internal, which is never a dependency of an export.
func isContent(p *packagefile.StatePackage) bool {
	return contentTypeOfID(lockedID(p)) != ""
}

func lockedID(p *packagefile.StatePackage) string {
	if p == nil || p.Manifest == nil {
		return ""
	}
	return p.Manifest.ID
}

// localDeps are the dependency keys of the client entry of a local package.
func localDeps(p *packagefile.StatePackage, platform string) []string {
	if p == nil || p.Manifest == nil {
		return nil
	}
	entry := p.Manifest.SelectEntry(p.Variant, sideClient, platform)
	if entry == nil {
		return nil
	}
	keys := make([]string, 0, len(entry.Deps))
	for _, d := range entry.Deps {
		if !isInternalID(d.Key) {
			keys = append(keys, d.Key)
		}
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
	header, _ := obj["header"].(map[string]any)
	name, _ = header["name"].(string)
	return name, versionText(header)
}

// modVersion is the "version" of the manifest.json of a mod.
func modVersion(dir string) string {
	obj := readLenientObject(filepath.Join(dir, "manifest.json"))
	v, _ := obj["version"].(string)
	return v
}

func readLenientObject(p string) map[string]any {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(stripLenientJSON(b)))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil
	}
	return obj
}

func stripLenientJSON(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	out := make([]byte, 0, len(data))
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			if c == '\\' && i+1 < len(data) {
				i++
				out = append(out, data[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				out = append(out, '\n')
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
			out = append(out, ' ')
		case c == ']' || c == '}':
			j := len(out) - 1
			for j >= 0 && (out[j] == ' ' || out[j] == '\t' || out[j] == '\n' || out[j] == '\r') {
				j--
			}
			if j >= 0 && out[j] == ',' {
				out = append(out[:j], out[j+1:]...)
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// versionText is header.version, a string or an array of numbers, as text.
func versionText(header map[string]any) string {
	if header == nil {
		return ""
	}
	v, ok := header["version"]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, n := range t {
			switch num := n.(type) {
			case json.Number:
				if i, err := num.Int64(); err == nil {
					parts = append(parts, strconv.FormatInt(i, 10))
				}
			case float64:
				parts = append(parts, strconv.FormatInt(int64(num), 10))
			}
		}
		return strings.Join(parts, ".")
	}
	return ""
}

// displayIdentity is an identity as the launcher shows it (as
// modindex.DisplayIdentity, which this package cannot import): without the
// domain levimc.internal (ids.DisplayID), a tooth.json's
// legacy client variant as the variant the catalogue folds it into,
// "<id>#client" as "<id>", "<id>#client_<y>" as "<id>#<y>". The dependency
// key written keeps the identity.
func displayIdentity(identity string) string {
	identity = ids.DisplayID(identity)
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
