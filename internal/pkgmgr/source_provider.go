package pkgmgr

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/LiteLDev/lip/sdk/go/versions"
)

const (
	curseForgeHost     = "curseforge.com"
	curseForgeAPIBase  = "https://api.curseforge.com/v1"
	curseForgeBedrock  = 78022
	curseForgeJava     = 432
	curseForgeShaders  = 6552
	arkePackage        = "github.com/LiteLDev/Arke"
	shaderPacksDir     = "mods/arke/shaderpacks/"
	curseForgePageSize = 50
)

var (
	curseForgeLocation = regexp.MustCompile(`(?i)^curseforge\.com/([1-9][0-9]*)$`)
	curseForgeGame     = regexp.MustCompile(`^([0-9]+)\.([0-9]+)(?:\.([0-9]+))?$`)
	versionTextPattern = regexp.MustCompile(`^\s*[vV]?(\d+)\.(\d+)\.(\d+)`)
	majorOnlyPattern   = regexp.MustCompile(`^v[0-9]+$`)
	unsafeFileChars    = regexp.MustCompile(`[<>:"/\\|?*{}\x00-\x1f]`)
	reservedWinNames   = map[string]bool{
		"con": true, "prn": true, "aux": true, "nul": true,
		"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
		"com6": true, "com7": true, "com8": true, "com9": true,
		"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
		"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	}
	fixedContentZipTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
)

// CurseForgeFileVersion is the version of the package of the file fileID of a
// CurseForge project whose release type (1 release, 2 beta, 3 alpha) is
// releaseType.
func CurseForgeFileVersion(fileID, releaseType int64) string {
	return curseForgeVersion(strconv.FormatInt(fileID, 10), releaseType)
}

func curseForgeVersion(fileID string, releaseType int64) string {
	v := fileID + ".0.0"
	switch releaseType {
	case 1:
	case 2:
		v += "-beta"
	default:
		v += "-alpha"
	}
	return v
}

// CurseForgeFileInfo is the subset of CurseForge file metadata used to pair
// behavior-pack and resource-pack uploads from the same release.
type CurseForgeFileInfo struct {
	ID           int64
	FileName     string
	ReleaseType  int64
	GameVersions []string
	FileDate     time.Time
}

const curseForgeReleaseWindow = 30 * time.Minute

type curseForgeSide int

const (
	curseForgeNoSide curseForgeSide = iota
	curseForgeBehavior
	curseForgeResource
)

var (
	curseForgeWord        = regexp.MustCompile(`[a-z0-9]+`)
	curseForgeVersionWord = regexp.MustCompile(`^v?[0-9]+$`)
	curseForgeSideWords   = map[string]curseForgeSide{
		"b": curseForgeBehavior, "bp": curseForgeBehavior, "beh": curseForgeBehavior,
		"behavior": curseForgeBehavior, "behaviour": curseForgeBehavior,
		"behaviors": curseForgeBehavior, "behaviours": curseForgeBehavior,
		"r": curseForgeResource, "rp": curseForgeResource, "res": curseForgeResource,
		"resource": curseForgeResource, "resources": curseForgeResource,
	}
)

func curseForgeReleaseKey(fileName string) (string, curseForgeSide) {
	name := strings.ToLower(path.Base(strings.ReplaceAll(fileName, `\`, "/")))
	if !strings.HasSuffix(name, ".mcpack") {
		return "", curseForgeNoSide
	}
	name = strings.TrimSuffix(name, ".mcpack")
	var words []string
	side := curseForgeNoSide
	for _, w := range curseForgeWord.FindAllString(name, -1) {
		if s, ok := curseForgeSideWords[w]; ok {
			if side != curseForgeNoSide && side != s {
				return "", curseForgeNoSide
			}
			side = s
			continue
		}
		if w == "pack" || curseForgeVersionWord.MatchString(w) {
			continue
		}
		words = append(words, w)
	}
	if side == curseForgeNoSide || len(words) == 0 {
		return "", curseForgeNoSide
	}
	return strings.Join(words, " "), side
}

// CurseForgeFileGroups groups behavior-pack and resource-pack .mcpack files
// released together as one add-on.
func CurseForgeFileGroups(files []CurseForgeFileInfo) map[int64][]int64 {
	type keyed struct {
		file CurseForgeFileInfo
		side curseForgeSide
	}
	byKey := map[string][]keyed{}
	var keys []string
	for _, f := range files {
		key, side := curseForgeReleaseKey(f.FileName)
		if key == "" || f.FileDate.IsZero() {
			continue
		}
		vers := slices.Clone(f.GameVersions)
		slices.Sort(vers)
		vers = slices.Compact(vers)
		full := key + "\x00" + strings.Join(vers, ",") + "\x00" + strconv.FormatInt(f.ReleaseType, 10)
		if _, ok := byKey[full]; !ok {
			keys = append(keys, full)
		}
		byKey[full] = append(byKey[full], keyed{f, side})
	}
	groups := map[int64][]int64{}
	for _, key := range keys {
		candidates := byKey[key]
		slices.SortFunc(candidates, func(a, b keyed) int { return a.file.FileDate.Compare(b.file.FileDate) })
		for i := 0; i+1 < len(candidates); i++ {
			a, b := candidates[i], candidates[i+1]
			if a.side == b.side || b.file.FileDate.Sub(a.file.FileDate) > curseForgeReleaseWindow {
				continue
			}
			if i > 0 && candidates[i-1].file.FileDate.Sub(a.file.FileDate) > -curseForgeReleaseWindow {
				continue
			}
			if i+2 < len(candidates) && candidates[i+2].file.FileDate.Sub(b.file.FileDate) < curseForgeReleaseWindow {
				continue
			}
			pair := []int64{min(a.file.ID, b.file.ID), max(a.file.ID, b.file.ID)}
			groups[a.file.ID], groups[b.file.ID] = pair, pair
			i++
		}
	}
	return groups
}

// clientSourceProvider implements host.SourceProvider for LeviLauncher:
// CurseForge (Bedrock + Arke Java Shaders) and local content sniffing.
type clientSourceProvider struct {
	apiKey string
	env    host.Environment

	mu       sync.Mutex
	projects map[string]*cfProjectEntry
}

type cfProjectEntry struct {
	done chan struct{}
	proj *curseForgeProject
	err  error
}

type curseForgeProject struct {
	packages []curseForgePackage
}

type curseForgePackage struct {
	version string
	file    []byte
}

// NewClientSourceProvider creates the launcher's host.SourceProvider
// (CurseForge + Arke Java Shaders + local content sniffing).
func NewClientSourceProvider(apiKey string, env host.Environment) host.SourceProvider {
	return &clientSourceProvider{
		apiKey:   strings.TrimSpace(apiKey),
		env:      env,
		projects: map[string]*cfProjectEntry{},
	}
}

func newClientSourceProvider(apiKey string, env host.Environment) host.SourceProvider {
	return NewClientSourceProvider(apiKey, env)
}

func (p *clientSourceProvider) HandlesLocation(location string) bool {
	return curseForgeLocation.MatchString(location)
}

func (p *clientSourceProvider) ListVersions(ctx context.Context, query host.SourceQuery) ([]host.ProvidedVersion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	proj, err := p.loadProject(ctx, query)
	if err != nil {
		return nil, err
	}
	out := make([]host.ProvidedVersion, len(proj.packages))
	for i, pkg := range proj.packages {
		out[i] = host.ProvidedVersion{Version: pkg.version}
	}
	return out, nil
}

func (p *clientSourceProvider) ReadPackage(ctx context.Context, query host.SourceQuery, version string) (*host.ProvidedPackage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	proj, err := p.loadProject(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, pkg := range proj.packages {
		if pkg.version == version || versions.Compare(pkg.version, version) == 0 {
			return &host.ProvidedPackage{
				Manifest:   bytes.Clone(pkg.file),
				LocalStore: false,
			}, nil
		}
	}
	return nil, &lip.Error{
		Code:    lip.CodeVersionNotFound,
		Message: fmt.Sprintf("CurseForge project '%s' has no version '%s'.", query.Location, version),
	}
}

func (p *clientSourceProvider) loadProject(ctx context.Context, query host.SourceQuery) (*curseForgeProject, error) {
	m := curseForgeLocation.FindStringSubmatch(query.Location)
	if m == nil {
		return nil, &lip.Error{
			Code:    lip.CodeNotFound,
			Message: fmt.Sprintf("Invalid CurseForge location '%s'.", query.Location),
		}
	}
	projectID := m[1]
	gameBuild := ""
	if query.GameVersion != nil {
		gameBuild = query.GameVersion.Build
	}
	cacheKey := projectID + "\x00" + query.Platform + "\x00" + gameBuild

	p.mu.Lock()
	if entry, ok := p.projects[cacheKey]; ok {
		p.mu.Unlock()
		select {
		case <-entry.done:
			return entry.proj, entry.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	entry := &cfProjectEntry{done: make(chan struct{})}
	p.projects[cacheKey] = entry
	p.mu.Unlock()

	proj, err := p.fetchCurseForgeProject(ctx, projectID, query.Platform, gameBuild)
	entry.proj, entry.err = proj, err
	close(entry.done)
	if err != nil {
		p.mu.Lock()
		if p.projects[cacheKey] == entry {
			delete(p.projects, cacheKey)
		}
		p.mu.Unlock()
	}
	return proj, err
}

func (p *clientSourceProvider) httpGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	if p.env != nil && p.env.UserAgent() != "" {
		req.Header.Set("User-Agent", p.env.UserAgent())
	}
	client := &http.Client{}
	if p.env != nil && p.env.Transport() != nil {
		client.Transport = p.env.Transport()
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, &lip.Error{
			Code:    lip.CodeNotFound,
			Message: fmt.Sprintf("CurseForge returned HTTP 404 for %s.", rawURL),
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &lip.Error{
			Code:    lip.CodeDownloadFailed,
			Message: fmt.Sprintf("CurseForge returned HTTP %d for %s.", resp.StatusCode, rawURL),
		}
	}
	return body, nil
}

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

func (f cfFile) info() CurseForgeFileInfo {
	var id, rel int64
	if f.ID != nil {
		id, _ = f.ID.Int64()
	}
	if f.ReleaseType != nil {
		rel, _ = f.ReleaseType.Int64()
	}
	var name string
	if f.FileName != nil {
		name = *f.FileName
	}
	var gv []string
	for _, v := range f.GameVersions {
		if s, ok := v.(string); ok {
			gv = append(gv, s)
		}
	}
	var dt time.Time
	if f.FileDate != nil {
		dt, _ = time.Parse(time.RFC3339, *f.FileDate)
	}
	return CurseForgeFileInfo{ID: id, FileName: name, ReleaseType: rel, GameVersions: gv, FileDate: dt}
}

type curseForgeProjectMeta struct {
	name    string
	summary string
	logo    string
	shaders bool
}

func (p *clientSourceProvider) fetchCurseForgeProject(ctx context.Context, project, platform, gameVersion string) (*curseForgeProject, error) {
	id := curseForgeHost + "/" + project
	if p.apiKey == "" {
		return nil, &lip.Error{
			Code:    lip.CodeDownloadFailed,
			Message: fmt.Sprintf("This build of LeviLauncher has no CurseForge API key, so it cannot read %s.", id),
		}
	}
	get := func(u string) (json.RawMessage, error) {
		body, err := p.httpGet(ctx, u)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(body, &resp) != nil || len(resp.Data) == 0 {
			return nil, &lip.Error{
				Code:    lip.CodeDownloadFailed,
				Message: fmt.Sprintf("CurseForge answered about %s in an unrecognized format.", id),
			}
		}
		return resp.Data, nil
	}

	data, err := get(curseForgeAPIBase + "/mods/" + project)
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
		return nil, &lip.Error{
			Code:    lip.CodeDownloadFailed,
			Message: fmt.Sprintf("CurseForge describes %s in an unrecognized format.", id),
		}
	}
	shaders := false
	if game, err := info.GameID.Int64(); err != nil || game != curseForgeBedrock {
		class := int64(0)
		if info.ClassID != nil {
			class, _ = info.ClassID.Int64()
		}
		if err != nil || game != curseForgeJava || class != curseForgeShaders {
			return nil, &lip.Error{
				Code:    lip.CodeNotFound,
				Message: fmt.Sprintf("The project %s of CurseForge is not one of Minecraft Bedrock.", id),
			}
		}
		shaders = true
	}

	meta := curseForgeProjectMeta{shaders: shaders}
	if info.Name != nil {
		meta.name = *info.Name
	}
	if info.Summary != nil {
		meta.summary = strings.TrimSpace(*info.Summary)
	}
	if info.Logo != nil {
		for _, u := range []string{info.Logo.ThumbnailURL, info.Logo.URL} {
			if strings.HasPrefix(u, "https://") {
				meta.logo = u
				break
			}
		}
	}

	game, hasGame := parseClientGameLine(gameVersion)
	hasGame = hasGame && !shaders

	var all []cfFile
	for index := 0; ; index += curseForgePageSize {
		data, err := get(fmt.Sprintf("%s/mods/%s/files?index=%d&pageSize=%d", curseForgeAPIBase, project, index, curseForgePageSize))
		if err != nil {
			return nil, err
		}
		var files []json.RawMessage
		if json.Unmarshal(data, &files) != nil {
			return nil, &lip.Error{
				Code:    lip.CodeDownloadFailed,
				Message: fmt.Sprintf("CurseForge lists the files of %s in an unrecognized format.", id),
			}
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
		if pkg, ok := buildCurseForgePackage(id, meta, files, platform); ok {
			out.packages = append(out.packages, pkg)
		}
	}
	slices.SortStableFunc(out.packages, func(a, b curseForgePackage) int {
		return versions.Compare(b.version, a.version)
	})
	return out, nil
}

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
	return curseForgeAssetType(*f.FileName) != ""
}

func curseForgeAssetType(fileName string) string {
	lower := strings.ToLower(strings.TrimSpace(fileName))
	for _, ext := range []string{"mcaddon", "mcpack", "mcworld"} {
		if strings.HasSuffix(lower, "."+ext) {
			return ext
		}
	}
	return ""
}

func shaderPackFolder(fileName string) string {
	base := path.Base(strings.ReplaceAll(fileName, `\`, "/"))
	if len(base) <= len(".zip") || !strings.EqualFold(base[len(base)-len(".zip"):], ".zip") {
		return ""
	}
	stem := base[:len(base)-len(".zip")]
	var b strings.Builder
	for _, c := range strings.TrimSpace(stem) {
		if strings.ContainsRune(`/\:*?"<>|`, c) || unicode.IsControl(c) {
			b.WriteRune('_')
		} else {
			b.WriteRune(c)
		}
	}
	name := strings.TrimRight(b.String(), ". ")
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return name
}

func buildCurseForgePackage(id string, meta curseForgeProjectMeta, files []cfFile, platform string) (curseForgePackage, bool) {
	if len(files) == 0 || files[0].ID == nil {
		return curseForgePackage{}, false
	}
	f := files[0]
	number, ok := new(big.Int).SetString(f.ID.String(), 10)
	if !ok || number.Sign() < 0 {
		return curseForgePackage{}, false
	}
	releaseType := int64(0)
	if f.ReleaseType != nil {
		releaseType, _ = f.ReleaseType.Int64()
	}
	ver := curseForgeVersion(number.String(), releaseType)

	depMap := map[string]string{}
	var depOrder []string
	addDep := func(k, rng string) {
		if _, exists := depMap[k]; !exists {
			depOrder = append(depOrder, k)
		}
		depMap[k] = rng
	}
	var assets []packagefile.Asset
	for _, file := range files {
		for _, d := range file.Dependencies {
			if d.RelationType == nil || d.ModID == nil {
				continue
			}
			rel, err1 := d.RelationType.Int64()
			mod, err2 := d.ModID.Int64()
			if dep := curseForgeHost + "/" + strconv.FormatInt(mod, 10); err1 == nil && err2 == nil &&
				rel == 3 && mod > 0 && dep != id {
				addDep(dep, "*")
			}
		}
		if meta.shaders {
			assets = append(assets, packagefile.Asset{
				Type:  "zip",
				URLs:  []string{escapeScriban(*file.DownloadURL)},
				Place: []packagefile.Place{{Src: "", Dest: escapeScriban(shaderPacksDir + shaderPackFolder(*file.FileName) + "/")}},
			})
		} else {
			assets = append(assets, packagefile.Asset{
				Type: curseForgeAssetType(*file.FileName),
				URLs: []string{escapeScriban(*file.DownloadURL)},
			})
		}
	}
	if meta.shaders {
		addDep(arkePackage, "*")
	}
	deps := make([]packagefile.Dependency, 0, len(depOrder))
	for _, k := range depOrder {
		deps = append(deps, packagefile.Dependency{Key: k, Range: depMap[k]})
	}

	docInfo := &packagefile.Info{}
	if meta.name != "" {
		n := escapeScriban(meta.name)
		docInfo.Name = &n
	}
	desc := meta.summary
	if desc == "" {
		desc = fmt.Sprintf("The file %s of %s on CurseForge.", number, id)
	}
	d := escapeScriban(desc)
	docInfo.Description = &d
	if meta.logo != "" {
		l := escapeScriban(meta.logo)
		docInfo.Logo = &l
	}

	doc := &packagefile.Document{
		Format:  4,
		ID:      id,
		Version: ver,
		Info:    docInfo,
		Variants: []packagefile.VariantEntries{
			{
				Name: "",
				Entries: []packagefile.Entry{
					{
						Side:     "client",
						Platform: platform,
						Deps:     deps,
						Assets:   assets,
					},
				},
			},
		},
	}
	b, err := doc.Serialize()
	if err != nil {
		return curseForgePackage{}, false
	}
	return curseForgePackage{version: ver, file: b}, true
}

type gameLine struct{ minor, from int64 }

func (l gameLine) contains(g gameLine) bool {
	return g.minor == l.minor && g.from >= l.from && g.from < l.from+10
}

func curseForgeGameLines(rawVersions []any) []gameLine {
	var lines []gameLine
	for _, v := range rawVersions {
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

func parseClientGameLine(v string) (gameLine, bool) {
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

// --- Local Content Sniffing (SourceProvider.ReadLocal) ---

type detectedContent struct {
	Type        string
	ID          string
	Version     string
	DisplayName string
	ContentSrc  string
}

func (p *clientSourceProvider) ReadLocal(ctx context.Context, rawPath, side, platform string) (*host.ProvidedPackage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	full, err := filepath.Abs(rawPath)
	if err != nil {
		return nil, nil
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, nil
	}

	if info.IsDir() {
		reader, err := newDirectoryArchiveReader(full)
		if err != nil {
			return nil, nil
		}
		name := filepath.Base(full)
		detected, err := sniffContent(ctx, reader, name, "", true)
		if err != nil || detected == nil {
			return nil, err
		}
		contentZip, err := zipArchiveReaderToBytes(ctx, reader)
		if err != nil {
			return nil, err
		}
		manifest, err := buildContentManifest(detected.ID, detected.Version, detected.DisplayName, detected.Type, detected.ContentSrc, side, platform)
		if err != nil {
			return nil, err
		}
		typ := detected.Type
		disp := detected.DisplayName
		return &host.ProvidedPackage{
			Manifest:    manifest,
			Archive:     &singleFileArchiveReader{name: detected.ContentSrc, content: contentZip},
			LocalStore:  true,
			ContentType: &typ,
			Name:        &disp,
		}, nil
	}

	if !info.Mode().IsRegular() {
		return nil, nil
	}
	forcedType := contentTypeOfExtension(full)
	rawBytes, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	zipReader, err := newZipBytesArchiveReader(rawBytes, rawPath)
	if err != nil {
		return nil, nil
	}
	defer zipReader.Close()

	base := filepath.Base(full)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	detected, err := sniffContent(ctx, zipReader, stem, forcedType, false)
	if err != nil || detected == nil {
		return nil, err
	}
	manifest, err := buildContentManifest(detected.ID, detected.Version, detected.DisplayName, detected.Type, detected.ContentSrc, side, platform)
	if err != nil {
		return nil, err
	}
	typ := detected.Type
	disp := detected.DisplayName
	return &host.ProvidedPackage{
		Manifest:    manifest,
		Archive:     &singleFileArchiveReader{name: detected.ContentSrc, content: rawBytes},
		LocalStore:  true,
		ContentType: &typ,
		Name:        &disp,
	}, nil
}

func contentTypeOfExtension(p string) string {
	lower := strings.ToLower(p)
	for _, ext := range []string{"mcmod", "mcpack", "mcaddon", "mcworld"} {
		if strings.HasSuffix(lower, "."+ext) {
			return ext
		}
	}
	return ""
}

func sniffContent(ctx context.Context, reader host.ArchiveReader, name, forcedType string, isFolder bool) (*detectedContent, error) {
	stem := name
	if !isFolder {
		stem = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	}
	makeResult := func(foundType, key, version, displayName string) *detectedContent {
		id := "levimc.internal/" + foundType + "/" + key
		if !ids.IsValidID(id) {
			return nil
		}
		if strings.TrimSpace(displayName) == "" {
			displayName = stem
		}
		return &detectedContent{
			Type:        foundType,
			ID:          id,
			Version:     version,
			DisplayName: strings.TrimSpace(displayName),
			ContentSrc:  "content/" + safeContentFileName(stem) + "." + foundType,
		}
	}

	// 1. Mod
	if forcedType == "" || forcedType == "mcmod" {
		if modName, modVer, ok := readModSummary(ctx, reader); ok {
			if res := makeResult("mcmod", modName, modVer, modName); res != nil {
				return res, nil
			}
		}
		if forcedType == "mcmod" {
			return nil, nil
		}
	}

	// 2. World
	if forcedType == "" || forcedType == "mcworld" {
		if worldDir, ok := findWorldDir(reader.Files()); ok {
			prefix := ""
			if worldDir != "" {
				prefix = worldDir + "/"
			}
			levelName, _ := readLevelNameFromArchive(ctx, reader, prefix+levelNameFileName)
			levelName = strings.TrimSpace(levelName)
			display := levelName
			if contentSlug(levelName) == "content" {
				display = stem
			}
			return makeResult("mcworld", contentSlug(display), "0.0.0", display), nil
		}
		if forcedType == "mcworld" {
			return nil, nil
		}
	}

	// 3. Root pack when type not forced
	if forcedType == "" {
		if pack, err := readPackFromArchive(ctx, reader, ""); err == nil && pack != nil {
			return makeResult("mcpack", pack.id, contentVersionOf(pack.version), pack.name), nil
		}
	}
	if forcedType == "mcpack" {
		if _, pack, err := findPackInArchive(ctx, reader); err == nil && pack != nil {
			return makeResult("mcpack", pack.id, contentVersionOf(pack.version), pack.name), nil
		}
		return nil, nil
	}

	// 4. Addon vs single nested pack
	addonPacks := readAddonPacks(ctx, reader)
	hasNestedFile := slices.ContainsFunc(addonPacks, func(a addonPackEntry) bool { return a.inFile })
	makeAddon := func() *detectedContent {
		if len(addonPacks) == 0 {
			return nil
		}
		bestVer := "0.0.0"
		for _, ap := range addonPacks {
			v := contentVersionOf(ap.pack.version)
			if versions.Compare(v, bestVer) > 0 {
				bestVer = v
			}
		}
		return makeResult("mcaddon", contentSlug(stem), bestVer, stem)
	}
	if forcedType == "mcaddon" || len(addonPacks) >= 2 || hasNestedFile {
		return makeAddon(), nil
	}
	if _, pack, err := findPackInArchive(ctx, reader); err == nil && pack != nil {
		return makeResult("mcpack", pack.id, contentVersionOf(pack.version), pack.name), nil
	}
	return makeAddon(), nil
}

type addonPackEntry struct {
	pack   *parsedPackInfo
	inFile bool
}

func readAddonPacks(ctx context.Context, reader host.ArchiveReader) []addonPackEntry {
	var found []addonPackEntry
	files := reader.Files()
	var nested []string
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f), ".mcpack") {
			nested = append(nested, f)
		}
	}
	sort.Strings(nested)
	for _, name := range nested {
		data, err := reader.Open(ctx, name)
		if err != nil {
			continue
		}
		zr, err := newZipBytesArchiveReader(data, name)
		if err != nil {
			continue
		}
		_, pack, err := findPackInArchive(ctx, zr)
		_ = zr.Close()
		if err == nil && pack != nil {
			found = append(found, addonPackEntry{pack: pack, inFile: true})
		}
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
		if pack, err := readPackFromArchive(ctx, reader, dir); err == nil && pack != nil {
			packDirs = append(packDirs, dir)
			found = append(found, addonPackEntry{pack: pack, inFile: false})
		}
	}
	return found
}

func readModSummary(ctx context.Context, reader host.ArchiveReader) (string, string, bool) {
	if !slices.Contains(reader.Files(), manifestFileName) {
		return "", "", false
	}
	bytesData, err := reader.Open(ctx, manifestFileName)
	if err != nil {
		return "", "", false
	}
	data := bytes.TrimPrefix(bytesData, []byte{0xEF, 0xBB, 0xBF})
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return "", "", false
	}
	var name string
	if nameRaw, ok := obj["name"]; !ok || json.Unmarshal(nameRaw, &name) != nil || !modNamePattern.MatchString(name) {
		return "", "", false
	}
	ver := "0.0.0"
	if verRaw, ok := obj["version"]; ok {
		ver = contentVersionOf(verRaw)
	}
	return name, ver, true
}

func contentVersionOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "0.0.0"
	}
	var arr []uint64
	if json.Unmarshal(raw, &arr) == nil && len(arr) == 3 {
		return fmt.Sprintf("%d.%d.%d", arr[0], arr[1], arr[2])
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if _, ok := versions.Parse(strings.TrimSpace(s)); ok {
			return strings.TrimSpace(s)
		}
		if m := versionTextPattern.FindStringSubmatch(s); m != nil {
			a, err1 := strconv.ParseUint(m[1], 10, 64)
			b, err2 := strconv.ParseUint(m[2], 10, 64)
			c, err3 := strconv.ParseUint(m[3], 10, 64)
			if err1 == nil && err2 == nil && err3 == nil {
				return fmt.Sprintf("%d.%d.%d", a, b, c)
			}
		}
	}
	return "0.0.0"
}

func contentSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "content"
	}
	if majorOnlyPattern.MatchString(s) || reservedWinNames[s] {
		return s + "-content"
	}
	return s
}

func safeContentFileName(name string) string {
	s := strings.Trim(strings.TrimSpace(unsafeFileChars.ReplaceAllString(name, "_")), ". ")
	if s == "" || s == ".." {
		return "content"
	}
	return path.Base(s)
}

func escapeScriban(s string) string {
	return strings.ReplaceAll(s, "{{", `{{"{{"}}`)
}

func buildContentManifest(id, version, displayName, assetType, contentSrc, side, platform string) ([]byte, error) {
	src := escapeScriban(contentSrc)
	doc := &packagefile.Document{
		Format:  4,
		ID:      id,
		Version: version,
		Variants: []packagefile.VariantEntries{
			{
				Name: "",
				Entries: []packagefile.Entry{
					{
						Side:     side,
						Platform: platform,
						Assets: []packagefile.Asset{
							{
								Type: assetType,
								Src:  &src,
							},
						},
					},
				},
			},
		},
	}
	if strings.TrimSpace(displayName) != "" {
		n := escapeScriban(strings.TrimSpace(displayName))
		doc.Info = &packagefile.Info{Name: &n}
	}
	return doc.Serialize()
}

func zipArchiveReaderToBytes(ctx context.Context, reader host.ArchiveReader) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := slices.Clone(reader.Files())
	sort.Strings(files)
	for _, k := range files {
		if err := ctx.Err(); err != nil {
			_ = zw.Close()
			return nil, err
		}
		data, err := reader.Open(ctx, k)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name:     k,
			Method:   zip.Deflate,
			Modified: fixedContentZipTime,
		})
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type singleFileArchiveReader struct {
	name    string
	content []byte
}

func (r *singleFileArchiveReader) Files() []string { return []string{r.name} }

func (r *singleFileArchiveReader) Open(ctx context.Context, file string) ([]byte, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if file != r.name {
		return nil, os.ErrNotExist
	}
	return r.content, nil
}

func (r *singleFileArchiveReader) Close() error { return nil }
