package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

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
//     has the file as its one asset, and depends on curseforge.com/<modId>
//     ("*") for each required dependency of the file;
//   - the protocol makes the package depend on github.com/LiteLDev/bds with
//     the game lines of the file. A client workspace has no server package,
//     so instead a file whose game lines all miss the game of the workspace
//     (Options.GameVersion) is no package of it: a dependency on a project
//     installs its newest file for the game of the instance.

const (
	curseForgeHost = "curseforge.com"
	// CurseForgeAPI is where the CurseForge API is.
	CurseForgeAPI = "https://api.curseforge.com/v1"
	// curseForgeBedrock is the game id of Minecraft Bedrock.
	curseForgeBedrock = 78022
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
		GameID *json.Number `json:"gameId"`
		Name   *string      `json:"name"`
	}
	if json.Unmarshal(data, &info) != nil || info.GameID == nil {
		return nil, unavailablef(nil, "CurseForge describes the project %s in a form the package manager"+
			" does not read.", id)
	}
	if game, err := info.GameID.Int64(); err != nil || game != curseForgeBedrock {
		return nil, unavailablef(nil, "The project %s of CurseForge is not one of Minecraft Bedrock.", id)
	}
	game, hasGame := parseClientGame(gameVersion)

	out := &curseForgeProject{}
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
			if pkg, ok := curseForgePackageOf(id, info.Name, f, platform); ok {
				out.packages = append(out.packages, pkg)
			}
		}
		if len(files) < curseForgePageSize {
			break
		}
	}
	slices.SortStableFunc(out.packages, func(a, b curseForgePackage) int {
		return semver.ComparePrecedence(b.version, a.version)
	})
	return out, nil
}

// curseForgePackageOf is the package of a file, or false when the file is
// not installable.
func curseForgePackageOf(id string, name *string, f cfFile, platform string) (curseForgePackage, bool) {
	if f.ID == nil || f.IsAvailable == nil || !*f.IsAvailable || f.DownloadURL == nil ||
		!strings.HasPrefix(*f.DownloadURL, "https://") || f.FileName == nil {
		return curseForgePackage{}, false
	}
	number, ok := new(big.Int).SetString(f.ID.String(), 10)
	if !ok || number.Sign() < 0 {
		return curseForgePackage{}, false
	}
	typ := ""
	for _, t := range curseForgeTypes {
		if n := *f.FileName; len(n) > len(t) && strings.EqualFold(n[len(n)-len(t)-1:], "."+t) {
			typ = t
			break
		}
	}
	if typ == "" {
		return curseForgePackage{}, false
	}
	version := number.String() + ".0.0"
	releaseType := int64(0)
	if f.ReleaseType != nil {
		releaseType, _ = f.ReleaseType.Int64()
	}
	switch releaseType {
	case 1:
	case 2:
		version += "-beta"
	default:
		version += "-alpha"
	}
	v, err := semver.ParseStrict(version)
	if err != nil {
		return curseForgePackage{}, false
	}

	entry := doc.NewObject()
	entry.Set("side", pkgmodel.SideClient)
	entry.Set("platform", platform)
	deps := doc.NewObject()
	for _, d := range f.Dependencies {
		if d.RelationType == nil || d.ModID == nil {
			continue
		}
		relation, err1 := d.RelationType.Int64()
		mod, err2 := d.ModID.Int64()
		if err1 == nil && err2 == nil && relation == 3 && mod > 0 {
			deps.Set(curseForgeHost+"/"+strconv.FormatInt(mod, 10), "*")
		}
	}
	if len(deps.Keys()) > 0 {
		entry.Set("deps", deps)
	}
	asset := doc.NewObject()
	asset.Set("type", typ)
	asset.Set("urls", []any{*f.DownloadURL})
	entry.Set("assets", []any{asset})

	meta := doc.NewObject()
	if name != nil {
		meta.Set("name", *name)
	}
	meta.Set("description", fmt.Sprintf("The file %s of %s on CurseForge.", number, id))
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
