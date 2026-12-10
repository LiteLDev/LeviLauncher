package install

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// Bedrock content: the assets of the types "mcpack", "mcaddon" and
// "mcworld" (the workspace protocol, "Bedrock content").

const (
	manifestFileName = "manifest.json"
	levelDatFileName = "level.dat"
	levelNameFile    = "levelname.txt"
)

var uuidPattern = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

// BedrockLayout is where Bedrock content goes in a workspace: directories
// relative to the workspace root, '/'-separated, without a trailing '/'. A
// launcher whose game keeps its data outside the instance (a shared
// games/com.mojang) gives absolute '/'-separated directories instead: the
// files written below them are recorded by their absolute paths. The zero
// value is not usable; ServerLayout is the layout of a server workspace.
type BedrockLayout struct {
	BehaviorPacks string
	ResourcePacks string
	// SkinPacks is where packs with a "skin_pack" module go; "" writes no
	// skin pack, as on a server.
	SkinPacks string
	// Worlds is where the world of an "mcworld" asset goes; when "",
	// WorldsUnavailable says why an "mcworld" asset cannot be installed.
	Worlds            string
	WorldsUnavailable string
	// TargetWorlds are the world directories (workspace-relative, or
	// absolute below an absolute Worlds) whose pack
	// lists activating packs changes, besides the worlds of the "mcworld"
	// assets of the operation. root is the absolute workspace root.
	TargetWorlds func(root string) ([]string, error)
	// Unavailable, when not "", makes every Bedrock content asset fail with
	// this reason (e.g. a workspace whose game keeps its data elsewhere).
	Unavailable string
}

// ServerLayout is the layout of a server workspace: behavior_packs/, resource_packs/ and
// worlds/ at the workspace root, and the world of level-name in
// server.properties as target world.
func ServerLayout() BedrockLayout {
	return BedrockLayout{
		BehaviorPacks: "behavior_packs",
		ResourcePacks: "resource_packs",
		Worlds:        "worlds",
		TargetWorlds: func(root string) ([]string, error) {
			return []string{"worlds/" + LevelName(root)}, nil
		},
	}
}

func (in *Installer) bedrockLayout() BedrockLayout {
	if in.Layout != nil {
		return *in.Layout
	}
	return ServerLayout()
}

// BedrockPack is a pack that a package installs or owns: its pack id, the
// header.version of its manifest.json (nil for a pack read from the files a
// package owns), and its kinds.
type BedrockPack struct {
	ID       string
	Version  any
	Behavior bool
	Resource bool
}

// bedrockWrite is a file that Bedrock content writes; source is the index
// of the source in mounted.sources.
type bedrockWrite struct {
	target string
	source int
	key    string
	owned  bool
}

type bedrockPlan struct {
	writes []bedrockWrite
	packs  []BedrockPack
	worlds []string
}

// planBedrock plans the writes of the Bedrock content asset i. Nested ZIP
// archives (the .mcpack files of an "mcaddon") are appended to m.sources.
func planBedrock(lbl string, i int, asset pkgmodel.Asset, m *mounted, files []assetFile,
	layout BedrockLayout, worldExists func(string) bool) (*bedrockPlan, error) {
	if layout.Unavailable != "" {
		return nil, &Error{Msg: fmt.Sprintf("Cannot install %s: asset %d (%s) is Bedrock content,"+
			" which %s.", lbl, i, describeBedrock(asset), layout.Unavailable)}
	}
	p := &bedrockPlan{}
	switch asset.Type {
	case pkgmodel.AssetMcpack:
		dir, pack, err := findPack(m.sources[i], files)
		if err != nil {
			return nil, err
		}
		if pack == nil {
			return nil, invalidBedrock(lbl, i, asset, "has no manifest.json of a pack (a JSON object"+
				" with header.uuid, a UUID, and header.version)")
		}
		p.addPack(layout, i, files, dir, pack)
	case pkgmodel.AssetMcaddon:
		if err := p.planAddon(lbl, i, asset, m, files, layout); err != nil {
			return nil, err
		}
	case pkgmodel.AssetMcworld:
		if err := p.planWorld(lbl, i, asset, m.sources[i], files, layout, worldExists); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (p *bedrockPlan) planAddon(lbl string, i int, asset pkgmodel.Asset, m *mounted,
	files []assetFile, layout BedrockLayout) error {
	found := 0
	var nested []string
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.path), ".mcpack") {
			nested = append(nested, f.path)
		}
	}
	sort.Strings(nested)
	for _, name := range nested {
		content, err := readAll(m.sources[i], name)
		if err != nil {
			return err
		}
		src, err := archive.NewZipBytesSource(content, fmt.Sprintf("'%s' of asset %d", name, i))
		if err == nil {
			err = archive.ValidateZipReader(bytes.NewReader(content), int64(len(content)),
				fmt.Sprintf("The file '%s' of asset %d (%s) of %s", name, i, describeBedrock(asset), lbl))
		}
		if err != nil {
			return &Error{Msg: fmt.Sprintf("Cannot install %s: %v Report this to the author of the"+
				" package.", lbl, err), Err: err}
		}
		j := len(m.sources)
		m.sources = append(m.sources, src)
		var nestedFiles []assetFile
		keys := src.Keys()
		sort.Strings(keys)
		for _, k := range keys {
			nestedFiles = append(nestedFiles, assetFile{path: k})
		}
		dir, pack, err := findPack(src, nestedFiles)
		if err != nil {
			return err
		}
		if pack == nil {
			return invalidBedrock(lbl, i, asset, fmt.Sprintf("holds '%s', which has no manifest.json of a pack", name))
		}
		p.addPack(layout, j, nestedFiles, dir, pack)
		found++
	}

	// The directories that are packs, other than the root and those below
	// another pack.
	dirs := manifestDirectories(files)
	sort.Slice(dirs, func(a, b int) bool {
		da, db := depth(dirs[a]), depth(dirs[b])
		if da != db {
			return da < db
		}
		return dirs[a] < dirs[b]
	})
	var packDirs []string
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		below := false
		for _, pd := range packDirs {
			if strings.HasPrefix(dir, pd+"/") {
				below = true
				break
			}
		}
		if below {
			continue
		}
		pack, err := readPack(m.sources[i], files, dir)
		if err != nil {
			return err
		}
		if pack != nil {
			packDirs = append(packDirs, dir)
			p.addPack(layout, i, files, dir, pack)
			found++
		}
	}
	if found == 0 {
		return invalidBedrock(lbl, i, asset,
			"holds no pack (a .mcpack file, or a directory with the manifest.json of a pack)")
	}
	return nil
}

func (p *bedrockPlan) planWorld(lbl string, i int, asset pkgmodel.Asset, src archive.Source,
	files []assetFile, layout BedrockLayout, worldExists func(string) bool) error {
	world, ok := "", false
	for _, f := range files {
		if f.path != levelDatFileName && !strings.HasSuffix(f.path, "/"+levelDatFileName) {
			continue
		}
		dir := parentOf(f.path)
		if !ok || depth(dir) < depth(world) || (depth(dir) == depth(world) && dir < world) {
			world, ok = dir, true
		}
	}
	if !ok {
		return invalidBedrock(lbl, i, asset, "has no level.dat of a world")
	}
	if layout.Worlds == "" {
		return &Error{Msg: fmt.Sprintf("Cannot install %s: asset %d (%s) is a world, which %s.",
			lbl, i, describeBedrock(asset), layout.WorldsUnavailable)}
	}
	prefix := ""
	if world != "" {
		prefix = world + "/"
	}
	levelName := ""
	for _, f := range files {
		if f.path == prefix+levelNameFile {
			content, err := readAll(src, f.path)
			if err != nil {
				return err
			}
			line, _ := bufio.NewReader(bytes.NewReader(content)).ReadString('\n')
			levelName = strings.TrimPrefix(line, "\uFEFF")
			break
		}
	}
	firstURL := asset.Src // a path names the world as a URL path does
	if len(asset.URLs) > 0 {
		firstURL = asset.URLs[0]
	}
	directory := layout.Worlds + "/" + WorldName(levelName, firstURL)
	p.worlds = append(p.worlds, directory)
	if worldExists(directory) {
		return nil
	}
	for _, f := range files {
		if strings.HasPrefix(f.path, prefix) {
			p.writes = append(p.writes, bedrockWrite{target: directory + "/" + f.path[len(prefix):],
				source: i, key: f.path, owned: false})
		}
	}
	return nil
}

func (p *bedrockPlan) addPack(layout BedrockLayout, source int, files []assetFile, dir string,
	pack *packInfo) {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var targets []string
	if pack.behavior {
		targets = append(targets, layout.BehaviorPacks+"/"+pack.id+"/")
	}
	if pack.resource {
		targets = append(targets, layout.ResourcePacks+"/"+pack.id+"/")
	}
	if pack.skin && layout.SkinPacks != "" {
		targets = append(targets, layout.SkinPacks+"/"+pack.id+"/")
	}
	for _, target := range targets {
		for _, f := range files {
			if strings.HasPrefix(f.path, prefix) {
				p.writes = append(p.writes, bedrockWrite{target: target + f.path[len(prefix):],
					source: source, key: f.path, owned: true})
			}
		}
	}
	if pack.behavior || pack.resource {
		kept := p.packs[:0]
		for _, q := range p.packs {
			if q.ID != pack.id {
				kept = append(kept, q)
			}
		}
		p.packs = append(kept, BedrockPack{ID: pack.id, Version: pack.version,
			Behavior: pack.behavior, Resource: pack.resource})
	}
}

// WorldName is the world name: the first line of levelname.txt cleaned, or
// else the last segment of the path of the URL without its extension, or
// else "world".
func WorldName(levelName, rawURL string) string {
	if name := cleanWorldName(levelName); name != "" {
		return name
	}
	p := rawURL
	if u, err := url.Parse(rawURL); err == nil {
		p = u.Path
	} else if k := strings.IndexAny(p, "?#"); k >= 0 {
		p = p[:k]
	}
	last := path.Base(strings.TrimRight(p, "/"))
	if last == "." || last == "/" {
		last = ""
	}
	if dot := strings.LastIndexByte(last, '.'); dot > 0 {
		last = last[:dot]
	}
	if name := cleanWorldName(last); name != "" {
		return name
	}
	return "world"
}

func cleanWorldName(s string) string {
	var b strings.Builder
	for _, c := range strings.TrimSpace(s) {
		if strings.ContainsRune(`/\:*?"<>|`, c) || unicode.IsControl(c) {
			b.WriteRune('_')
		} else {
			b.WriteRune(c)
		}
	}
	return strings.TrimRight(b.String(), ". ")
}

type packInfo struct {
	id                       string
	version                  any
	behavior, resource, skin bool
}

// findPack is the pack of an "mcpack" archive: the directory with a
// manifest.json with the fewest segments, the first in ordinal order of
// several; nil when that is not a pack.
func findPack(src archive.Source, files []assetFile) (string, *packInfo, error) {
	dirs := manifestDirectories(files)
	if len(dirs) == 0 {
		return "", nil, nil
	}
	best := dirs[0]
	for _, d := range dirs[1:] {
		if depth(d) < depth(best) || (depth(d) == depth(best) && d < best) {
			best = d
		}
	}
	pack, err := readPack(src, files, best)
	return best, pack, err
}

func manifestDirectories(files []assetFile) []string {
	seen := map[string]bool{}
	var dirs []string
	for _, f := range files {
		if f.path == manifestFileName || strings.HasSuffix(f.path, "/"+manifestFileName) {
			d := parentOf(f.path)
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

// readPack reads the manifest.json of a directory ("" for the root); nil
// when it is not a pack.
func readPack(src archive.Source, files []assetFile, dir string) (*packInfo, error) {
	p := manifestFileName
	if dir != "" {
		p = dir + "/" + manifestFileName
	}
	found := false
	for _, f := range files {
		if f.path == p {
			found = true
			break
		}
	}
	if !found {
		return nil, nil
	}
	content, err := readAll(src, p)
	if err != nil {
		return nil, err
	}
	v, err := ParseLenientJSON(content)
	if err != nil {
		return nil, nil
	}
	root, ok := v.(*doc.Object)
	if !ok {
		return nil, nil
	}
	headerValue, _ := root.Get("header")
	header, ok := headerValue.(*doc.Object)
	if !ok {
		return nil, nil
	}
	uuidValue, _ := header.Get("uuid")
	uuid, ok := uuidValue.(string)
	if !ok || !uuidPattern.MatchString(uuid) || !header.Has("version") {
		return nil, nil
	}
	version, _ := header.Get("version")
	info := &packInfo{id: strings.ToLower(uuid), version: version}
	if modulesValue, ok := root.Get("modules"); ok {
		if modules, ok := modulesValue.([]any); ok {
			for _, module := range modules {
				m, ok := module.(*doc.Object)
				if !ok {
					continue
				}
				t, _ := m.Get("type")
				switch t {
				case "resources":
					info.resource = true
				case "data", "script", "javascript":
					info.behavior = true
				case "skin_pack":
					info.skin = true
				}
			}
		}
	}
	return info, nil
}

// OwnedPacks are the packs of the files a package owns: the x of each
// <behavior>/x/manifest.json and <resource>/x/manifest.json of the layout.
func OwnedPacks(files []string, layout BedrockLayout) []BedrockPack {
	byID := map[string]int{}
	var packs []BedrockPack
	for _, file := range files {
		file = normalizeRelative(file)
		if !strings.EqualFold(path.Base(file), manifestFileName) {
			continue
		}
		dir := parentOf(file)
		parent, id := parentOf(dir), path.Base(dir)
		behavior := strings.EqualFold(parent, layout.BehaviorPacks)
		resource := strings.EqualFold(parent, layout.ResourcePacks)
		if !behavior && !resource {
			continue
		}
		k := strings.ToLower(id)
		if n, ok := byID[k]; ok {
			packs[n].Behavior = packs[n].Behavior || behavior
			packs[n].Resource = packs[n].Resource || resource
			continue
		}
		byID[k] = len(packs)
		packs = append(packs, BedrockPack{ID: id, Behavior: behavior, Resource: resource})
	}
	return packs
}

func hasBedrockPacks(entry *pkgmodel.Entry) bool {
	for _, a := range entry.Assets {
		if a.Type == pkgmodel.AssetMcpack || a.Type == pkgmodel.AssetMcaddon {
			return true
		}
	}
	return false
}

func readAll(src archive.Source, key string) ([]byte, error) {
	r, err := src.Open(key)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func parentOf(p string) string {
	if k := strings.LastIndexByte(p, '/'); k >= 0 {
		return p[:k]
	}
	return ""
}

func depth(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

func describeBedrock(asset pkgmodel.Asset) string {
	if asset.Embedded() {
		return fmt.Sprintf("type %q, the file '%s' of the archive of the package", string(asset.Type), asset.Src)
	}
	return fmt.Sprintf("type %q, from %s", string(asset.Type), strings.Join(asset.URLs, " or "))
}

func invalidBedrock(lbl string, i int, asset pkgmodel.Asset, reason string) error {
	return &Error{Msg: fmt.Sprintf("Cannot install %s: asset %d (%s) %s, so nothing was changed."+
		" Report this to the author of the package.", lbl, i, describeBedrock(asset), reason)}
}

// ParseLenientJSON reads JSON as Bedrock writes it: with // and /* */
// comments and trailing commas.
func ParseLenientJSON(data []byte) (any, error) {
	return doc.ParseJSON(stripJSONExtensions(data), manifestFileName)
}

// stripJSONExtensions removes comments and trailing commas outside strings.
func stripJSONExtensions(data []byte) []byte {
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
			// A trailing comma before it is dropped.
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

// PackHeader is what the manifest.json of a pack says: its pack id (the
// lowercase header.uuid), its header.version, and its kinds.
type PackHeader struct {
	ID                       string
	Version                  any
	Behavior, Resource, Skin bool
}

// FindPack is the pack of an "mcpack" archive (or a pack directory): the
// directory of its manifest.json with the fewest segments ("" for the root)
// and what it says; nil when that is no pack.
func FindPack(src archive.Source) (string, *PackHeader, error) {
	keys, err := archive.ListKeys(src)
	if err != nil {
		return "", nil, err
	}
	files := make([]assetFile, len(keys))
	for i, k := range keys {
		files[i] = assetFile{path: k}
	}
	dir, pack, err := findPack(src, files)
	if err != nil || pack == nil {
		return dir, nil, err
	}
	return dir, &PackHeader{ID: pack.id, Version: pack.version, Behavior: pack.behavior, Resource: pack.resource,
		Skin: pack.skin}, nil
}

// FindWorld is the world of an "mcworld" archive (or a world directory): the
// directory of its level.dat with the fewest segments ("" for the root) and
// the first line of its levelname.txt ("" when it has none); false when it
// has no level.dat.
func FindWorld(src archive.Source) (dir, levelName string, ok bool, err error) {
	keys, err := archive.ListKeys(src)
	if err != nil {
		return "", "", false, err
	}
	for _, k := range keys {
		if k != levelDatFileName && !strings.HasSuffix(k, "/"+levelDatFileName) {
			continue
		}
		d := parentOf(k)
		if !ok || depth(d) < depth(dir) || (depth(d) == depth(dir) && d < dir) {
			dir, ok = d, true
		}
	}
	if !ok {
		return "", "", false, nil
	}
	name := levelNameFile
	if dir != "" {
		name = dir + "/" + levelNameFile
	}
	for _, k := range keys {
		if k == name {
			content, err := readAll(src, k)
			if err != nil {
				return "", "", false, err
			}
			line, _ := bufio.NewReader(bytes.NewReader(content)).ReadString('\n')
			levelName = strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
			break
		}
	}
	return dir, levelName, true, nil
}
