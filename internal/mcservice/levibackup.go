package mcservice

// The .levibackup format (schema 2), shared with LeviLauncher-Android: a zip
// with manifest.json and these sections:
//
//	worlds/<folder>/...                 a world folder
//	packs/{behavior,resource,skin}/<uuid>/...
//	config/mcmod/<mod>/<path>           a configuration file of a Mod,
//	                                    <path> relative to the Mod folder
//	packages.json                       the explicit packages of
//	                                    .lip/state.json, reinstalled on restore
//	platform/<rid>/...                  data only that platform can use
//
// This launcher writes its platform data under platform/win-x64/: the other
// game data as platform/win-x64/<gdk|uwp>/gameData/<path> and the Mod folders
// no package owns as platform/win-x64/mods/<folder>/. The manifest's
// "platform" object records, per RID, how to put the portable sections back
// where they came from on the same platform.
//
// Restoring converts the extracted sections into the layout of the older
// backup-manifest.json archives (gameData/..., mods/raw/...), so both
// formats share the conflict preview and the restore.

import (
	"archive/zip"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/modconfig"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

const (
	levibackupFormat        = "levimc_instance_backup"
	levibackupSchemaVersion = 2
	levibackupManifestName  = "manifest.json"
	levibackupPackagesName  = "packages.json"
	levibackupExtension     = ".levibackup"
	levibackupApp           = "LeviLauncher"
	// levibackupRID is the platform of the game this launcher runs (also
	// through Wine on macOS).
	levibackupRID = "win-x64"

	levibackupSectionWorlds   = "worlds"
	levibackupSectionPacks    = "packs"
	levibackupSectionConfig   = "config"
	levibackupSectionPackages = "packages"
	levibackupSectionPlatform = "platform"
)

// levibackupPackKinds maps the pack folders of com.mojang to the kind in
// packs/<kind>/.
var levibackupPackKinds = map[string]string{
	"behavior_packs": "behavior",
	"resource_packs": "resource",
	"skin_packs":     "skin",
}

type levibackupManifest struct {
	Format        string                        `json:"format"`
	SchemaVersion int                           `json:"schemaVersion"`
	CreatedAt     string                        `json:"createdAt"`
	Source        levibackupSource              `json:"source"`
	Sections      []string                      `json:"sections"`
	Platform      map[string]levibackupPlatform `json:"platform,omitempty"`
}

type levibackupSource struct {
	App          string `json:"app"`
	RID          string `json:"rid"`
	GameVersion  string `json:"gameVersion"`
	InstanceName string `json:"instanceName"`
}

// levibackupPlatform is what this launcher records for its own RID.
type levibackupPlatform struct {
	// PackageType is "gdk" or "uwp": the layout of the game data.
	PackageType string `json:"packageType,omitempty"`
	// GameDataMode is "safe" or "full".
	GameDataMode string `json:"gameDataMode,omitempty"`
	// Origins maps a world or pack folder of the portable sections
	// ("worlds/<folder>", "packs/<kind>/<uuid>") to the path it came from,
	// relative to the game data folder and '/'-separated.
	Origins map[string]string `json:"origins,omitempty"`
}

type levibackupPackages struct {
	Packages []levibackupPackage `json:"packages"`
}

type levibackupPackage struct {
	ID      string `json:"id"`
	Variant string `json:"variant,omitempty"`
	Version string `json:"version"`
}

// levibackupMapper maps the archive paths of the older layout, which the
// backup writer produces, to the sections of a .levibackup.
type levibackupMapper struct {
	gameDataPath string
	packageType  string
	sections     map[string]bool
	origins      map[string]string
	packUUIDs    map[string]string
}

func newLevibackupMapper(gameDataPath, packageType string) *levibackupMapper {
	return &levibackupMapper{
		gameDataPath: gameDataPath,
		packageType:  packageType,
		sections:     map[string]bool{},
		origins:      map[string]string{},
		packUUIDs:    map[string]string{},
	}
}

func (m *levibackupMapper) platformPrefix() string {
	return path.Join(levibackupSectionPlatform, levibackupRID)
}

// mapName is the .levibackup path of an archive path of the older layout,
// or "" for an entry to leave out.
func (m *levibackupMapper) mapName(name string) string {
	switch {
	case name == instanceBackupScopeGameData || name == "mods" || name == "mods/raw":
		return ""
	case strings.HasPrefix(name, "mods/raw/"):
		m.sections[levibackupSectionPlatform] = true
		return path.Join(m.platformPrefix(), "mods", strings.TrimPrefix(name, "mods/raw/"))
	case strings.HasPrefix(name, instanceBackupScopeGameData+"/"):
		rel := strings.TrimPrefix(name, instanceBackupScopeGameData+"/")
		if mapped, handled := m.portable(rel); handled {
			return mapped
		}
		m.sections[levibackupSectionPlatform] = true
		return path.Join(m.platformPrefix(), m.packageType, instanceBackupScopeGameData, rel)
	}
	return name
}

// portable maps a game data path to the worlds or packs section. handled is
// false for a path that belongs to the platform data.
func (m *levibackupMapper) portable(rel string) (string, bool) {
	parts := strings.Split(rel, "/")
	var prefix, rest []string
	switch {
	case len(parts) >= 5 && parts[0] == "Users" && parts[2] == "games" && parts[3] == "com.mojang":
		prefix, rest = parts[:4], parts[4:]
	case len(parts) >= 3 && parts[0] == "games" && parts[1] == "com.mojang":
		prefix, rest = parts[:2], parts[2:]
	default:
		return "", false
	}
	root := rest[0]
	var key string
	switch {
	case root == "minecraftWorlds":
		if len(rest) == 1 {
			return "", true
		}
		key = path.Join(levibackupSectionWorlds, rest[1])
	case levibackupPackKinds[root] != "":
		if len(rest) == 1 {
			return "", true
		}
		key = path.Join(levibackupSectionPacks, levibackupPackKinds[root], m.packUUID(path.Join(append(append([]string{}, prefix...), root, rest[1])...)))
	default:
		return "", false
	}
	if len(rest) == 2 && !m.isDir(path.Join(rel)) {
		// A loose file directly in a world or pack root.
		return "", false
	}
	origin := path.Join(append(append([]string{}, prefix...), root, rest[1])...)
	if recorded, ok := m.origins[key]; ok && recorded != origin {
		// The same world folder or pack UUID in another place: keep it with
		// the platform data rather than merging the two.
		return "", false
	}
	m.origins[key] = origin
	section, _, _ := strings.Cut(key, "/")
	m.sections[section] = true
	return path.Join(append([]string{key}, rest[2:]...)...), true
}

func (m *levibackupMapper) isDir(rel string) bool {
	return utils.DirExists(filepath.Join(m.gameDataPath, filepath.FromSlash(rel)))
}

// packUUID is the header UUID of the pack at rel (relative to the game
// data), or its folder name when it has none.
func (m *levibackupMapper) packUUID(rel string) string {
	if uuid, ok := m.packUUIDs[rel]; ok {
		return uuid
	}
	uuid := path.Base(rel)
	dir := filepath.Join(m.gameDataPath, filepath.FromSlash(rel))
	if meta, ok := readInstanceBackupPackMetadata(dir, "", rel); ok && meta.UUID != "" {
		uuid = sanitizeInstanceBackupSegment(strings.ToLower(meta.UUID), uuid)
	}
	m.packUUIDs[rel] = uuid
	return uuid
}

// writeLevibackupModConfigs writes config/mcmod/<folder>/<path> for the
// configuration files of the Mod folders a package owns (the others are
// whole under the platform data).
func writeLevibackupModConfigs(sink *instanceBackupZipSink, modsPath string, packages []types.InstanceBackupModsPackage, sections map[string]bool) error {
	var folders []string
	for _, item := range packages {
		folders = append(folders, item.Folders...)
	}
	sort.Strings(folders)
	for _, folder := range folders {
		modDir := filepath.Join(modsPath, folder)
		for _, rel := range modconfig.Files(modDir) {
			src := filepath.Join(modDir, filepath.FromSlash(rel))
			info, err := os.Stat(src)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if err := writeFileToZip(sink, path.Join(levibackupSectionConfig, "mcmod", folder, rel), src, info); err != nil {
				return err
			}
			sections[levibackupSectionConfig] = true
		}
	}
	return nil
}

// levibackupPackageList is the packages.json content: the explicit packages.
func levibackupPackageList(items []types.InstanceBackupModsPackage) levibackupPackages {
	out := levibackupPackages{Packages: []levibackupPackage{}}
	for _, item := range items {
		if !item.ExplicitInstalled {
			continue
		}
		// The recorded identity, else the package id and the variant the
		// frontend identifier names.
		id, variant, _ := strings.Cut(strings.TrimSpace(instanceBackupPackageRestoreIdentifier(item)), "#")
		if strings.TrimSpace(item.Identity) == "" && strings.TrimSpace(item.PackageID) != "" {
			_, variant, _ = strings.Cut(strings.TrimSpace(item.Identifier), "#")
			id = strings.TrimSpace(item.PackageID)
		}
		if id == "" || strings.TrimSpace(item.Version) == "" {
			continue
		}
		out.Packages = append(out.Packages, levibackupPackage{ID: id, Variant: variant, Version: strings.TrimSpace(item.Version)})
	}
	return out
}

func writeLevibackupJSON(zw *zip.Writer, name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return wrapInstanceBackupWriteError(err)
	}
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(0o644)
	w, err := zw.CreateHeader(header)
	if err != nil {
		return wrapInstanceBackupWriteError(err)
	}
	if _, err := w.Write(data); err != nil {
		return wrapInstanceBackupWriteError(err)
	}
	return nil
}

func sortedSections(set map[string]bool) []string {
	out := []string{}
	for _, s := range []string{levibackupSectionWorlds, levibackupSectionPacks, levibackupSectionConfig, levibackupSectionPackages, levibackupSectionPlatform} {
		if set[s] {
			out = append(out, s)
		}
	}
	return out
}

// isLevibackupManifest reports whether data is a .levibackup manifest.
func parseLevibackupManifest(data []byte) (levibackupManifest, bool) {
	var probe struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(utils.JsonCompatBytes(data), &probe) != nil || probe.Format != levibackupFormat {
		return levibackupManifest{}, false
	}
	var manifest levibackupManifest
	if err := json.Unmarshal(utils.JsonCompatBytes(data), &manifest); err != nil {
		return levibackupManifest{}, false
	}
	return manifest, true
}

// inspectLevibackupArchive builds the archive description of a .levibackup:
// the scopes and packages its sections restore.
func inspectLevibackupArchive(archivePath string, files []*zip.File, manifest levibackupManifest) (instanceBackupArchive, error) {
	if manifest.SchemaVersion < 1 || manifest.SchemaVersion > levibackupSchemaVersion {
		return instanceBackupArchive{}, wrapInstanceBackupInvalidError(os.ErrInvalid)
	}
	var pkgs []types.InstanceBackupModsPackage
	if data, err := readInstanceBackupZipFile(files, levibackupPackagesName); err == nil {
		var list levibackupPackages
		if err := json.Unmarshal(utils.JsonCompatBytes(data), &list); err != nil {
			return instanceBackupArchive{}, wrapInstanceBackupInvalidError(err)
		}
		for _, p := range list.Packages {
			id := strings.TrimSpace(p.ID)
			if id == "" || strings.TrimSpace(p.Version) == "" {
				continue
			}
			identity := id
			if v := strings.TrimSpace(p.Variant); v != "" {
				identity = id + "#" + v
			}
			pkgs = append(pkgs, types.InstanceBackupModsPackage{
				Identifier: identity, PackageID: id, Identity: identity,
				Version: strings.TrimSpace(p.Version), ExplicitInstalled: true,
			})
		}
	}
	own := manifest.Platform[levibackupRID]
	platformMods := "platform/" + levibackupRID + "/mods/"
	hasGameData, hasMods := false, len(pkgs) > 0
	for _, f := range files {
		name := normalizeInstanceBackupZipEntryName(f.Name)
		switch {
		case strings.HasPrefix(name, levibackupSectionWorlds+"/"), strings.HasPrefix(name, levibackupSectionPacks+"/"):
			hasGameData = true
		case strings.HasPrefix(name, "config/mcmod/"), strings.HasPrefix(name, platformMods):
			hasMods = true
		case strings.HasPrefix(name, "platform/"+levibackupRID+"/"+own.PackageType+"/gameData/") && own.PackageType != "":
			hasGameData = true
		}
	}
	scopes := []string{}
	if hasGameData {
		scopes = append(scopes, instanceBackupScopeGameData)
	}
	if hasMods {
		scopes = append(scopes, instanceBackupScopeMods)
	}
	if len(scopes) == 0 {
		return instanceBackupArchive{}, wrapInstanceBackupInvalidError(os.ErrInvalid)
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, manifest.CreatedAt)
	legacy := instanceBackupManifest{
		FormatVersion:  instanceBackupFormatVersion,
		Name:           manifest.Source.InstanceName,
		GameVersion:    manifest.Source.GameVersion,
		CreatedAt:      createdAt,
		SelectedScopes: scopes,
		ScopeModes:     map[string]string{},
		Packages:       pkgs,
	}
	if hasGameData {
		legacy.ScopeModes[instanceBackupScopeGameData] = instanceBackupModeSafe
	}
	archive := instanceBackupArchive{
		manifest:     legacy,
		gameDataRoot: instanceBackupScopeGameData,
		modsRawRoot:  path.Join("mods", "raw"),
		levibackup:   &manifest,
	}
	archive.info = buildInstanceBackupArchiveInfo(archivePath, archive)
	archive.info.Type = ""
	return archive, nil
}

// prepareLevibackupRestore converts the extracted sections in tempDir into
// the older layout for the target instance, and sets the game data mode the
// restore uses. The configuration files stay in config/ for
// restoreLevibackupModConfigs.
func prepareLevibackupRestore(tempDir string, archive *instanceBackupArchive, target instanceBackupContext) error {
	manifest := archive.levibackup
	own, samePlatform := manifest.Platform[levibackupRID]
	samePlatform = samePlatform && manifest.Source.RID == levibackupRID &&
		own.PackageType == target.packageType
	gameData := filepath.Join(tempDir, instanceBackupScopeGameData)

	// Platform data first: it is the original layout.
	if samePlatform {
		src := filepath.Join(tempDir, "platform", levibackupRID, own.PackageType, instanceBackupScopeGameData)
		if utils.DirExists(src) {
			if err := moveDirContents(src, gameData); err != nil {
				return err
			}
		}
		if own.GameDataMode == instanceBackupModeFull {
			archive.manifest.ScopeModes[instanceBackupScopeGameData] = instanceBackupModeFull
		}
	}
	src := filepath.Join(tempDir, "platform", levibackupRID, "mods")
	if utils.DirExists(src) && manifest.Source.RID == levibackupRID {
		if err := moveDirContents(src, filepath.Join(tempDir, "mods", "raw")); err != nil {
			return err
		}
	}

	mojang := levibackupTargetMojangRoots(target)
	place := func(key, defaultParent, folder string) error {
		from := filepath.Join(tempDir, filepath.FromSlash(key))
		dest := path.Join(defaultParent, folder)
		if samePlatform {
			if origin := strings.TrimSpace(own.Origins[key]); origin != "" && normalizeInstanceBackupZipEntryName(origin) == origin {
				// Back where it came from, unless that is a player neither
				// the target nor the restored platform data has: then the
				// default folder, keeping the original folder name.
				parts := strings.Split(origin, "/")
				if len(parts) > 2 && parts[0] == "Users" && !strings.EqualFold(parts[1], "Shared") &&
					!utils.DirExists(filepath.Join(target.gameDataPath, "Users", parts[1])) &&
					!utils.DirExists(filepath.Join(gameData, "Users", parts[1])) {
					dest = path.Join(defaultParent, path.Base(origin))
				} else {
					dest = origin
				}
			}
		}
		return moveDirContents(from, filepath.Join(gameData, filepath.FromSlash(dest)))
	}
	if entries, err := os.ReadDir(filepath.Join(tempDir, levibackupSectionWorlds)); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				if err := place(path.Join(levibackupSectionWorlds, e.Name()), path.Join(mojang.worlds, "minecraftWorlds"), e.Name()); err != nil {
					return err
				}
			}
		}
	}
	for root, kind := range levibackupPackKinds {
		entries, err := os.ReadDir(filepath.Join(tempDir, levibackupSectionPacks, kind))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				if err := place(path.Join(levibackupSectionPacks, kind, e.Name()), path.Join(mojang.packs, root), e.Name()); err != nil {
					return err
				}
			}
		}
	}
	if archive.manifest.ScopeModes[instanceBackupScopeGameData] != "" {
		if err := os.MkdirAll(gameData, 0o755); err != nil {
			return wrapInstanceBackupExtractError(err)
		}
	}
	return nil
}

type levibackupMojangRoots struct {
	worlds string // the com.mojang folder worlds go to, relative to the game data
	packs  string // the com.mojang folder packs go to
}

// levibackupTargetMojangRoots are the com.mojang folders of the target: on
// GDK the worlds of its first player (Shared when it has none yet) and the
// packs of Shared.
func levibackupTargetMojangRoots(target instanceBackupContext) levibackupMojangRoots {
	if target.packageType == "uwp" {
		return levibackupMojangRoots{worlds: "games/com.mojang", packs: "games/com.mojang"}
	}
	player := "Shared"
	if entries, err := os.ReadDir(filepath.Join(target.gameDataPath, "Users")); err == nil {
		names := []string{}
		for _, e := range entries {
			if e.IsDir() && !strings.EqualFold(e.Name(), "Shared") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			player = names[0]
		}
	}
	return levibackupMojangRoots{
		worlds: path.Join("Users", player, "games", "com.mojang"),
		packs:  path.Join("Users", "Shared", "games", "com.mojang"),
	}
}

// moveDirContents moves the entries of src into dst (merging directories).
func moveDirContents(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return wrapInstanceBackupExtractError(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return wrapInstanceBackupExtractError(err)
	}
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if info, err := os.Stat(to); err == nil && info.IsDir() && e.IsDir() {
			if err := moveDirContents(from, to); err != nil {
				return err
			}
			continue
		}
		_ = os.RemoveAll(to)
		if err := os.Rename(from, to); err != nil {
			return wrapInstanceBackupExtractError(err)
		}
	}
	return nil
}

// restoreLevibackupModConfigs copies config/mcmod/<folder>/<path> into the
// Mod folders that exist after the packages were reinstalled; it returns the
// folders whose Mod is missing.
func restoreLevibackupModConfigs(tempDir string, modsPath string) ([]string, error) {
	root := filepath.Join(tempDir, levibackupSectionConfig, "mcmod")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil
	}
	var missing []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		modDir := filepath.Join(modsPath, e.Name())
		if !utils.DirExists(modDir) {
			missing = append(missing, e.Name())
			continue
		}
		if err := copyDirContents(filepath.Join(root, e.Name()), modDir, nil); err != nil {
			return missing, err
		}
	}
	return missing, nil
}

// writeLevibackupMetadata writes manifest.json and packages.json; it returns
// an error code.
func writeLevibackupMetadata(zw *zip.Writer, ctx instanceBackupContext, now time.Time, selectedScopes []string,
	scopeModes map[string]string, pkgList []types.InstanceBackupModsPackage, mapper *levibackupMapper) string {
	modsSelected := containsString(selectedScopes, instanceBackupScopeMods)
	packageList := levibackupPackageList(pkgList)
	if modsSelected && len(packageList.Packages) > 0 {
		mapper.sections[levibackupSectionPackages] = true
	}
	gameDataMode := ""
	if containsString(selectedScopes, instanceBackupScopeGameData) {
		gameDataMode = scopeModes[instanceBackupScopeGameData]
	}
	manifest := levibackupManifest{
		Format:        levibackupFormat,
		SchemaVersion: levibackupSchemaVersion,
		CreatedAt:     now.UTC().Format(time.RFC3339),
		Source: levibackupSource{
			App:          levibackupApp,
			RID:          levibackupRID,
			GameVersion:  ctx.gameVersion,
			InstanceName: ctx.info.Name,
		},
		Sections: sortedSections(mapper.sections),
		Platform: map[string]levibackupPlatform{levibackupRID: {
			PackageType:  ctx.packageType,
			GameDataMode: gameDataMode,
			Origins:      mapper.origins,
		}},
	}
	if err := writeLevibackupJSON(zw, levibackupManifestName, manifest); err != nil {
		return mapInstanceBackupErrorCode(err)
	}
	if mapper.sections[levibackupSectionPackages] {
		if err := writeLevibackupJSON(zw, levibackupPackagesName, packageList); err != nil {
			return mapInstanceBackupErrorCode(err)
		}
	}
	return ""
}
