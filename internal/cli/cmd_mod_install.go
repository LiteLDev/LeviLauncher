package cli

import (
	"fmt"
	"io"
	"strings"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

func init() {
	Register(&Command{
		Path:    "mod install",
		Summary: "install, upgrade or downgrade mods from the catalogue",
		Args:    "<package[@version]>...",
		Description: `Installs mods from the LeviLamina mod catalogue into an instance (GDK only).
<package> is owner/repo, github.com/owner/repo or a URL, optionally with
#variant and @version. Without a variant, the one made for the client is
installed: the default variant, else the first by name that has a build for
the client on this platform ("owner/repo#" names the default variant). Without a version, the newest one that runs on the instance's game
version is installed.

When the mod needs LeviLamina and the installed one does not fit (or none is
installed), a compatible LeviLamina is installed first: the newest stable
one, or --loader-version. Replacing LeviLamina, downgrading a mod or using a
LeviLamina release candidate asks for confirmation (--yes answers it).

Installing a mod that is present only as a dependency of another mod marks
it as installed explicitly. Installing the version already installed does
nothing unless --reinstall is given.`,
		Examples: []string{
			"mod install LiteLDev/LegacyMoney",
			"mod install LiteLDev/LegacyMoney@0.9.2 -i Survival --yes",
			"mod install LiteLDev/LegacyMoney --no-loader-change",
		},
		Flags: []*Flag{
			StringFlag("loader-version", "", "<version>", "LeviLamina version to install when the mod needs one"),
			BoolFlag("loader-change", "", "install or change LeviLamina when the mod needs it (--no-loader-change fails instead)").WithDefault("true"),
			BoolFlag("reinstall", "", "install again when that version is already installed"),
		},
		MinArgs: 1, MaxArgs: Unlimited,
		Run: runModInstall,
	})
	Register(&Command{
		Path:    "mod update",
		Summary: "update catalogue mods to their newest version",
		Args:    "[<mod>...]",
		Description: `Updates mods installed from the catalogue to the newest stable version the
catalogue offers. Name mods by package (owner/repo), folder or name, or
use --all for every outdated mod. Mods added from files that match a
catalogue package are updated through the package manager too.

The plan is shown and confirmed first (--yes answers it); --dry-run only
shows it.`,
		Examples: []string{"mod update --all", "mod update LiteLDev/LegacyMoney --yes", "mod update --all --dry-run --json"},
		Flags: []*Flag{
			BoolFlag("all", "", "update every outdated mod"),
			BoolFlag("dry-run", "n", "only show what would be updated"),
			BoolFlag("refresh", "", "fetch the mod catalogue again instead of using the cached copy"),
		},
		MaxArgs: Unlimited,
		Run:     runModUpdate,
	})
}

type modInstallStep struct {
	ref              modRef
	pkg              *lipcatalog.Package
	variant          lipcatalog.Variant
	plan             lipcatalog.InstallPlan
	chosen           lipcatalog.VariantVersion
	installedVersion string
	installedLoader  string
	replacesLoader   bool
	supportedGames   []string
}

func (s modInstallStep) name() string {
	return modFirstNonEmpty(s.pkg.Name, shortPackageID(s.pkg.Identifier))
}

func (s modInstallStep) version() string {
	if s.plan.Version != nil {
		return *s.plan.Version
	}
	return ""
}

func (s modInstallStep) loaderVersion() string {
	if s.plan.LoaderVersion != nil {
		return *s.plan.LoaderVersion
	}
	return ""
}

func (s modInstallStep) blocker() string {
	if s.plan.Blocker != nil {
		return *s.plan.Blocker
	}
	return ""
}

func (s modInstallStep) action() string {
	if s.plan.Action == "mark" {
		return "promote"
	}
	return s.plan.Action
}

func modPlanError(s modInstallStep, inst Instance) *Error {
	ver := s.version()
	switch s.blocker() {
	case lip.CodeVersionNotFound:
		e := Errorf(ExitNotFound, "ERR_PKG_VERSION_NOT_FOUND", "%s has no version %s", shortPackageID(s.pkg.Identifier), ver)
		if len(s.variant.Versions) > 0 {
			return e.WithHint("%s mod show %s --versions", ProgramName, shortPackageID(s.pkg.Identifier))
		}
		return e
	case lip.CodeFetchLLDB:
		return modBackendError("ERR_FETCH_LL_DB")
	case lip.CodeGameVersionUnsupported:
		games := "none"
		if len(s.supportedGames) > 0 {
			games = strings.Join(s.supportedGames, ", ")
		} else if len(s.chosen.GameRanges) > 0 && len(s.chosen.LoaderRanges) == 0 {
			games = strings.Join(s.chosen.GameRanges, " or ")
		}
		return Errorf(ExitUsage, "ERR_PKG_GAME_VERSION_UNSUPPORTED", "%s %s does not run on Minecraft %s (supported: %s)",
			s.name(), ver, Dash(inst.Meta.GameVersion), games).
			WithHint("%s mod show %s --versions", ProgramName, shortPackageID(s.pkg.Identifier))
	case lip.CodeQueryFailed:
		return modBackendError("ERR_PKG_QUERY_FAILED")
	case lip.CodeLLNoCompatibleVersion:
		return Errorf(ExitUsage, "ERR_LL_NO_COMPATIBLE_VERSION", "no LeviLamina release for Minecraft %s fits %s %s (it needs %s)",
			Dash(inst.Meta.GameVersion), s.name(), ver, strings.Join(s.chosen.LoaderRanges, " or "))
	case lip.CodeLLVersionUnsupported:
		return Errorf(ExitNotFound, "ERR_LL_VERSION_UNSUPPORTED", "that LeviLamina version cannot run %s %s on Minecraft %s (choose from: %s)",
			s.name(), ver, Dash(inst.Meta.GameVersion), strings.Join(s.plan.LoaderChoices, ", "))
	}
	return nil
}

func toCatalogInstallState(st cliInstallState) lipcatalog.InstallState {
	out := lipcatalog.InstallState{Installed: st.Installed, Explicit: st.Explicit}
	if v := strings.TrimSpace(st.InstalledVersion); v != "" {
		out.Version = &v
	}
	if e := strings.TrimSpace(st.Error); e != "" {
		out.Error = &e
	}
	return out
}

func runModInstall(c *Ctx) error {
	refs := make([]modRef, 0, len(c.Args))
	for _, a := range c.Args {
		r, ok := cliParseModRef(a)
		if !ok {
			return modBackendError("ERR_PKG_INVALID_IDENTIFIER").WithDetail(a)
		}
		if cliIsLeviLaminaID(r.ID) {
			return modErrLoader()
		}
		refs = append(refs, r)
	}
	inst, err := c.ResolveInstance("")
	if err != nil {
		return err
	}
	if err := modRequireGDK(inst); err != nil {
		return err
	}
	var db catalog.LoaderDB
	var loaders *lipcatalog.LoaderList
	dbLoaded := false
	b := newModBatch(c, len(refs))
	for _, ref := range refs {
		if b.interrupted() {
			break
		}
		item := shortPackageID(ref.ID)
		pkg, _, err := modFetchPackage(c, ref)
		if err != nil {
			b.fail(item, err)
			continue
		}
		item = shortPackageID(pkg.Identifier)
		variant, err := modPickVariant(pkg, ref.Variant, ref.HasVariant)
		if err != nil {
			b.fail(item, err)
			continue
		}
		if !dbLoaded {
			dbLoaded = true
			if d, derr := modLoaderDB(c); derr == nil {
				db = d
				loaders = liphost.LoaderListFromDB(db)
			} else {
				c.Verbosef("%v", derr)
			}
		}
		pkgArg := variant.PackageArgument
		if variant.Key == "" {
			pkgArg = pkg.Identifier + "#"
		}
		states, _ := modQueryStates(c, inst, []string{cliLeviLaminaID, pkgArg})
		loaderSt := states[cliLookupKey(cliLeviLaminaID)]
		pkgSt := states[cliLookupKey(pkg.Identifier)]
		var reqVer *string
		if ref.Version != "" {
			v := ref.Version
			reqVer = &v
		}
		var reqLoader *string
		if lv := strings.TrimSpace(c.String("loader-version")); lv != "" {
			reqLoader = &lv
		}
		var gamePtr *versions.GameVersion
		if gv, ok := versions.ParseGame(inst.Meta.GameVersion); ok {
			gamePtr = &gv
		}
		plan := lipcatalog.Decide(lipcatalog.PlanInput{
			Variant:       variant,
			Version:       reqVer,
			Game:          gamePtr,
			Loaders:       loaders,
			Loader:        toCatalogInstallState(loaderSt),
			Package:       toCatalogInstallState(pkgSt),
			LoaderVersion: reqLoader,
		})
		var chosen lipcatalog.VariantVersion
		if plan.Version != nil {
			for _, vv := range variant.Versions {
				if strings.EqualFold(cliNormalizeSemver(vv.Version), cliNormalizeSemver(*plan.Version)) {
					chosen = vv
					break
				}
			}
		}
		step := modInstallStep{
			ref:              ref,
			pkg:              pkg,
			variant:          variant,
			plan:             plan,
			chosen:           chosen,
			installedVersion: pkgSt.InstalledVersion,
			installedLoader:  loaderSt.InstalledVersion,
			replacesLoader:   plan.NeedsLoader && loaderSt.Installed,
			supportedGames:   cliSupportedGameVersions(chosen.LoaderRanges, db),
		}
		if step.blocker() == lip.CodeLLVersionUnsupported {
			b.fail(item, Errorf(ExitNotFound, "ERR_LL_VERSION_UNSUPPORTED", "LeviLamina %s does not fit %s %s on Minecraft %s (choose from: %s)",
				c.String("loader-version"), step.name(), step.version(), Dash(inst.Meta.GameVersion), strings.Join(step.plan.LoaderChoices, ", ")))
			continue
		}
		if e := modPlanError(step, inst); e != nil {
			if step.blocker() == lip.CodeGameVersionUnsupported && step.chosen.Modpack {
				if h := modSetupHint(c, step.chosen.LoaderRanges, step.chosen.GameRanges, db, shortPackageID(pkg.Identifier),
					step.version()); h != "" {
					e = e.WithHint("%s", h)
				}
			}
			b.fail(item, e)
			continue
		}
		res, line, err := runInstallStep(c, inst, step)
		if err != nil {
			b.fail(item, err)
			continue
		}
		res.Item = item
		b.ok(res, item, line)
	}
	return b.done()
}

func runInstallStep(c *Ctx, inst Instance, s modInstallStep) (modBatchResult, string, error) {
	p := s.plan
	ver := s.version()
	llVer := s.loaderVersion()
	action := s.action()
	id := shortPackageID(s.pkg.Identifier)
	if action == "reinstall" && !p.NeedsLoader && s.installedVersion != "" && !c.Bool("reinstall") {
		return modBatchResult{Status: "unchanged", To: ver},
			fmt.Sprintf("%s %s is already installed", s.name(), ver), nil
	}
	if p.NeedsLoader && !c.Bool("loader-change") {
		what := "install LeviLamina " + llVer
		if s.replacesLoader {
			what = fmt.Sprintf("change LeviLamina %s to %s", s.installedLoader, llVer)
		}
		return modBatchResult{}, "", ConflictError("%s %s needs to %s, and --no-loader-change was given", s.name(), ver, what).
			withCode("ERR_LOADER_CHANGE_REFUSED")
	}
	var planLines []string
	var risks []string
	if p.NeedsLoader {
		if s.replacesLoader {
			planLines = append(planLines, fmt.Sprintf("change LeviLamina %s to %s", s.installedLoader, llVer))
			risks = append(risks, "other mods may stop working with the new LeviLamina")
		} else {
			planLines = append(planLines, "install LeviLamina "+llVer)
		}
		if cliIsReleaseCandidate(llVer) {
			risks = append(risks, "LeviLamina "+llVer+" is a release candidate")
		}
	}
	verb := map[string]string{"install": "install", "upgrade": "upgrade",
		"downgrade": "downgrade", "reinstall": "reinstall", "promote": "install"}[action]
	switch action {
	case "upgrade", "downgrade":
		planLines = append(planLines, fmt.Sprintf("%s %s %s -> %s", verb, id, s.installedVersion, ver))
	default:
		planLines = append(planLines, fmt.Sprintf("%s %s %s", verb, id, ver))
	}
	if action == "downgrade" {
		risks = append(risks, "this is a downgrade")
	}
	summary := "Will " + strings.Join(planLines, ", then ")
	if len(risks) > 0 {
		if err := c.Confirm(fmt.Sprintf("%s in %s (%s). Continue?", summary, inst.Name, strings.Join(risks, "; "))); err != nil {
			return modBatchResult{}, "", err
		}
	} else {
		c.Notice("%s in %s", summary, inst.Name)
	}
	prog := c.Progress()
	if p.NeedsLoader {
		prog.Phase("Installing LeviLamina %s", llVer)
		if r := modOps.installLoader(c.Context(), inst, inst.Meta.GameVersion, llVer); r != "" {
			prog.Done()
			if err := c.Context().Err(); err != nil {
				return modBatchResult{}, "", err
			}
			return modBatchResult{}, "", modBackendError(r)
		}
		prog.Done()
		c.Notice("Installed LeviLamina %s", llVer)
	}
	target := s.variant.PackageArgument
	if s.variant.Key == "" {
		target = s.pkg.Identifier + "#"
	}
	if !s.ref.HasVariant && action != "install" {
		target = s.pkg.Identifier
	}
	prog.Phase("Installing %s %s", id, ver)
	r := modOps.installPackage(c.Context(), inst, target, ver)
	prog.Done()
	if r != "" {
		if err := c.Context().Err(); err != nil {
			return modBatchResult{}, "", err
		}
		return modBatchResult{}, "", modBackendError(r)
	}
	res := modBatchResult{Status: action, From: s.installedVersion, To: ver}
	switch action {
	case "upgrade":
		return res, fmt.Sprintf("upgraded %s %s -> %s", s.name(), s.installedVersion, ver), nil
	case "downgrade":
		return res, fmt.Sprintf("downgraded %s %s -> %s", s.name(), s.installedVersion, ver), nil
	case "promote":
		return res, fmt.Sprintf("installed %s %s (was a dependency only)", s.name(), ver), nil
	case "reinstall":
		return res, fmt.Sprintf("reinstalled %s %s", s.name(), ver), nil
	}
	res.From = ""
	return res, fmt.Sprintf("installed %s %s", s.name(), ver), nil
}

type modUpdatePlanItem struct {
	Mod     string `json:"mod"`
	Package string `json:"package"`
	From    string `json:"from"`
	To      string `json:"to"`
	id      string
}

func modUpdateWouldDowngrade(from, to string) bool {
	if _, ok := versions.Parse(cliNormalizeSemver(from)); !ok {
		return false
	}
	if _, ok := versions.Parse(cliNormalizeSemver(to)); !ok {
		return false
	}
	return cliCompareSemverLike(to, from) < 0
}

func modNoUpdateNotice(c *Ctx, inst Instance, label, target string) {
	if target == "" && strings.TrimSpace(inst.Meta.GameVersion) != "" {
		c.Notice("no version of %s in the mod catalogue runs on Minecraft %s; nothing to update", label, inst.Meta.GameVersion)
		return
	}
	c.Notice("%s is already the newest version (%s)", label, Dash(target))
}

func runModUpdate(c *Ctx) error {
	if c.Bool("all") == (len(c.Args) > 0) {
		return UsageError("name the mods to update, or use --all").WithHint("%s mod update --all", ProgramName)
	}
	inst, err := c.ResolveInstance("")
	if err != nil {
		return err
	}
	if err := modRequireGDK(inst); err != nil {
		return err
	}
	v, err := modLoadView(c, inst, true, c.Bool("refresh"), true)
	if err != nil {
		return err
	}
	if v.catErr != nil {
		return v.catErr
	}
	if v.stateErr != "" {
		return modBackendError(v.stateErr)
	}
	type cand struct {
		label, id, from string
	}
	var cands []cand
	seen := map[string]bool{}
	add := func(label, id, from string) {
		k := cliLookupKey(id)
		if seen[k] {
			return
		}
		seen[k] = true
		cands = append(cands, cand{label, id, from})
	}
	if c.Bool("all") {
		for _, g := range v.listing.Groups {
			if g.CanUpdate {
				add(g.PackageName, g.Identifier, g.InstalledVersion)
			}
		}
		for _, it := range v.listing.Items {
			if it.State.Source == modSourceUnique && it.State.CanUpdate {
				add(modFirstNonEmpty(it.Mod.Name, it.Folder), it.State.Identifier, it.Mod.Version)
			}
		}
	} else {
		targets, err := v.resolveMods(c, c.Args)
		if err != nil {
			return err
		}
		for _, t := range targets {
			switch {
			case t.group != nil && t.group.CanUpdate:
				add(t.group.PackageName, t.group.Identifier, t.group.InstalledVersion)
			case t.group != nil:
				modNoUpdateNotice(c, inst, t.label(), t.group.TargetVersion)
				modNewerOnOtherGame(c, t.label(), t.group.Identifier, t.group.InstalledVersion, modIndexPackage(v.index, t.group.Identifier), v.db)
			case t.item != nil && t.item.State.Source == modSourceUnique && t.item.State.CanUpdate:
				add(t.label(), t.item.State.Identifier, t.item.Mod.Version)
			case t.item != nil && t.item.State.Source == modSourceUnique:
				modNoUpdateNotice(c, inst, t.label(), t.item.State.TargetVersion)
				modNewerOnOtherGame(c, t.label(), t.item.State.Identifier, t.item.Mod.Version, modIndexPackage(v.index, t.item.State.Identifier), v.db)
			case t.item != nil && t.item.State.Source == modSourceAmbiguous:
				c.Notice("%s matches several catalogue mods, so it cannot be updated automatically", t.label())
			default:
				c.Notice("%s was not installed from the mod catalogue; nothing to update", t.label())
			}
		}
	}
	plan := []modUpdatePlanItem{}
	held := 0
	game := inst.Meta.GameVersion
	if v.dbErr != nil && len(cands) > 0 {
		c.Warn("could not load the LeviLamina version list, so update targets are the catalogue's latest versions and may not run on Minecraft %s", game)
	}
	for _, cd := range cands {
		var pkg *lipcatalog.Package
		if d, err := modOps.fetchDetail(c.Context(), cd.id); err == nil {
			if p, ok := cliDetailToPackage(d, cliTargetPlatform); ok {
				pkg = p
			}
		}
		if pkg == nil {
			if p, ok := cliFindPackage(v.index, cd.id); ok {
				pkg = p
			}
		}
		to := cliUpdateTarget(pkg, game, v.db)
		if to == "" {
			modNewerOnOtherGame(c, cd.label, cd.id, cd.from, pkg, v.db)
			continue
		}
		if cliNormalizeSemver(strings.ToLower(to)) == cliNormalizeSemver(strings.ToLower(cd.from)) {
			continue
		}
		if modUpdateWouldDowngrade(cd.from, to) {
			latest := "the catalogue's latest stable " + to
			if v.db != nil {
				latest = fmt.Sprintf("%s, the newest version that runs on Minecraft %s", to, game)
			}
			c.Warn("%s %s is newer than %s; to downgrade, run: %s mod install %s@%s",
				cd.label, cd.from, latest, ProgramName, shortPackageID(cd.id), to)
			held++
			continue
		}
		plan = append(plan, modUpdatePlanItem{Mod: cd.label, Package: shortPackageID(cd.id), From: cd.from, To: to, id: cd.id})
	}
	if len(plan) == 0 {
		if c.G.JSON && c.Bool("dry-run") {
			return c.JSON(plan)
		}
		if c.Bool("all") && held == 0 {
			c.Notice("Everything is up to date.")
		}
		if c.G.JSON {
			return c.JSON([]modBatchResult{})
		}
		return nil
	}
	showPlan := func(w io.Writer) error {
		rows := make([][]string, len(plan))
		for i, p := range plan {
			rows[i] = []string{p.Mod, p.Package, Dash(p.From) + " -> " + p.To}
		}
		return Table(w, []string{"MOD", "PACKAGE", "UPDATE"}, rows)
	}
	if c.Bool("dry-run") {
		ids := make([]string, len(plan))
		for i, p := range plan {
			ids[i] = p.Package
		}
		return c.Render(plan, ids, showPlan)
	}
	var buf strings.Builder
	_ = showPlan(&buf)
	c.Notice("%s", buf.String())
	n := "1 mod"
	if len(plan) > 1 {
		n = fmt.Sprintf("%d mods", len(plan))
	}
	if err := c.Confirm(fmt.Sprintf("Update %s in %s?", n, inst.Name)); err != nil {
		return err
	}
	b := newModBatch(c, len(plan))
	for _, p := range plan {
		if b.interrupted() {
			break
		}
		prog := c.Progress()
		prog.Phase("Updating %s to %s", p.Package, p.To)
		r := modOps.installPackage(c.Context(), inst, p.id, p.To)
		prog.Done()
		if r != "" {
			if err := c.Context().Err(); err != nil {
				b.fail(p.Package, err)
				break
			}
			b.fail(p.Package, modBackendError(r))
			continue
		}
		b.ok(modBatchResult{Item: p.Package, Status: "upgraded", From: p.From, To: p.To}, p.Package,
			fmt.Sprintf("updated %s %s -> %s", p.Mod, Dash(p.From), p.To))
	}
	return b.done()
}

func modNewerOnOtherGame(c *Ctx, label, id, from string, pkg *lipcatalog.Package, db catalog.LoaderDB) {
	if pkg == nil {
		return
	}
	v, ok := cliDefaultVariant(pkg)
	if !ok {
		return
	}
	for _, f := range cliSortedVersions(v) {
		if !versions.IsStable(cliNormalizeSemver(f.Version)) || len(f.LoaderRanges) == 0 && len(f.GameRanges) == 0 {
			continue
		}
		if comparePlanVersionsCLI(f.Version, from) <= 0 {
			return
		}
		if !f.Modpack {
			return
		}
		if h := modSetupHint(c, f.LoaderRanges, f.GameRanges, db, shortPackageID(id), f.Version); h != "" {
			c.Notice("%s %s needs another Minecraft version; %s", label, f.Version, h)
		}
		return
	}
}

func comparePlanVersionsCLI(a, b string) int {
	if _, ok := versions.Parse(cliNormalizeSemver(a)); ok {
		if _, ok := versions.Parse(cliNormalizeSemver(b)); ok {
			return cliCompareSemverLike(a, b)
		}
	}
	return catalog.CompareVersions(a, b)
}

func modIndexPackage(index *lipcatalog.CatalogIndex, id string) *lipcatalog.Package {
	if index == nil {
		return nil
	}
	if p, ok := cliFindPackage(index, id); ok {
		return p
	}
	return nil
}
