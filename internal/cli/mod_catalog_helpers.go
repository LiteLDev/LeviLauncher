package cli

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/liphost"
	"github.com/liteldev/LeviLauncher/internal/types"
)

const (
	cliLeviLaminaID = "github.com/LiteLDev/LeviLamina"
	cliSortStars    = "stars"

	modSourceNone       = "none"
	modSourceAmbiguous  = "ambiguous"
	modSourceUnique     = "unique"
	modSourceLeviLamina = "levilamina"

	modMappingNone        = "none"
	modMappingName        = "name"
	modMappingSelfVariant = "self_variant"
)

var cliTargetPlatform = liphost.HostPlatform()

type modRef struct {
	ID         string
	Variant    string
	HasVariant bool
	Version    string
}

type cliModState struct {
	Source        string `json:"source"`
	Identifier    string `json:"identifier"`
	IdentifierKey string `json:"identifierKey"`
	TargetVersion string `json:"targetVersion"`
	CanUpdate     bool   `json:"canUpdate"`
	PackageName   string `json:"packageName"`
	Mapping       string `json:"mapping"`
	MatchedAlias  string `json:"matchedAlias"`
}

type cliInstallState struct {
	Installed        bool
	Explicit         bool
	InstalledVersion string
	Error            string
}

type cliModGroup struct {
	Identifier       string
	PackageName      string
	InstalledVersion string
	Explicit         bool
	Folders          []string
	Mods             []types.ModInfo
	ChildLabels      []string
	AllEnabled       bool
	AnyEnabled       bool
	TargetVersion    string
	CanUpdate        bool
	SelfVariant      bool
}

type cliModItem struct {
	Folder string
	Mod    types.ModInfo
	State  cliModState
}

type cliModListing struct {
	Groups []cliModGroup
	Items  []cliModItem
}

var cliHiddenPackages = map[string]bool{"levilamina": true, "levilamina-loc": true, "crashlogger": true}

func cliIsHiddenPackage(p *lipcatalog.Package) bool {
	if p == nil {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(p.Name))
	id := strings.ToLower(strings.TrimSpace(p.Identifier))
	parts := strings.Split(id, "/")
	last := ""
	if len(parts) > 0 {
		last = parts[len(parts)-1]
	}
	return cliHiddenPackages[name] || cliHiddenPackages[id] || cliHiddenPackages[last]
}

func cliVisiblePackages(pkgs []lipcatalog.Package) []lipcatalog.Package {
	out := make([]lipcatalog.Package, 0, len(pkgs))
	for _, p := range pkgs {
		if !cliIsHiddenPackage(&p) {
			out = append(out, p)
		}
	}
	return out
}

func cliLookupKey(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.Trim(s, "/")
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' })
	if len(parts) == 2 && !strings.Contains(parts[0], ".") {
		return "github.com/" + parts[0] + "/" + parts[1]
	}
	return strings.Join(parts, "/")
}

func cliIsLeviLaminaID(id string) bool {
	return cliLookupKey(id) == cliLookupKey(cliLeviLaminaID)
}

func cliIsLeviLaminaMod(m types.ModInfo) bool {
	return strings.EqualFold(strings.TrimSpace(m.Name), "levilamina")
}

func cliModFolder(m types.ModInfo) string {
	if f := strings.TrimSpace(m.Folder); f != "" {
		return f
	}
	return strings.TrimSpace(m.Name)
}

func cliNormalizeSemver(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		return s[1:]
	}
	return s
}

func cliCompareSemverLike(a, b string) int {
	na, nb := cliNormalizeSemver(a), cliNormalizeSemver(b)
	_, okA := versions.Parse(na)
	_, okB := versions.Parse(nb)
	switch {
	case okA && okB:
		return versions.Compare(na, nb)
	case okA:
		return 1
	case okB:
		return -1
	}
	if c := strings.Compare(strings.ToLower(na), strings.ToLower(nb)); c != 0 {
		return c
	}
	return strings.Compare(nb, na)
}

func cliIsReleaseCandidate(v string) bool {
	return strings.Contains(strings.ToLower(v), "rc")
}

var cliPkgSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func cliParseModRef(raw string) (modRef, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return modRef{}, false
	}
	var version string
	if i := strings.IndexByte(s, '@'); i >= 0 {
		version = strings.TrimSpace(s[i+1:])
		s = strings.TrimSpace(s[:i])
	}
	var variant string
	hasVariant := false
	if i := strings.IndexByte(s, '#'); i >= 0 {
		hasVariant = true
		variant = strings.TrimSpace(s[i+1:])
		s = strings.TrimSpace(s[:i])
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "https://") {
		s = s[len("https://"):]
	} else if strings.HasPrefix(low, "http://") {
		s = s[len("http://"):]
	}
	s = strings.Trim(s, "/")
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' })
	var id string
	switch {
	case len(parts) == 2 && cliPkgSegment.MatchString(parts[0]) && cliPkgSegment.MatchString(parts[1]) && !strings.Contains(parts[0], "."):
		id = "github.com/" + parts[0] + "/" + parts[1]
	case len(parts) == 3 && strings.EqualFold(parts[0], "github.com") && cliPkgSegment.MatchString(parts[1]) && cliPkgSegment.MatchString(parts[2]):
		id = "github.com/" + parts[1] + "/" + parts[2]
	default:
		return modRef{}, false
	}
	return modRef{ID: id, Variant: variant, HasVariant: hasVariant, Version: version}, true
}

func cliFoldVariant(name string) string {
	if base, ok := lipcatalog.LegacyClientBase(name); ok {
		return base
	}
	return name
}

func cliDefaultVariant(p *lipcatalog.Package) (lipcatalog.Variant, bool) {
	if p == nil || len(p.Variants) == 0 {
		return lipcatalog.Variant{}, false
	}
	for _, v := range p.Variants {
		if v.Key == p.PreferredVariant {
			return v, true
		}
	}
	return p.Variants[0], true
}

func cliFindVariant(p *lipcatalog.Package, key string) (lipcatalog.Variant, bool) {
	if p == nil {
		return lipcatalog.Variant{}, false
	}
	for _, v := range p.Variants {
		if v.Key == key {
			return v, true
		}
	}
	return lipcatalog.Variant{}, false
}

func cliFindPackage(idx *lipcatalog.CatalogIndex, id string) (*lipcatalog.Package, bool) {
	if idx == nil {
		return nil, false
	}
	want := cliLookupKey(id)
	for i := range idx.Packages {
		if cliLookupKey(idx.Packages[i].Identifier) == want {
			return &idx.Packages[i], true
		}
	}
	return nil, false
}

func cliDetailToPackage(d *lipcatalog.Detail, platform string) (*lipcatalog.Package, bool) {
	if d == nil {
		return nil, false
	}
	variants := liphost.DetailVariants(d, "client", platform)
	if len(variants) == 0 {
		return nil, false
	}
	preferred := variants[0]
	var verList []string
	for _, vv := range preferred.Versions {
		verList = append(verList, vv.Version)
	}
	lic := ""
	if d.License != nil {
		lic = strings.TrimSpace(*d.License)
	}
	projURL := strings.TrimSpace(d.Repository)
	if projURL == "" {
		projURL = strings.TrimSpace(d.URL)
	}
	if projURL == "" && d.ID != "" {
		projURL = "https://" + d.ID
	}
	owner := strings.TrimSpace(d.Owner)
	if owner == "" {
		if parts := strings.Split(d.ID, "/"); len(parts) >= 3 {
			owner = parts[1]
		}
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = d.ID
	}
	kinds := append([]string(nil), d.Kinds...)
	if len(kinds) == 0 {
		for _, vv := range preferred.Versions {
			if vv.Modpack {
				kinds = []string{"modpack"}
				break
			}
		}
		if len(kinds) == 0 {
			kinds = []string{"mod"}
		}
	}
	deps := map[string]string{}
	for k, v := range d.Deps {
		deps[k] = v
	}
	if len(deps) == 0 && len(preferred.Versions) > 0 {
		for k, v := range preferred.Versions[0].Deps {
			bare := strings.SplitN(k, "#", 2)[0]
			if bare != "" && !strings.EqualFold(bare, d.ID) {
				deps[bare] = v
			}
		}
	}
	p := &lipcatalog.Package{
		Identifier:       d.ID,
		Name:             name,
		Description:      strings.TrimSpace(d.Description),
		Owner:            owner,
		URL:              projURL,
		License:          d.License,
		LicenseFamily:    lipcatalog.LicenseFamily(lic),
		Tags:             append([]string(nil), d.Tags...),
		Side:             append([]string(nil), d.Side...),
		Platform:         append([]string(nil), d.Platform...),
		Deps:             deps,
		Stars:            d.Stars,
		Downloads:        d.Downloads,
		Updated:          strings.TrimSpace(d.Updated),
		Created:          strings.TrimSpace(d.Created),
		RequiredBy:       d.RequiredBy,
		Kinds:            kinds,
		Modpack:          slices.Contains(kinds, "modpack"),
		Games:            d.Games,
		Versions:         verList,
		Variants:         variants,
		PreferredVariant: preferred.Key,
		Readmes:          d.Readmes,
	}
	return p, true
}

func cliSortedVersions(v lipcatalog.Variant) []lipcatalog.VariantVersion {
	out := append([]lipcatalog.VariantVersion(nil), v.Versions...)
	sort.SliceStable(out, func(i, j int) bool {
		return cliCompareSemverLike(out[i].Version, out[j].Version) > 0
	})
	return out
}

func cliPickTargetVersion(vers []string) string {
	sorted := append([]string(nil), vers...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return cliCompareSemverLike(sorted[i], sorted[j]) > 0
	})
	for _, v := range sorted {
		if versions.IsStable(cliNormalizeSemver(v)) {
			return v
		}
	}
	if len(sorted) > 0 {
		return sorted[0]
	}
	return ""
}

func cliSupportedGameVersions(ranges []string, db catalog.LoaderDB) []string {
	if len(ranges) == 0 || len(db) == 0 {
		return nil
	}
	var out []string
	for _, g := range db.GameVersions() {
		for _, ll := range db.Versions(g) {
			matched := false
			for _, r := range ranges {
				if versions.Satisfies(cliNormalizeSemver(ll), strings.TrimSpace(r)) {
					matched = true
					break
				}
			}
			if matched {
				out = append(out, g)
				break
			}
		}
	}
	return out
}

func cliUpdateTarget(pkg *lipcatalog.Package, game string, db catalog.LoaderDB) string {
	v, ok := cliDefaultVariant(pkg)
	if !ok {
		return ""
	}
	if strings.TrimSpace(game) == "" || len(db) == 0 {
		vers := make([]string, 0, len(v.Versions))
		for _, vv := range v.Versions {
			vers = append(vers, vv.Version)
		}
		return cliPickTargetVersion(vers)
	}
	gv, ok := versions.ParseGame(game)
	if !ok {
		return ""
	}
	loaders := liphost.LoaderListFromDB(db)
	plan := lipcatalog.Decide(lipcatalog.PlanInput{
		Variant: v,
		Game:    &gv,
		Loaders: loaders,
	})
	if plan.Blocker != nil && *plan.Blocker != "" && *plan.Blocker != "ERR_LL_NO_COMPATIBLE_VERSION" {
		if *plan.Blocker == "ERR_PKG_GAME_VERSION_UNSUPPORTED" {
			return ""
		}
	}
	if plan.Version != nil {
		return *plan.Version
	}
	return ""
}

func cliCatalogGameVersion(game string) string {
	g := strings.TrimSpace(game)
	g, _, _ = strings.Cut(g, "-")
	parts := strings.Split(g, ".")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return strings.Join(parts, ".")
}

func cliResolveGameVersion(games []string, spec string) (string, bool) {
	s := cliNormalizeSemver(spec)
	if strings.EqualFold(s, "latest") {
		if len(games) == 0 {
			return "", false
		}
		return games[0], true
	}
	for _, g := range games {
		if catalog.VersionEqual(g, s) {
			return g, true
		}
	}
	for _, g := range games {
		if catalog.HasVersionPrefix(g, s) {
			return g, true
		}
	}
	return "", false
}

func cliOwnerURL(owner string) string {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return ""
	}
	return "https://github.com/" + owner
}

func cliCategoryValues(raw []string) (valid, unknown []string) {
	allowed := map[string]bool{"mod": true, "modpack": true, "addon": true, "world": true, "library": true}
	for _, c := range raw {
		lc := strings.ToLower(strings.TrimSpace(c))
		if lc == "" {
			continue
		}
		if allowed[lc] {
			if !slices.Contains(valid, lc) {
				valid = append(valid, lc)
			}
		} else {
			unknown = append(unknown, c)
		}
	}
	return valid, unknown
}

func cliCanonicalTag(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	for _, ft := range lipcatalog.FeaturedTags {
		if strings.EqualFold(ft.ID, t) || slices.ContainsFunc(ft.Aliases, func(a string) bool { return strings.EqualFold(a, t) }) {
			return ft.ID
		}
	}
	return t
}

func cliTagFacet(raw []string) lipcatalog.Facet {
	var f lipcatalog.Facet
	for _, t := range raw {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "-") {
			if v := cliCanonicalTag(t[1:]); v != "" {
				f.Exclude = append(f.Exclude, v)
			}
		} else if v := cliCanonicalTag(t); v != "" {
			f.Include = append(f.Include, v)
		}
	}
	return f
}

func cliLicenseValues(raw []string, facets lipcatalog.Facets) (valid, unknown []string) {
	families := map[string]bool{"permissive": true, "weak-copyleft": true, "copyleft": true, "other": true, "none": true}
	spdx := map[string]string{}
	for _, lf := range facets.License {
		for _, id := range lf.IDs {
			spdx[strings.ToLower(id)] = id
		}
	}
	for _, l := range raw {
		lc := strings.ToLower(strings.TrimSpace(l))
		if lc == "" {
			continue
		}
		if families[lc] {
			valid = append(valid, lc)
		} else if canon, ok := spdx[lc]; ok {
			valid = append(valid, canon)
		} else {
			unknown = append(unknown, l)
		}
	}
	return valid, unknown
}

func cliShownTags(tags []string) []string {
	matched := map[string]bool{}
	var out []string
	for _, ft := range lipcatalog.FeaturedTags {
		var raw []string
		for _, t := range tags {
			tl := strings.ToLower(strings.TrimSpace(t))
			if tl == strings.ToLower(ft.ID) || slices.ContainsFunc(ft.Aliases, func(a string) bool { return strings.EqualFold(a, tl) }) {
				raw = append(raw, t)
				matched[tl] = true
			}
		}
		if len(raw) > 0 {
			out = append(out, ft.ID+" ["+strings.Join(raw, " ")+"]")
		}
	}
	for _, t := range tags {
		tl := strings.ToLower(strings.TrimSpace(t))
		if tl == "" || matched[tl] || strings.Contains(tl, ":") {
			continue
		}
		out = append(out, t)
	}
	return out
}

func cliCanUpdate(modVersion, target string) bool {
	t := strings.ToLower(cliNormalizeSemver(target))
	inst := strings.ToLower(cliNormalizeSemver(modVersion))
	if t == "" || t == inst {
		return false
	}
	if _, okA := versions.Parse(inst); okA {
		if _, okB := versions.Parse(t); okB {
			return versions.Compare(t, inst) > 0
		}
	}
	return true
}

type cliModMapper struct {
	byName map[string][]*lipcatalog.Package
	byKey  map[string]*lipcatalog.Package
	game   string
	db     catalog.LoaderDB
}

func newCLIModMapper(idx *lipcatalog.CatalogIndex, game string, db catalog.LoaderDB) *cliModMapper {
	m := &cliModMapper{
		byName: map[string][]*lipcatalog.Package{},
		byKey:  map[string]*lipcatalog.Package{},
		game:   game,
		db:     db,
	}
	if idx == nil {
		return m
	}
	for i := range idx.Packages {
		p := &idx.Packages[i]
		if n := strings.ToLower(strings.TrimSpace(p.Name)); n != "" {
			m.byName[n] = append(m.byName[n], p)
		}
		if k := cliLookupKey(p.Identifier); k != "" {
			if _, ok := m.byKey[k]; !ok {
				m.byKey[k] = p
			}
		}
	}
	return m
}

func (m *cliModMapper) mapAll(modList []types.ModInfo) map[string]cliModState {
	out := map[string]cliModState{}
	for _, mod := range modList {
		folder := cliModFolder(mod)
		if folder == "" {
			continue
		}
		if cliIsLeviLaminaMod(mod) {
			out[folder] = cliModState{Source: modSourceLeviLamina, Mapping: modMappingNone}
			continue
		}
		if m == nil {
			out[folder] = cliModState{Source: modSourceNone, Mapping: modMappingNone}
			continue
		}
		name := strings.ToLower(strings.TrimSpace(mod.Name))
		cands := m.byName[name]
		if name == "" || len(cands) == 0 {
			out[folder] = cliModState{Source: modSourceNone, Mapping: modMappingNone}
			continue
		}
		if len(cands) > 1 {
			out[folder] = cliModState{Source: modSourceAmbiguous, Mapping: modMappingName}
			continue
		}
		p := cands[0]
		target := cliUpdateTarget(p, m.game, m.db)
		out[folder] = cliModState{
			Source:        modSourceUnique,
			Identifier:    p.Identifier,
			IdentifierKey: p.Identifier,
			TargetVersion: target,
			CanUpdate:     cliCanUpdate(mod.Version, target),
			PackageName:   p.Name,
			Mapping:       modMappingName,
		}
	}
	return out
}

func cliCandidates(states map[string]cliModState) []string {
	byKey := map[string]string{}
	for _, st := range states {
		if st.Source != modSourceUnique {
			continue
		}
		id := modFirstNonEmpty(st.IdentifierKey, st.Identifier)
		k := cliLookupKey(id)
		if id == "" || k == "" {
			continue
		}
		if _, ok := byKey[k]; !ok {
			byKey[k] = id
		}
	}
	out := make([]string, 0, len(byKey))
	for _, id := range byKey {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func cliBuildListing(modList []types.ModInfo, mapped map[string]cliModState, states map[string]cliInstallState, enabled map[string]bool) cliModListing {
	type acc struct {
		g   cliModGroup
		key string
	}
	groups := map[string]*acc{}
	var keys []string
	for _, mod := range modList {
		folder := cliModFolder(mod)
		st, ok := mapped[folder]
		if folder == "" || !ok || st.Source != modSourceUnique || st.Identifier == "" || st.IdentifierKey == "" {
			continue
		}
		k := cliLookupKey(modFirstNonEmpty(st.IdentifierKey, st.Identifier))
		if k == "" {
			continue
		}
		a := groups[k]
		if a == nil {
			a = &acc{key: k, g: cliModGroup{
				Identifier:    st.Identifier,
				PackageName:   modFirstNonEmpty(st.PackageName, mod.Name, st.Identifier),
				TargetVersion: st.TargetVersion,
			}}
			groups[k] = a
			keys = append(keys, k)
		}
		a.g.Mods = append(a.g.Mods, mod)
		a.g.Folders = append(a.g.Folders, folder)
		a.g.SelfVariant = a.g.SelfVariant || st.Mapping == modMappingSelfVariant
		label := strings.ToLower(strings.TrimSpace(mod.Name))
		if label == "" {
			label = strings.ToLower(strings.TrimSpace(folder))
		}
		if label != "" && !slices.Contains(a.g.ChildLabels, label) {
			a.g.ChildLabels = append(a.g.ChildLabels, label)
		}
	}
	var out cliModListing
	managed := map[string]bool{}
	for _, k := range keys {
		a := groups[k]
		is := states[k]
		if !(is.Installed || (a.g.SelfVariant && strings.TrimSpace(is.Error) != "")) {
			continue
		}
		g := a.g
		var folders []string
		for _, f := range g.Folders {
			if f != "" && !slices.Contains(folders, f) {
				folders = append(folders, f)
			}
		}
		g.Folders = folders
		g.AllEnabled = len(g.Folders) > 0
		for _, f := range g.Folders {
			if enabled[f] {
				g.AnyEnabled = true
			} else {
				g.AllEnabled = false
			}
		}
		var vers []string
		for _, mod := range g.Mods {
			if v := strings.TrimSpace(mod.Version); v != "" && !slices.Contains(vers, v) {
				vers = append(vers, v)
			}
		}
		g.InstalledVersion = strings.TrimSpace(is.InstalledVersion)
		if g.InstalledVersion == "" && len(vers) == 1 {
			g.InstalledVersion = vers[0]
		}
		g.Explicit = is.Explicit
		for _, mod := range g.Mods {
			if cliCanUpdate(mod.Version, g.TargetVersion) {
				g.CanUpdate = true
			}
		}
		sort.Strings(g.ChildLabels)
		g.PackageName = modFirstNonEmpty(g.PackageName, g.Identifier)
		for _, f := range g.Folders {
			managed[f] = true
		}
		out.Groups = append(out.Groups, g)
	}
	sort.SliceStable(out.Groups, func(i, j int) bool {
		return strings.ToLower(out.Groups[i].PackageName) < strings.ToLower(out.Groups[j].PackageName)
	})
	for _, mod := range modList {
		folder := cliModFolder(mod)
		if folder == "" || managed[folder] {
			continue
		}
		st, ok := mapped[folder]
		if !ok {
			st = cliModState{Source: modSourceNone, Mapping: modMappingNone}
		}
		out.Items = append(out.Items, cliModItem{Folder: folder, Mod: mod, State: st})
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		return strings.ToLower(out.Items[i].Mod.Name) < strings.ToLower(out.Items[j].Mod.Name)
	})
	return out
}

func cliPackageCategories(p lipcatalog.Package) []string {
	cats := lipcatalog.Categories(p)
	if len(cats) == 0 {
		return []string{"mod"}
	}
	return cats
}

func cliPackageDownloads(p *lipcatalog.Package) float64 {
	if p == nil || p.Downloads == nil {
		return 0
	}
	return float64(*p.Downloads)
}

func cliPackageLicense(p *lipcatalog.Package) string {
	if p == nil || p.License == nil {
		return ""
	}
	return *p.License
}

func cliPackageGameVersions(p *lipcatalog.Package) []string {
	if p == nil || p.Games == nil {
		return nil
	}
	return p.Games.Client
}

func cliPackageLoaderRanges(p *lipcatalog.Package) []string {
	v, ok := cliDefaultVariant(p)
	if !ok {
		return nil
	}
	var out []string
	for _, vv := range v.Versions {
		for _, r := range vv.LoaderRanges {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

func cliPackageDisplayID(id string) string {
	return ids.DisplayID(strings.TrimSpace(id))
}
