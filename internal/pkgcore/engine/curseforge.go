package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/archive"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/doc"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/semver"
)

// The packages of a source curseforge.com/<project>, which the engine
// defines itself from the files of that project of CurseForge instead of
// reading them from a repository (protocol/package.md, "CurseForge"), for
// LeviLauncher's client workspaces:
//
//   - one package per installable file (an available .mcaddon, .mcpack or
//     .mcworld with an https:// download URL), of the version <file id>.0.0,
//     -beta or -alpha by its release type;
//   - its entry is for the side "client" and the platform of the workspace,
//     has the file as its asset, and depends on curseforge.com/<modId>
//     ("*") for each required dependency of the file;
//   - a behavior pack and a resource pack released together as two files
//     (CurseForgeFileGroups) are one package: the package of either file
//     has both files as assets and the dependencies of both;
//   - the protocol makes the package depend on github.com/LiteLDev/bds with
//     the game lines of the file. A client workspace has no server package,
//     so instead a file whose game lines all miss the game of the workspace
//     (Options.GameVersion) is no package of it: a dependency on a project
//     installs its newest file for the game of the instance.
//
// A project of the class "Shaders" of Minecraft (Java Edition) holds shader
// packs written for Iris and OptiFine, which run on Bedrock with the mod
// Arke. Its packages are defined the same way, except that:
//
//   - its installable files are the .zip files, whatever their game
//     versions (those of Java Edition);
//   - the asset of a file is of the type "zip", extracted into a folder of
//     the shader pack folder of Arke, mods/arke/shaderpacks/<file name
//     without .zip>/, which Arke reads as it reads the .zip;
//   - the entry depends on github.com/LiteLDev/Arke ("*").

const (
	curseForgeHost = "curseforge.com"
	// CurseForgeAPI is where the CurseForge API is.
	CurseForgeAPI = "https://api.curseforge.com/v1"
	// curseForgeBedrock is the game id of Minecraft Bedrock.
	curseForgeBedrock = 78022
	// curseForgeJava and curseForgeShaders are the game id of Minecraft
	// (Java Edition) and the id of its class "Shaders".
	curseForgeJava    = 432
	curseForgeShaders = 6552
	// arkePackage is the mod that runs shader packs, and shaderPacksDir the
	// folder it reads them from.
	arkePackage    = "github.com/LiteLDev/Arke"
	shaderPacksDir = "mods/arke/shaderpacks/"
	// curseForgePageSize is how many files a page of the files of a project
	// has at most.
	curseForgePageSize = 50
)

// CurseForgeReader reads a URL of the CurseForge API (with its API key).
type CurseForgeReader func(ctx context.Context, url string) ([]byte, error)

var (
	curseForgeLocation = regexp.MustCompile(`(?i)^curseforge\.com/([1-9][0-9]*)$`)
	curseForgeGame     = regexp.MustCompile(`^([0-9]+)\.([0-9]+)(?:\.([0-9]+))?$`)
	curseForgeTypes    = []string{"mcaddon", "mcpack", "mcworld"}
)

// isCurseForge reports whether a remote repository location names packages
// of CurseForge.
func isCurseForge(spec string) bool { return curseForgeLocation.MatchString(spec) }

func curseForgeProjectID(spec string) string {
	if m := curseForgeLocation.FindStringSubmatch(spec); m != nil {
		return m[1]
	}
	return ""
}

// curseForgeProject is the packages of a project, from the highest version
// to the lowest.
type curseForgeProject struct {
	packages []curseForgePackage
}

type curseForgePackage struct {
	version semver.Version
	// file is the package file, as lip.toml.
	file []byte
}

func (p *curseForgeProject) versions() []specVersion {
	out := make([]specVersion, len(p.packages))
	for i, pkg := range p.packages {
		out[i] = specVersion{Version: pkg.version, Tag: pkg.version.String()}
	}
	return out
}

func (p *curseForgeProject) packageFile(v semver.Version) []byte {
	for _, pkg := range p.packages {
		if pkg.version.Equal(v) {
			return pkg.file
		}
	}
	return nil
}

// cfFile is the members of a file of the API that the engine reads.
type cfFile struct {
	ID           *json.Number `json:"id"`
	IsAvailable  *bool        `json:"isAvailable"`
	DownloadURL  *string      `json:"downloadUrl"`
	FileName     *string      `json:"fileName"`
	ReleaseType  *json.Number `json:"releaseType"`
	FileDate     *string      `json:"fileDate"`
	GameVersions []any        `json:"gameVersions"`
	Dependencies []struct {
		RelationType *json.Number `json:"relationType"`
		ModID        *json.Number `json:"modId"`
	} `json:"dependencies"`
}

// loadCurseForge reads the project of a location and its files.
func loadCurseForge(ctx context.Context, spec string, read CurseForgeReader, platform, gameVersion string) (
	*curseForgeProject, error) {
	project := curseForgeProjectID(spec)
	id := curseForgeHost + "/" + project
	if read == nil {
		return nil, unavailablef(nil, "This build of LeviLauncher has no CurseForge API key, so it cannot"+
			" read the project %s of CurseForge.", id)
	}
	get := func(url string) (json.RawMessage, error) {
		body, err := read(ctx, url)
		if err != nil {
			if isContextError(err) {
				return nil, err
			}
			return nil, unavailablef(err, "Could not read %s of CurseForge.", url)
		}
		var resp struct {
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(body, &resp) != nil || len(resp.Data) == 0 {
			return nil, unavailablef(nil, "CurseForge answered about %s in a form the package manager does"+
				" not read.", id)
		}
		return resp.Data, nil
	}

	data, err := get(CurseForgeAPI + "/mods/" + project)
	if err != nil {
		return nil, err
	}
	var info struct {
		GameID  *json.Number `json:"gameId"`
		ClassID *json.Number `json:"classId"`
		Name    *string      `json:"name"`
		Summary *string      `json:"summary"`
		Logo    *struct {
			ThumbnailURL string `json:"thumbnailUrl"`
			URL          string `json:"url"`
		} `json:"logo"`
	}
	if json.Unmarshal(data, &info) != nil || info.GameID == nil {
		return nil, unavailablef(nil, "CurseForge describes the project %s in a form the package manager"+
			" does not read.", id)
	}
	shaders := false
	if game, err := info.GameID.Int64(); err != nil || game != curseForgeBedrock {
		class := int64(0)
		if info.ClassID != nil {
			class, _ = info.ClassID.Int64()
		}
		if err != nil || game != curseForgeJava || class != curseForgeShaders {
			return nil, unavailablef(nil, "The project %s of CurseForge is not one of Minecraft Bedrock.", id)
		}
		shaders = true
	}
	described := curseForgeInfo{name: info.Name, shaders: shaders}
	if info.Summary != nil {
		described.summary = strings.TrimSpace(*info.Summary)
	}
	if info.Logo != nil {
		// The package file takes only an https logo.
		for _, u := range []string{info.Logo.ThumbnailURL, info.Logo.URL} {
			if strings.HasPrefix(u, "https://") {
				described.logo = u
				break
			}
		}
	}
	game, hasGame := parseClientGame(gameVersion)
	// The game versions of a shader pack are of Java Edition.
	hasGame = hasGame && !shaders

	var all []cfFile
	for index := 0; ; index += curseForgePageSize {
		data, err := get(fmt.Sprintf("%s/mods/%s/files?index=%d&pageSize=%d", CurseForgeAPI, project, index,
			curseForgePageSize))
		if err != nil {
			return nil, err
		}
		var files []json.RawMessage
		if json.Unmarshal(data, &files) != nil {
			return nil, unavailablef(nil, "CurseForge lists the files of %s in a form the package manager"+
				" does not read.", id)
		}
		for _, raw := range files {
			var f cfFile
			if json.Unmarshal(raw, &f) != nil {
				continue
			}
			if hasGame {
				if lines := curseForgeGameLines(f.GameVersions); len(lines) > 0 &&
					!slices.ContainsFunc(lines, func(l gameLine) bool { return l.contains(game) }) {
					continue
				}
			}
			if curseForgeInstallable(f, shaders) {
				all = append(all, f)
			}
		}
		if len(files) < curseForgePageSize {
			break
		}
	}
	infos := make([]CurseForgeFileInfo, len(all))
	byID := map[int64]cfFile{}
	for i, f := range all {
		infos[i] = f.info()
		byID[infos[i].ID] = f
	}
	groups := map[int64][]int64{}
	if !shaders {
		groups = CurseForgeFileGroups(infos)
	}
	out := &curseForgeProject{}
	for i, f := range all {
		files := []cfFile{f}
		for _, sibling := range groups[infos[i].ID] {
			if sibling != infos[i].ID {
				files = append(files, byID[sibling])
			}
		}
		if pkg, ok := curseForgePackageOf(id, described, files, platform); ok {
			out.packages = append(out.packages, pkg)
		}
	}
	slices.SortStableFunc(out.packages, func(a, b curseForgePackage) int {
		return semver.ComparePrecedence(b.version, a.version)
	})
	return out, nil
}

// curseForgeInstallable reports whether a file is installable: available,
// with an https:// download URL and a file of an installable type (a .zip
// for a shader pack).
func curseForgeInstallable(f cfFile, shaders bool) bool {
	if f.ID == nil || f.IsAvailable == nil || !*f.IsAvailable || f.DownloadURL == nil ||
		!strings.HasPrefix(*f.DownloadURL, "https://") || f.FileName == nil {
		return false
	}
	if number, ok := new(big.Int).SetString(f.ID.String(), 10); !ok || number.Sign() < 0 {
		return false
	}
	if shaders {
		return shaderPackFolder(*f.FileName) != ""
	}
	return curseForgeType(*f.FileName) != ""
}

// shaderPackFolder is the folder of the shader pack folder of Arke that a
// shader pack file is extracted into: its name without .zip, with the
// characters a Windows file name cannot have replaced by '_' and without
// trailing dots and spaces; "" when the file is no .zip.
func shaderPackFolder(fileName string) string {
	base := path.Base(strings.ReplaceAll(fileName, `\`, "/"))
	if len(base) <= len(".zip") || !strings.EqualFold(base[len(base)-len(".zip"):], ".zip") {
		return ""
	}
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, base[:len(base)-len(".zip")])
	base = strings.TrimRight(strings.TrimSpace(base), ". ")
	if base == "" || base == "." || base == ".." {
		return ""
	}
	return base
}

// curseForgeType is the asset type of a file name, or "".
func curseForgeType(name string) string {
	for _, t := range curseForgeTypes {
		if len(name) > len(t) && strings.EqualFold(name[len(name)-len(t)-1:], "."+t) {
			return t
		}
	}
	return ""
}

// info is the file as CurseForgeFileGroups reads it.
func (f cfFile) info() CurseForgeFileInfo {
	out := CurseForgeFileInfo{}
	if f.ID != nil {
		out.ID, _ = f.ID.Int64()
	}
	if f.FileName != nil {
		out.FileName = *f.FileName
	}
	if f.ReleaseType != nil {
		out.ReleaseType, _ = f.ReleaseType.Int64()
	}
	if f.FileDate != nil {
		out.FileDate, _ = time.Parse(time.RFC3339Nano, *f.FileDate)
	}
	for _, v := range f.GameVersions {
		if s, ok := v.(string); ok {
			out.GameVersions = append(out.GameVersions, s)
		}
	}
	return out
}

// curseForgeInfo is what the package file of a file of a project says of
// the project: its name (nil for none), summary and logo ("" for none).
type curseForgeInfo struct {
	name    *string
	summary string
	logo    string
	// shaders: the project is of shader packs, which Arke runs.
	shaders bool
}

// curseForgePackageOf is the package of the installable file files[0],
// whose assets are files (the file and the files released with it), or
// false when it cannot be written.
func curseForgePackageOf(id string, project curseForgeInfo, files []cfFile, platform string) (curseForgePackage, bool) {
	f := files[0]
	number, ok := new(big.Int).SetString(f.ID.String(), 10)
	if !ok {
		return curseForgePackage{}, false
	}
	releaseType := int64(0)
	if f.ReleaseType != nil {
		releaseType, _ = f.ReleaseType.Int64()
	}
	v, err := semver.ParseStrict(curseForgeVersion(number.String(), releaseType))
	if err != nil {
		return curseForgePackage{}, false
	}

	entry := doc.NewObject()
	entry.Set("side", pkgmodel.SideClient)
	entry.Set("platform", platform)
	deps := doc.NewObject()
	var assets []any
	for _, file := range files {
		for _, d := range file.Dependencies {
			if d.RelationType == nil || d.ModID == nil {
				continue
			}
			relation, err1 := d.RelationType.Int64()
			mod, err2 := d.ModID.Int64()
			if dep := curseForgeHost + "/" + strconv.FormatInt(mod, 10); err1 == nil && err2 == nil &&
				relation == 3 && mod > 0 && dep != id {
				deps.Set(dep, "*")
			}
		}
		asset := doc.NewObject()
		if project.shaders {
			placement := doc.NewObject()
			placement.Set("src", "")
			placement.Set("dest", shaderPacksDir+shaderPackFolder(*file.FileName)+"/")
			asset.Set("type", string(pkgmodel.AssetZip))
			asset.Set("urls", []any{*file.DownloadURL})
			asset.Set("place", []any{placement})
		} else {
			asset.Set("type", curseForgeType(*file.FileName))
			asset.Set("urls", []any{*file.DownloadURL})
		}
		assets = append(assets, asset)
	}
	if project.shaders {
		deps.Set(arkePackage, "*")
	}
	if len(deps.Keys()) > 0 {
		entry.Set("deps", deps)
	}
	entry.Set("assets", assets)

	meta := doc.NewObject()
	if project.name != nil {
		meta.Set("name", *project.name)
	}
	if project.summary != "" {
		meta.Set("description", project.summary)
	} else {
		meta.Set("description", fmt.Sprintf("The file %s of %s on CurseForge.", number, id))
	}
	if project.logo != "" {
		meta.Set("logo", project.logo)
	}
	variants := doc.NewObject()
	variants.Set("", []any{entry})
	file := doc.NewObject()
	file.Set("format", json.Number(strconv.Itoa(pkgmodel.Format)))
	file.Set("id", id)
	file.Set("version", v.String())
	file.Set("info", meta)
	file.Set("variants", variants)
	b, err := doc.MarshalTOML(file)
	if err != nil {
		return curseForgePackage{}, false
	}
	return curseForgePackage{version: v, file: b}, true
}

// CurseForgeFileVersion is the version of the package of the file fileID
// of a CurseForge project, whose release type (1 release, 2 beta, 3 alpha)
// is releaseType.
func CurseForgeFileVersion(fileID, releaseType int64) string {
	return curseForgeVersion(strconv.FormatInt(fileID, 10), releaseType)
}

// curseForgeVersion is <file id>.0.0, -beta or -alpha by the release type.
func curseForgeVersion(fileID string, releaseType int64) string {
	version := fileID + ".0.0"
	switch releaseType {
	case 1:
	case 2:
		version += "-beta"
	default:
		version += "-alpha"
	}
	return version
}

// gameLine is a game version 1.<minor>.<from> and its hotfixes, up to
// 1.<minor>.<from+9>.
type gameLine struct{ minor, from int64 }

func (l gameLine) contains(g gameLine) bool {
	return g.minor == l.minor && g.from >= l.from && g.from < l.from+10
}

// curseForgeGameLines are the game lines of the gameVersions of a file: a
// string of two or three decimal numbers names the game 1.B.C for 1.B and
// 1.B.C, and 1.A.B for A.B and A.B.C when A is not 1 (CurseForge names the
// game 1.26.60 as 26.60); the line of 1.X.P is 1.X.L to 1.X.L+9, L the patch
// rounded down to a multiple of 10. Other strings are ignored.
func curseForgeGameLines(versions []any) []gameLine {
	var lines []gameLine
	for _, v := range versions {
		s, ok := v.(string)
		if !ok {
			continue
		}
		m := curseForgeGame.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		first, err1 := strconv.ParseInt(m[1], 10, 64)
		second, err2 := strconv.ParseInt(m[2], 10, 64)
		third := int64(0)
		var err3 error
		if m[3] != "" {
			third, err3 = strconv.ParseInt(m[3], 10, 64)
		}
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		minor, patch := first, second
		if first == 1 {
			minor, patch = second, third
		}
		line := gameLine{minor: minor, from: patch / 10 * 10}
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

// parseClientGame reads the game version of a client instance ("1.21.130.3",
// or "1.21.13001.0" where the patch and hotfix are packed together) as the
// minor version and the patch; false when it is none.
func parseClientGame(v string) (gameLine, bool) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 3 || parts[0] != "1" {
		return gameLine{}, false
	}
	minor, err1 := strconv.ParseInt(parts[1], 10, 64)
	patch, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil {
		return gameLine{}, false
	}
	if patch >= 1000 {
		patch /= 100
	}
	return gameLine{minor: minor, from: patch}, true
}

// curseForgeProject reads the files of a project once per provider.
func (p *provider) curseForgeProject(ctx context.Context, spec string) (*curseForgeProject, error) {
	return p.curseForge.do(curseForgeProjectID(spec), func() (*curseForgeProject, error) {
		return loadCurseForge(ctx, spec, p.readCurseForge, p.platform, p.gameVersion)
	})
}

// openCurseForge is the archive of a package of CurseForge: its package
// file alone, keyed like the archive of a version of a repository.
func (p *provider) openCurseForge(ctx context.Context, spec string, v semver.Version) (*archiveHandle, error) {
	project, err := p.curseForgeProject(ctx, spec)
	if err != nil {
		return nil, err
	}
	file := project.packageFile(v)
	if file == nil {
		return nil, unavailablef(nil, "%s has no version %s (any more). Check the version.", spec, v)
	}
	return &archiveHandle{Key: spec + "@" + v.String(),
		Source: archive.NewSingleFileSource(archive.PackageFileName, file)}, nil
}
