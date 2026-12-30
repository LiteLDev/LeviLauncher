package pkgmgr

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/ids"
)

const (
	modsDirName       = "mods"
	manifestFileName  = "manifest.json"
	levelDatFileName  = "level.dat"
	levelNameFileName = "levelname.txt"
	behaviorPackList  = "world_behavior_packs.json"
	resourcePackList  = "world_resource_packs.json"
)

var (
	uuidPattern    = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)
	modNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// BedrockLayout describes where Bedrock content (mcpack, mcaddon, mcworld) is
// placed for an instance: workspace-relative '/'-separated directories without
// a trailing '/', or absolute '/'-separated paths for shared/UWP data outside
// the instance directory.
type BedrockLayout struct {
	BehaviorPacks           string
	ResourcePacks           string
	SkinPacks               string
	Worlds                  string
	WorldsUnavailableReason *string
	// TargetWorlds are worlds whose pack lists FinalizeAssets updates in
	// addition to mcworld directories installed in the same operation. Client
	// instances leave this empty so installing packs does not modify existing
	// player saves.
	TargetWorlds      []string
	UnavailableReason *string
}

func defaultBedrockLayout() BedrockLayout {
	return BedrockLayout{
		BehaviorPacks: "behavior_packs",
		ResourcePacks: "resource_packs",
		Worlds:        "worlds",
	}
}

type bedrockPackRecord struct {
	ID       string          `json:"id"`
	Version  json.RawMessage `json:"version,omitempty"`
	Behavior bool            `json:"behavior"`
	Resource bool            `json:"resource"`
}

type packsStateDoc struct {
	Packs []bedrockPackRecord `json:"packs"`
}

type worldsStateDoc struct {
	Worlds []string `json:"worlds"`
}

type modsStateDoc struct {
	Mods []string `json:"mods"`
}

// ReadWorldsFromAssetData extracts recorded world directories from an installed
// package's AssetData["mcworld"] JSON payload.
func ReadWorldsFromAssetData(assetData map[string]json.RawMessage) []string {
	if len(assetData) == 0 {
		return nil
	}
	raw, ok := assetData["mcworld"]
	if !ok || len(raw) == 0 {
		return nil
	}
	return readWorldsFromState(raw)
}

func readWorldsFromState(state json.RawMessage) []string {
	if len(state) == 0 {
		return nil
	}
	var doc worldsStateDoc
	if err := json.Unmarshal(state, &doc); err != nil {
		return nil
	}
	var out []string
	for _, w := range doc.Worlds {
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

func serializeWorldsState(worlds []string) json.RawMessage {
	if worlds == nil {
		worlds = []string{}
	}
	b, _ := json.Marshal(worldsStateDoc{Worlds: worlds})
	return b
}

func readPacksFromState(state json.RawMessage) []bedrockPackRecord {
	if len(state) == 0 {
		return nil
	}
	var doc packsStateDoc
	if err := json.Unmarshal(state, &doc); err != nil {
		return nil
	}
	return doc.Packs
}

func serializePacksState(packs []bedrockPackRecord) json.RawMessage {
	if packs == nil {
		packs = []bedrockPackRecord{}
	}
	b, _ := json.Marshal(packsStateDoc{Packs: packs})
	return b
}

// clientAssetHandler implements host.AssetHandler for LeviLauncher's client
// workspaces: mcmod, mcpack, mcaddon, mcworld, world pack activation, and
// unowned content adoption.
type clientAssetHandler struct {
	layout *BedrockLayout
}

// NewClientAssetHandler creates the launcher's host.AssetHandler for a
// BedrockLayout (nil uses the default workspace-relative layout).
func NewClientAssetHandler(layout *BedrockLayout) host.AssetHandler {
	return &clientAssetHandler{layout: layout}
}

func newClientAssetHandler(layout *BedrockLayout) host.AssetHandler {
	return NewClientAssetHandler(layout)
}

func (h *clientAssetHandler) effectiveLayout() BedrockLayout {
	if h.layout != nil {
		return *h.layout
	}
	return defaultBedrockLayout()
}

func (h *clientAssetHandler) Handles(assetType string) bool {
	switch assetType {
	case "mcmod", "mcpack", "mcaddon", "mcworld":
		return true
	}
	return false
}

func (h *clientAssetHandler) PlanInstall(ctx context.Context, req host.AssetPlanRequest) (*host.AssetPlanResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch req.AssetType {
	case "mcmod":
		return h.planMcmod(ctx, req)
	case "mcpack":
		return h.planMcpack(ctx, req)
	case "mcaddon":
		return h.planMcaddon(ctx, req)
	case "mcworld":
		return h.planMcworld(ctx, req)
	default:
		return nil, &lip.Error{
			Code:    lip.CodeUnsupportedAsset,
			Message: fmt.Sprintf("Asset type %q is not supported.", req.AssetType),
		}
	}
}

func (h *clientAssetHandler) planMcmod(ctx context.Context, req host.AssetPlanRequest) (*host.AssetPlanResult, error) {
	modsFull := filepath.Join(req.Workspace, modsDirName)
	if target, err := os.Readlink(modsFull); err == nil {
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"The mods directory '%s' is a link to '%s', but LeviLauncher only installs into a real directory.",
				modsFull, target),
		}
	}

	files := req.Archive.Files()
	if !slices.Contains(files, manifestFileName) {
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: its asset of type \"mcmod\" has no %s at the root of its archive.",
				req.PackageIdentity, req.PackageVersion, manifestFileName),
		}
	}
	manifestBytes, err := req.Archive.Open(ctx, manifestFileName)
	if err != nil {
		return nil, &lip.Error{
			Code:    lip.CodeOperationFailed,
			Message: fmt.Sprintf("Cannot install %s %s: could not read %s.", req.PackageIdentity, req.PackageVersion, manifestFileName),
			Err:     err,
		}
	}
	modName, err := readModNameStrict(manifestBytes, req.PackageIdentity, req.PackageVersion)
	if err != nil {
		return nil, err
	}

	var existing []string
	if len(req.ExistingState) > 0 {
		var prev modsStateDoc
		if json.Unmarshal(req.ExistingState, &prev) == nil {
			for _, m := range prev.Mods {
				if strings.EqualFold(m, modName) {
					return nil, &lip.Error{
						Code: lip.CodeOperationFailed,
						Message: fmt.Sprintf(
							"Cannot install %s %s: multiple assets of type \"mcmod\" have the same mod name '%s'.",
							req.PackageIdentity, req.PackageVersion, modName),
					}
				}
				existing = append(existing, m)
			}
		}
	}
	existing = append(existing, modName)

	writes := make([]host.PlannedWrite, 0, len(files))
	for _, f := range files {
		key := f
		writes = append(writes, host.PlannedWrite{
			Dest:      modsDirName + "/" + modName + "/" + f,
			SourceKey: &key,
			Owned:     true,
		})
	}
	state, _ := json.Marshal(modsStateDoc{Mods: existing})
	return &host.AssetPlanResult{Writes: writes, State: state}, nil
}

func (h *clientAssetHandler) checkBedrockAvailable(req host.AssetPlanRequest) (BedrockLayout, error) {
	layout := h.effectiveLayout()
	if layout.UnavailableReason != nil && *layout.UnavailableReason != "" {
		return layout, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: asset of type %q is Bedrock content, which %s.",
				req.PackageIdentity, req.PackageVersion, req.AssetType, *layout.UnavailableReason),
		}
	}
	return layout, nil
}

func (h *clientAssetHandler) planMcpack(ctx context.Context, req host.AssetPlanRequest) (*host.AssetPlanResult, error) {
	layout, err := h.checkBedrockAvailable(req)
	if err != nil {
		return nil, err
	}
	dir, pack, err := findPackInArchive(ctx, req.Archive)
	if err != nil {
		return nil, err
	}
	if pack == nil {
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: asset of type \"mcpack\" has no manifest.json of a pack.",
				req.PackageIdentity, req.PackageVersion),
		}
	}
	packs := readPacksFromState(req.ExistingState)
	var writes []host.PlannedWrite
	addPackWrites(layout, req.Archive, nil, dir, pack, &writes, &packs)
	return &host.AssetPlanResult{Writes: writes, State: serializePacksState(packs)}, nil
}

func (h *clientAssetHandler) planMcaddon(ctx context.Context, req host.AssetPlanRequest) (*host.AssetPlanResult, error) {
	layout, err := h.checkBedrockAvailable(req)
	if err != nil {
		return nil, err
	}
	packs := readPacksFromState(req.ExistingState)
	var writes []host.PlannedWrite
	found := 0

	files := req.Archive.Files()
	var nested []string
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f), ".mcpack") {
			nested = append(nested, f)
		}
	}
	sort.Strings(nested)
	for _, name := range nested {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := req.Archive.Open(ctx, name)
		if err != nil {
			return nil, err
		}
		reader, err := newZipBytesArchiveReader(data, name)
		if err != nil {
			return nil, err
		}
		dir, pack, err := findPackInArchive(ctx, reader)
		if err != nil {
			_ = reader.Close()
			return nil, err
		}
		if pack == nil {
			_ = reader.Close()
			return nil, &lip.Error{
				Code: lip.CodeOperationFailed,
				Message: fmt.Sprintf(
					"Cannot install %s %s: asset of type \"mcaddon\" holds '%s', which has no manifest.json of a pack.",
					req.PackageIdentity, req.PackageVersion, name),
			}
		}
		addPackWrites(layout, reader, reader, dir, pack, &writes, &packs)
		found++
	}

	dirs := manifestDirectories(files)
	sort.Slice(dirs, func(a, b int) bool {
		da, db := pathDepth(dirs[a]), pathDepth(dirs[b])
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
		pack, err := readPackFromArchive(ctx, req.Archive, dir)
		if err != nil {
			return nil, err
		}
		if pack != nil {
			packDirs = append(packDirs, dir)
			addPackWrites(layout, req.Archive, nil, dir, pack, &writes, &packs)
			found++
		}
	}
	if found == 0 {
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: asset of type \"mcaddon\" holds no pack.",
				req.PackageIdentity, req.PackageVersion),
		}
	}
	return &host.AssetPlanResult{Writes: writes, State: serializePacksState(packs)}, nil
}

func (h *clientAssetHandler) planMcworld(ctx context.Context, req host.AssetPlanRequest) (*host.AssetPlanResult, error) {
	layout, err := h.checkBedrockAvailable(req)
	if err != nil {
		return nil, err
	}
	files := req.Archive.Files()
	worldDir, ok := findWorldDir(files)
	if !ok {
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: asset of type \"mcworld\" has no level.dat of a world.",
				req.PackageIdentity, req.PackageVersion),
		}
	}
	if layout.Worlds == "" {
		reason := "cannot be placed because no worlds directory is configured"
		if layout.WorldsUnavailableReason != nil && *layout.WorldsUnavailableReason != "" {
			reason = *layout.WorldsUnavailableReason
		}
		return nil, &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: asset of type \"mcworld\" is a world, which %s.",
				req.PackageIdentity, req.PackageVersion, reason),
		}
	}

	prefix := ""
	if worldDir != "" {
		prefix = worldDir + "/"
	}
	levelName, err := readLevelNameFromArchive(ctx, req.Archive, prefix+levelNameFileName)
	if err != nil {
		return nil, err
	}
	worldName := computeWorldName(levelName, req.AssetHint)
	directory := strings.TrimRight(layout.Worlds, "/") + "/" + worldName

	worlds := readWorldsFromState(req.ExistingState)
	if !slices.ContainsFunc(worlds, func(w string) bool { return strings.EqualFold(w, directory) }) {
		worlds = append(worlds, directory)
	}
	state := serializeWorldsState(worlds)

	fullDir := fullLayoutPath(req.Workspace, directory)
	if _, err := os.Stat(fullDir); err == nil {
		// Existing world is preserved untouched.
		return &host.AssetPlanResult{Writes: nil, State: state}, nil
	}

	var writes []host.PlannedWrite
	for _, f := range files {
		if !strings.HasPrefix(f, prefix) {
			continue
		}
		key := f
		writes = append(writes, host.PlannedWrite{
			Dest:         directory + "/" + f[len(prefix):],
			SourceKey:    &key,
			Owned:        false,
			SkipIfExists: true,
		})
	}
	return &host.AssetPlanResult{Writes: writes, State: state}, nil
}

func (h *clientAssetHandler) FinalizeAssets(ctx context.Context, req host.AssetFinalizeRequest) ([]host.FileWrite, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	layout := h.effectiveLayout()
	var installedPacks []bedrockPackRecord
	var extraWorlds []string
	for _, pkg := range req.Installed {
		installedPacks = append(installedPacks, readInstalledPacks(pkg)...)
		extraWorlds = append(extraWorlds, ReadWorldsFromAssetData(pkg.AssetData)...)
	}
	var uninstalledPacks []bedrockPackRecord
	for _, pkg := range req.Uninstalled {
		uninstalledPacks = append(uninstalledPacks, readUninstalledPacks(pkg, layout)...)
	}
	if len(installedPacks) == 0 && len(uninstalledPacks) == 0 {
		return nil, nil
	}

	var worlds []string
	seen := map[string]bool{}
	addWorld := func(w string) {
		w = strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(w), `\`, "/"), "/")
		if w == "" {
			return
		}
		k := strings.ToLower(w)
		if !seen[k] {
			seen[k] = true
			worlds = append(worlds, w)
		}
	}
	for _, w := range layout.TargetWorlds {
		addWorld(w)
	}
	for _, w := range extraWorlds {
		addWorld(w)
	}

	var writes []host.FileWrite
	for _, world := range worlds {
		for _, behavior := range []bool{true, false} {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			fw, err := buildPackListWrite(req.Workspace, world, behavior, req.Installed, uninstalledPacks)
			if err != nil {
				return nil, err
			}
			if fw != nil {
				writes = append(writes, *fw)
			}
		}
	}
	return writes, nil
}

func (h *clientAssetHandler) ScanUnowned(ctx context.Context, req host.UnownedScanRequest) ([]host.AdoptedContent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(req.Workspace)
	if err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	recordedWorlds := map[string]bool{}
	identities := map[string]bool{}
	for _, p := range req.Installed {
		id := p.Identity
		if k := strings.IndexByte(id, '#'); k >= 0 {
			id = id[:k]
		}
		identities[ids.PackageKey(id)] = true
		for _, f := range p.Files {
			owned[foldLayoutPath(f)] = true
		}
		for _, w := range ReadWorldsFromAssetData(p.AssetData) {
			recordedWorlds[foldLayoutPath(w)] = true
		}
	}
	ownsBelow := func(dir string) bool {
		prefix := foldLayoutPath(dir) + "/"
		for f := range owned {
			if strings.HasPrefix(f, prefix) {
				return true
			}
		}
		return false
	}

	var adopted []host.AdoptedContent

	// 1. Mods under mods/<folder>/ (only enabled mods with manifest.json; disabled
	// mods with manifest.json.close are left alone).
	modsDir := filepath.Join(root, modsDirName)
	for _, folder := range subdirsSorted(modsDir) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		recorded := modsDirName + "/" + folder
		full := filepath.Join(modsDir, folder)
		if ownsBelow(recorded) || !isRegularFile(filepath.Join(full, manifestFileName)) {
			continue
		}
		reader, err := newDirectoryArchiveReader(full)
		if err != nil {
			continue
		}
		detected, err := sniffContent(ctx, reader, folder, "mcmod", true)
		if err != nil || detected == nil {
			continue
		}
		if identities[ids.PackageKey(detected.ID)] {
			continue
		}
		files := make([]string, 0, len(reader.Files()))
		for _, k := range reader.Files() {
			files = append(files, recorded+"/"+k)
		}
		if len(files) == 0 {
			continue
		}
		manifest, err := buildContentManifest(detected.ID, detected.Version, detected.DisplayName, detected.Type, detected.ContentSrc, req.Side, req.Platform)
		if err != nil {
			continue
		}
		identities[ids.PackageKey(detected.ID)] = true
		adopted = append(adopted, host.AdoptedContent{
			ID:              detected.ID,
			Version:         detected.Version,
			Name:            detected.DisplayName,
			AssetType:       "mcmod",
			Label:           recorded,
			Manifest:        manifest,
			ContentPath:     full,
			ContentFileName: detected.ContentSrc,
			Files:           files,
		})
	}

	layout := h.effectiveLayout()
	if layout.UnavailableReason != nil && *layout.UnavailableReason != "" {
		return adopted, nil
	}

	// 2. Packs under behavior_packs, resource_packs, skin_packs.
	for _, dir := range []string{layout.BehaviorPacks, layout.ResourcePacks, layout.SkinPacks} {
		dir = strings.TrimRight(dir, "/")
		if dir == "" {
			continue
		}
		fullParent := fullLayoutPath(root, dir)
		for _, folder := range subdirsSorted(fullParent) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			recorded := dir + "/" + folder
			full := filepath.Join(fullParent, folder)
			if ownsBelow(recorded) || !isRegularFile(filepath.Join(full, manifestFileName)) {
				continue
			}
			reader, err := newDirectoryArchiveReader(full)
			if err != nil {
				continue
			}
			detected, err := sniffContent(ctx, reader, folder, "mcpack", true)
			if err != nil || detected == nil {
				continue
			}
			if identities[ids.PackageKey(detected.ID)] {
				continue
			}
			files := make([]string, 0, len(reader.Files()))
			for _, k := range reader.Files() {
				files = append(files, recorded+"/"+k)
			}
			if len(files) == 0 {
				continue
			}
			manifest, err := buildContentManifest(detected.ID, detected.Version, detected.DisplayName, detected.Type, detected.ContentSrc, req.Side, req.Platform)
			if err != nil {
				continue
			}
			identities[ids.PackageKey(detected.ID)] = true
			adopted = append(adopted, host.AdoptedContent{
				ID:              detected.ID,
				Version:         detected.Version,
				Name:            detected.DisplayName,
				AssetType:       "mcpack",
				Label:           recorded,
				Manifest:        manifest,
				ContentPath:     full,
				ContentFileName: detected.ContentSrc,
				Files:           files,
			})
		}
	}

	// 3. Worlds under layout.Worlds.
	if dir := strings.TrimRight(layout.Worlds, "/"); dir != "" {
		fullParent := fullLayoutPath(root, dir)
		for _, folder := range subdirsSorted(fullParent) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			recorded := dir + "/" + folder
			full := filepath.Join(fullParent, folder)
			if recordedWorlds[foldLayoutPath(recorded)] || !isRegularFile(filepath.Join(full, levelDatFileName)) {
				continue
			}
			reader, err := newDirectoryArchiveReader(full)
			if err != nil {
				continue
			}
			detected, err := sniffContent(ctx, reader, folder, "mcworld", true)
			if err != nil || detected == nil {
				continue
			}
			if identities[ids.PackageKey(detected.ID)] {
				continue
			}
			manifest, err := buildContentManifest(detected.ID, detected.Version, detected.DisplayName, detected.Type, detected.ContentSrc, req.Side, req.Platform)
			if err != nil {
				continue
			}
			identities[ids.PackageKey(detected.ID)] = true
			adopted = append(adopted, host.AdoptedContent{
				ID:              detected.ID,
				Version:         detected.Version,
				Name:            detected.DisplayName,
				AssetType:       "mcworld",
				Label:           recorded,
				Manifest:        manifest,
				ContentPath:     full,
				ContentFileName: detected.ContentSrc,
				Files:           []string{},
				AssetData: map[string]json.RawMessage{
					"mcworld": serializeWorldsState([]string{recorded}),
				},
			})
		}
	}

	return adopted, nil
}

func readInstalledPacks(pkg host.PackageAssetState) []bedrockPackRecord {
	var out []bedrockPackRecord
	for _, key := range []string{"mcpack", "mcaddon"} {
		if raw, ok := pkg.AssetData[key]; ok {
			out = append(out, readPacksFromState(raw)...)
		}
	}
	return out
}

func readUninstalledPacks(pkg host.PackageAssetState, layout BedrockLayout) []bedrockPackRecord {
	// Prefer recorded AssetData if present; fall back to scanning Files for legacy state.
	fromState := readInstalledPacks(pkg)
	if len(fromState) > 0 {
		return fromState
	}
	if !slices.Contains(pkg.AssetTypes, "mcpack") && !slices.Contains(pkg.AssetTypes, "mcaddon") {
		return nil
	}
	byID := map[string]int{}
	var out []bedrockPackRecord
	behDir := strings.TrimRight(strings.ReplaceAll(layout.BehaviorPacks, `\`, "/"), "/")
	resDir := strings.TrimRight(strings.ReplaceAll(layout.ResourcePacks, `\`, "/"), "/")
	for _, file := range pkg.Files {
		f := strings.ReplaceAll(strings.TrimSpace(file), `\`, "/")
		if !strings.EqualFold(path.Base(f), manifestFileName) {
			continue
		}
		dir := pathParent(f)
		parent, id := pathParent(dir), path.Base(dir)
		behavior := behDir != "" && strings.EqualFold(parent, behDir)
		resource := resDir != "" && strings.EqualFold(parent, resDir)
		if !behavior && !resource {
			continue
		}
		k := strings.ToLower(id)
		if idx, ok := byID[k]; ok {
			out[idx].Behavior = out[idx].Behavior || behavior
			out[idx].Resource = out[idx].Resource || resource
			continue
		}
		byID[k] = len(out)
		out = append(out, bedrockPackRecord{ID: id, Behavior: behavior, Resource: resource})
	}
	return out
}

func buildPackListWrite(root, world string, behavior bool, installed []host.PackageAssetState, uninstalled []bedrockPackRecord) (*host.FileWrite, error) {
	ofKind := func(p bedrockPackRecord) bool {
		if behavior {
			return p.Behavior
		}
		return p.Resource
	}
	added := map[string]bool{}
	anyAdded := false
	for _, pkg := range installed {
		for _, p := range readInstalledPacks(pkg) {
			if ofKind(p) {
				added[strings.ToLower(p.ID)] = true
				anyAdded = true
			}
		}
	}
	removed := map[string]bool{}
	for _, p := range uninstalled {
		if k := strings.ToLower(p.ID); ofKind(p) && !added[k] {
			removed[k] = true
		}
	}
	if !anyAdded && len(removed) == 0 {
		return nil, nil
	}

	fileName := resourcePackList
	if behavior {
		fileName = behaviorPackList
	}
	rel := world + "/" + fileName
	full := fullLayoutPath(root, rel)

	var list []any
	exists := false
	if data, err := os.ReadFile(full); err == nil {
		exists = true
		var parsed any
		if perr := json.Unmarshal(stripJSONExtensions(data), &parsed); perr != nil {
			return nil, &lip.Error{
				Code:    lip.CodeOperationFailed,
				Message: fmt.Sprintf("Cannot activate packs in '%s': it is not a JSON array.", rel),
				Err:     perr,
			}
		}
		arr, ok := parsed.([]any)
		if !ok {
			return nil, &lip.Error{
				Code:    lip.CodeOperationFailed,
				Message: fmt.Sprintf("Cannot activate packs in '%s': it is not a JSON array.", rel),
			}
		}
		list = arr
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	originalBytes, _ := json.Marshal(list)
	packIDOf := func(v any) (string, bool) {
		m, ok := v.(map[string]any)
		if !ok {
			return "", false
		}
		id, ok := m["pack_id"].(string)
		return id, ok
	}

	kept := make([]any, 0, len(list))
	for _, m := range list {
		if id, ok := packIDOf(m); ok && removed[strings.ToLower(id)] {
			continue
		}
		kept = append(kept, m)
	}
	list = kept

	for _, pkg := range installed {
		packs := readInstalledPacks(pkg)
		sort.SliceStable(packs, func(a, b int) bool { return packs[a].ID < packs[b].ID })
		for _, p := range packs {
			if !ofKind(p) {
				continue
			}
			var ver any
			if len(p.Version) > 0 {
				_ = json.Unmarshal(p.Version, &ver)
			}
			found := false
			for _, m := range list {
				if id, ok := packIDOf(m); ok && strings.EqualFold(id, p.ID) {
					m.(map[string]any)["version"] = ver
					found = true
					break
				}
			}
			if !found {
				list = append(list, map[string]any{
					"pack_id": p.ID,
					"version": ver,
				})
			}
		}
	}

	if list == nil {
		list = []any{}
	}
	nextBytes, _ := json.Marshal(list)
	if bytes.Equal(nextBytes, originalBytes) && (exists || len(list) == 0) {
		return nil, nil
	}
	formatted, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, err
	}
	formatted = append(formatted, '\n')
	return &host.FileWrite{Path: rel, Content: formatted}, nil
}

type parsedPackInfo struct {
	id       string
	name     string
	version  json.RawMessage
	behavior bool
	resource bool
	skin     bool
}

func addPackWrites(layout BedrockLayout, archive host.ArchiveReader, sourceOverride host.ArchiveReader,
	dir string, pack *parsedPackInfo, writes *[]host.PlannedWrite, packs *[]bedrockPackRecord) {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var targets []string
	if pack.behavior && layout.BehaviorPacks != "" {
		targets = append(targets, strings.TrimRight(layout.BehaviorPacks, "/")+"/"+pack.id+"/")
	}
	if pack.resource && layout.ResourcePacks != "" {
		targets = append(targets, strings.TrimRight(layout.ResourcePacks, "/")+"/"+pack.id+"/")
	}
	if pack.skin && layout.SkinPacks != "" {
		targets = append(targets, strings.TrimRight(layout.SkinPacks, "/")+"/"+pack.id+"/")
	}
	for _, target := range targets {
		for _, f := range archive.Files() {
			if !strings.HasPrefix(f, prefix) {
				continue
			}
			key := f
			*writes = append(*writes, host.PlannedWrite{
				Dest:          target + f[len(prefix):],
				SourceArchive: sourceOverride,
				SourceKey:     &key,
				Owned:         true,
			})
		}
	}
	if pack.behavior || pack.resource {
		kept := (*packs)[:0]
		for _, existing := range *packs {
			if !strings.EqualFold(existing.ID, pack.id) {
				kept = append(kept, existing)
			}
		}
		*packs = append(kept, bedrockPackRecord{
			ID:       pack.id,
			Version:  append(json.RawMessage(nil), pack.version...),
			Behavior: pack.behavior,
			Resource: pack.resource,
		})
	}
}

func findPackInArchive(ctx context.Context, archive host.ArchiveReader) (string, *parsedPackInfo, error) {
	dirs := manifestDirectories(archive.Files())
	if len(dirs) == 0 {
		return "", nil, nil
	}
	best := dirs[0]
	for _, d := range dirs[1:] {
		if pathDepth(d) < pathDepth(best) || (pathDepth(d) == pathDepth(best) && d < best) {
			best = d
		}
	}
	pack, err := readPackFromArchive(ctx, archive, best)
	return best, pack, err
}

func readPackFromArchive(ctx context.Context, archive host.ArchiveReader, dir string) (*parsedPackInfo, error) {
	p := manifestFileName
	if dir != "" {
		p = dir + "/" + manifestFileName
	}
	if !slices.Contains(archive.Files(), p) {
		return nil, nil
	}
	content, err := archive.Open(ctx, p)
	if err != nil {
		return nil, err
	}
	return parsePackManifest(content), nil
}

func parsePackManifest(data []byte) *parsedPackInfo {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(stripJSONExtensions(data), &raw); err != nil {
		return nil
	}
	headerRaw, ok := raw["header"]
	if !ok {
		return nil
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(headerRaw, &header); err != nil {
		return nil
	}
	uuidRaw, okUUID := header["uuid"]
	verRaw, okVer := header["version"]
	if !okUUID || !okVer {
		return nil
	}
	var uuid string
	if err := json.Unmarshal(uuidRaw, &uuid); err != nil || !uuidPattern.MatchString(uuid) {
		return nil
	}
	var name string
	if nameRaw, ok := header["name"]; ok {
		_ = json.Unmarshal(nameRaw, &name)
	}
	info := &parsedPackInfo{
		id:      strings.ToLower(uuid),
		name:    name,
		version: bytes.TrimSpace(verRaw),
	}
	if modulesRaw, ok := raw["modules"]; ok {
		var modules []struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(modulesRaw, &modules) == nil {
			for _, m := range modules {
				switch m.Type {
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
	return info
}

func readModNameStrict(manifestBytes []byte, identity, version string) (string, error) {
	data := bytes.TrimPrefix(manifestBytes, []byte{0xEF, 0xBB, 0xBF})
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return "", &lip.Error{
			Code:    lip.CodeOperationFailed,
			Message: fmt.Sprintf("Cannot install %s %s: invalid %s.", identity, version, manifestFileName),
			Err:     err,
		}
	}
	nameVal, ok := obj["name"]
	name, isStr := nameVal.(string)
	if !ok || !isStr || !modNamePattern.MatchString(name) {
		return "", &lip.Error{
			Code: lip.CodeOperationFailed,
			Message: fmt.Sprintf(
				"Cannot install %s %s: %s must be a JSON object with a valid \"name\".",
				identity, version, manifestFileName),
		}
	}
	return name, nil
}

func findWorldDir(files []string) (string, bool) {
	world, ok := "", false
	for _, f := range files {
		if f != levelDatFileName && !strings.HasSuffix(f, "/"+levelDatFileName) {
			continue
		}
		dir := pathParent(f)
		if !ok || pathDepth(dir) < pathDepth(world) || (pathDepth(dir) == pathDepth(world) && dir < world) {
			world, ok = dir, true
		}
	}
	return world, ok
}

func readLevelNameFromArchive(ctx context.Context, archive host.ArchiveReader, key string) (string, error) {
	if !slices.Contains(archive.Files(), key) {
		return "", nil
	}
	content, err := archive.Open(ctx, key)
	if err != nil {
		return "", err
	}
	line, _ := bufio.NewReader(bytes.NewReader(content)).ReadString('\n')
	return strings.TrimPrefix(line, "\uFEFF"), nil
}

func computeWorldName(levelName, hint string) string {
	if name := cleanWorldName(levelName); name != "" {
		return name
	}
	p := hint
	if u, err := url.Parse(hint); err == nil && u.Path != "" {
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

func manifestDirectories(files []string) []string {
	seen := map[string]bool{}
	var dirs []string
	for _, f := range files {
		if f == manifestFileName || strings.HasSuffix(f, "/"+manifestFileName) {
			d := pathParent(f)
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

func pathParent(p string) string {
	if k := strings.LastIndexByte(p, '/'); k >= 0 {
		return p[:k]
	}
	return ""
}

func pathDepth(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

func fullLayoutPath(root, rel string) string {
	p := filepath.FromSlash(rel)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(root, p)
}

func foldLayoutPath(p string) string {
	return strings.ToLower(strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/"))
}

func subdirsSorted(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// stripJSONExtensions removes UTF-8 BOM, // and /* */ comments, and trailing
// commas so Bedrock JSON files can be parsed with encoding/json.
func stripJSONExtensions(data []byte) []byte {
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

// zipBytesArchiveReader is an in-memory host.ArchiveReader backed by ZIP bytes.
type zipBytesArchiveReader struct {
	entries map[string][]byte
	files   []string
}

func newZipBytesArchiveReader(zipBytes []byte, label string) (*zipBytesArchiveReader, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, &lip.Error{
			Code:    lip.CodeInvalidPackage,
			Message: fmt.Sprintf("Archive '%s' is not a valid ZIP archive.", label),
			Err:     err,
		}
	}
	entries := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		key := f.Name
		if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, `\`) ||
			slices.Contains(strings.Split(key, "/"), "..") {
			return nil, &lip.Error{
				Code:    lip.CodeInvalidPackage,
				Message: fmt.Sprintf("Archive '%s' contains invalid entry path '%s'.", label, key),
			}
		}
		rc, err := f.Open()
		if err != nil {
			return nil, &lip.Error{
				Code:    lip.CodeInvalidPackage,
				Message: fmt.Sprintf("Cannot read entry '%s' from archive '%s'.", key, label),
				Err:     err,
			}
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, &lip.Error{
				Code:    lip.CodeInvalidPackage,
				Message: fmt.Sprintf("Cannot read entry '%s' from archive '%s'.", key, label),
				Err:     err,
			}
		}
		entries[key] = data
	}
	files := make([]string, 0, len(entries))
	for k := range entries {
		files = append(files, k)
	}
	sort.Strings(files)
	return &zipBytesArchiveReader{entries: entries, files: files}, nil
}

func (r *zipBytesArchiveReader) Files() []string { return r.files }

func (r *zipBytesArchiveReader) Open(ctx context.Context, file string) ([]byte, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	data, ok := r.entries[file]
	if !ok {
		return nil, os.ErrNotExist
	}
	return data, nil
}

func (r *zipBytesArchiveReader) Close() error { return nil }

// directoryArchiveReader is a host.ArchiveReader backed by a local directory.
type directoryArchiveReader struct {
	root  string
	files []string
}

func newDirectoryArchiveReader(root string) (*directoryArchiveReader, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(abs, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(abs, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return &directoryArchiveReader{root: abs, files: files}, nil
}

func (r *directoryArchiveReader) Files() []string { return r.files }

func (r *directoryArchiveReader) Open(ctx context.Context, file string) ([]byte, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return os.ReadFile(filepath.Join(r.root, filepath.FromSlash(file)))
}

func (r *directoryArchiveReader) Close() error { return nil }
