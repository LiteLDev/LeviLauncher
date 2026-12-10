package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/modindex"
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

// modInstallStep is one planned package install.
type modInstallStep struct {
	ref     modindex.Reference
	pkg     *modindex.Package
	variant modindex.Variant
	plan    modindex.Plan
}

func (s modInstallStep) name() string {
	return modFirstNonEmpty(s.pkg.Name, shortPackageID(s.pkg.Identifier))
}

func modPlanError(s modInstallStep, inst Instance) *Error {
	p := s.plan
	switch p.Blocker {
	case modindex.BlockVersionNotFound:
		e := Errorf(ExitNotFound, "ERR_PKG_VERSION_NOT_FOUND", "%s has no version %s", shortPackageID(s.pkg.Identifier), p.Version)
		if len(s.variant.Versions) > 0 {
			return e.WithHint("%s mod show %s --versions", ProgramName, shortPackageID(s.pkg.Identifier))
		}
		return e
	case modindex.BlockLoaderDBUnavailable:
		return modBackendError("ERR_FETCH_LL_DB")
	case modindex.BlockGameUnsupported:
		games := "none"
		if len(p.SupportedGames) > 0 {
			games = strings.Join(p.SupportedGames, ", ")
		} else if len(p.File.GameRanges) > 0 && len(p.File.LLRanges) == 0 {
			games = strings.Join(p.File.GameRanges, " or ")
		}
		return Errorf(ExitUsage, "ERR_PKG_GAME_VERSION_UNSUPPORTED", "%s %s does not run on Minecraft %s (supported: %s)",
			s.name(), p.Version, Dash(inst.Meta.GameVersion), games).
			WithHint("%s mod show %s --versions", ProgramName, shortPackageID(s.pkg.Identifier))
	case modindex.BlockLoaderCheckFailed:
		return modBackendError("ERR_PKG_QUERY_FAILED")
	case modindex.BlockNoCompatibleLoader:
		return Errorf(ExitUsage, "ERR_LL_NO_COMPATIBLE_VERSION", "no LeviLamina release for Minecraft %s fits %s %s (it needs %s)",
			Dash(inst.Meta.GameVersion), s.name(), p.Version, strings.Join(p.File.LLRanges, " or "))
	case modindex.BlockLoaderVersionInvalid:
		return Errorf(ExitNotFound, "ERR_LL_VERSION_UNSUPPORTED", "that LeviLamina version cannot run %s %s on Minecraft %s (choose from: %s)",
			s.name(), p.Version, Dash(inst.Meta.GameVersion), strings.Join(p.LoaderOptions, ", "))
	}
	return nil
}

func runModInstall(c *Ctx) error {
	refs := make([]modindex.Reference, 0, len(c.Args))
	for _, a := range c.Args {
		r, ok := modindex.ParseReference(a)
		if !ok {
			return modBackendError("ERR_PKG_INVALID_IDENTIFIER").WithDetail(a)
		}
		if modindex.IsLeviLamina(r.ID) {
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
	var db modindex.LoaderDB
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
			} else {
				c.Verbosef("%v", derr)
			}
		}
		step := modInstallStep{ref: ref, pkg: pkg, variant: variant}
		states, _ := modQueryStates(c, inst, []string{modindex.LeviLaminaID, variant.PackageIdentifier})
		step.plan = modindex.Decide(modindex.PlanInput{
			Variant: variant, Version: ref.Version, GameVersion: inst.Meta.GameVersion, DB: db,
			Loader: states[modindex.LookupKey(modindex.LeviLaminaID)], Pkg: states[modindex.LookupKey(pkg.Identifier)],
			LoaderVersion: c.String("loader-version"),
		})
		if step.plan.Blocker == modindex.BlockLoaderVersionInvalid {
			b.fail(item, Errorf(ExitNotFound, "ERR_LL_VERSION_UNSUPPORTED", "LeviLamina %s does not fit %s %s on Minecraft %s (choose from: %s)",
				c.String("loader-version"), step.name(), step.plan.Version, Dash(inst.Meta.GameVersion), strings.Join(step.plan.LoaderOptions, ", ")))
			continue
		}
		if e := modPlanError(step, inst); e != nil {
			// A modpack version for another game runs on a new instance of
			// that game, as the package manager sets up the game of a pack.
			if step.plan.Blocker == modindex.BlockGameUnsupported && step.plan.File.Modpack {
				if h := modSetupHint(c, step.plan.File.LLRanges, step.plan.File.GameRanges, db, shortPackageID(pkg.Identifier),
					step.plan.Version); h != "" {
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

// runInstallStep confirms and runs one planned install.
func runInstallStep(c *Ctx, inst Instance, s modInstallStep) (modBatchResult, string, error) {
	p := s.plan
	id := shortPackageID(s.pkg.Identifier)
	if p.Action == modindex.ActionReinstall && !p.NeedsLoader && p.InstalledVersion != "" && !c.Bool("reinstall") {
		return modBatchResult{Status: "unchanged", To: p.Version},
			fmt.Sprintf("%s %s is already installed", s.name(), p.Version), nil
	}
	if p.NeedsLoader && !c.Bool("loader-change") {
		what := "install LeviLamina " + p.LoaderVersion
		if p.ReplacesLoader {
			what = fmt.Sprintf("change LeviLamina %s to %s", p.InstalledLoader, p.LoaderVersion)
		}
		return modBatchResult{}, "", ConflictError("%s %s needs to %s, and --no-loader-change was given", s.name(), p.Version, what).
			withCode("ERR_LOADER_CHANGE_REFUSED")
	}
	var plan []string
	var risks []string
	if p.NeedsLoader {
		if p.ReplacesLoader {
			plan = append(plan, fmt.Sprintf("change LeviLamina %s to %s", p.InstalledLoader, p.LoaderVersion))
			risks = append(risks, "other mods may stop working with the new LeviLamina")
		} else {
			plan = append(plan, "install LeviLamina "+p.LoaderVersion)
		}
		if modindex.IsReleaseCandidate(p.LoaderVersion) {
			risks = append(risks, "LeviLamina "+p.LoaderVersion+" is a release candidate")
		}
	}
	verb := map[string]string{modindex.ActionInstall: "install", modindex.ActionUpgrade: "upgrade",
		modindex.ActionDowngrade: "downgrade", modindex.ActionReinstall: "reinstall", modindex.ActionPromote: "install"}[p.Action]
	switch p.Action {
	case modindex.ActionUpgrade, modindex.ActionDowngrade:
		plan = append(plan, fmt.Sprintf("%s %s %s -> %s", verb, id, p.InstalledVersion, p.Version))
	default:
		plan = append(plan, fmt.Sprintf("%s %s %s", verb, id, p.Version))
	}
	if p.Action == modindex.ActionDowngrade {
		risks = append(risks, "this is a downgrade")
	}
	summary := "Will " + strings.Join(plan, ", then ")
	if len(risks) > 0 {
		if err := c.Confirm(fmt.Sprintf("%s in %s (%s). Continue?", summary, inst.Name, strings.Join(risks, "; "))); err != nil {
			return modBatchResult{}, "", err
		}
	} else {
		c.Notice("%s in %s", summary, inst.Name)
	}
	prog := c.Progress()
	if p.NeedsLoader {
		prog.Phase("Installing LeviLamina %s", p.LoaderVersion)
		if r := modOps.installLoader(c.Context(), inst, inst.Meta.GameVersion, p.LoaderVersion); r != "" {
			prog.Done()
			if err := c.Context().Err(); err != nil {
				return modBatchResult{}, "", err
			}
			return modBatchResult{}, "", modBackendError(r)
		}
		prog.Done()
		c.Notice("Installed LeviLamina %s", p.LoaderVersion)
	}
	// An installed package is changed in place, whatever its variant, when
	// the reference names none; otherwise the variant chosen is installed
	// ("<id>#<variant>", "<id>#" for the default variant).
	target := s.variant.PackageIdentifier
	if !s.ref.HasVariant && p.Action != modindex.ActionInstall {
		target = s.pkg.Identifier
	}
	prog.Phase("Installing %s %s", id, p.Version)
	r := modOps.installPackage(c.Context(), inst, target, p.Version)
	prog.Done()
	if r != "" {
		if err := c.Context().Err(); err != nil {
			return modBatchResult{}, "", err
		}
		return modBatchResult{}, "", modBackendError(r)
	}
	res := modBatchResult{Status: p.Action, From: p.InstalledVersion, To: p.Version}
	switch p.Action {
	case modindex.ActionUpgrade:
		return res, fmt.Sprintf("upgraded %s %s -> %s", s.name(), p.InstalledVersion, p.Version), nil
	case modindex.ActionDowngrade:
		return res, fmt.Sprintf("downgraded %s %s -> %s", s.name(), p.InstalledVersion, p.Version), nil
	case modindex.ActionPromote:
		return res, fmt.Sprintf("installed %s %s (was a dependency only)", s.name(), p.Version), nil
	case modindex.ActionReinstall:
		return res, fmt.Sprintf("reinstalled %s %s", s.name(), p.Version), nil
	}
	res.From = ""
	return res, fmt.Sprintf("installed %s %s", s.name(), p.Version), nil
}

// modUpdatePlanItem is one entry of `mod update --dry-run --json`.
type modUpdatePlanItem struct {
	Mod     string `json:"mod"`
	Package string `json:"package"`
	From    string `json:"from"`
	To      string `json:"to"`
	id      string
}

// modUpdateWouldDowngrade reports whether updating from to to goes back
// a version, e.g. from an installed pre-release newer than the latest
// stable release. Versions that are not semantic versions never count.
func modUpdateWouldDowngrade(from, to string) bool {
	if _, ok := modindex.ParseSemver(from); !ok {
		return false
	}
	if _, ok := modindex.ParseSemver(to); !ok {
		return false
	}
	return modindex.CompareSemverLike(to, from) < 0
}

// modNoUpdateNotice says why a mod is not updated: it is the newest
// version, or no catalogue version runs on the instance's game.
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
		k := modindex.LookupKey(id)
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
			if it.State.Source == modindex.SourceUnique && it.State.CanUpdate {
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
			case t.item != nil && t.item.State.Source == modindex.SourceUnique && t.item.State.CanUpdate:
				add(t.label(), t.item.State.Identifier, t.item.Mod.Version)
			case t.item != nil && t.item.State.Source == modindex.SourceUnique:
				modNoUpdateNotice(c, inst, t.label(), t.item.State.TargetVersion)
				modNewerOnOtherGame(c, t.label(), t.item.State.Identifier, t.item.Mod.Version, modIndexPackage(v.index, t.item.State.Identifier), v.db)
			case t.item != nil && t.item.State.Source == modindex.SourceAmbiguous:
				c.Notice("%s matches several catalogue mods, so it cannot be updated automatically", t.label())
			default:
				c.Notice("%s was not installed from the mod catalogue; nothing to update", t.label())
			}
		}
	}
	// The catalogue may be cached; take the target versions fresh. A target
	// is the newest version that runs on the instance's game (#320).
	plan := []modUpdatePlanItem{}
	held := 0
	game := inst.Meta.GameVersion
	if v.dbErr != nil && len(cands) > 0 {
		c.Warn("could not load the LeviLamina version list, so update targets are the catalogue's latest versions and may not run on Minecraft %s", game)
	}
	for _, cd := range cands {
		var pkg *modindex.Package
		if d, err := modOps.fetchDetail(c.Context(), cd.id); err == nil {
			if p, ok := modindex.ParsePackage(d); ok {
				pkg = p
			}
		}
		if pkg == nil {
			if p, ok := v.index.Find(cd.id); ok {
				pkg = p
			}
		}
		to := modindex.UpdateTarget(pkg, game, v.db)
		if to == "" {
			modNewerOnOtherGame(c, cd.label, cd.id, cd.from, pkg, v.db)
			continue
		}
		if modindex.NormalizeSemverInput(strings.ToLower(to)) == modindex.NormalizeSemverInput(strings.ToLower(cd.from)) {
			continue
		}
		if modUpdateWouldDowngrade(cd.from, to) {
			// A warning, so --json still says why the mod was not updated.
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

// modNewerOnOtherGame tells how to run the newest version of an installed
// modpack when no version newer than from runs on the instance's game but
// one runs on another game: on a new instance of that game, as the package
// manager updates a pack across game versions.
func modNewerOnOtherGame(c *Ctx, label, id, from string, pkg *modindex.Package, db modindex.LoaderDB) {
	if pkg == nil {
		return
	}
	v, ok := pkg.DefaultVariant()
	if !ok {
		return
	}
	for _, f := range modindex.SortedFiles(v) {
		if !modindex.IsStable(f.Version) || len(f.LLRanges) == 0 && len(f.GameRanges) == 0 {
			continue
		}
		if comparePlanVersionsCLI(f.Version, from) <= 0 {
			return
		}
		if !f.Modpack {
			return
		}
		if h := modSetupHint(c, f.LLRanges, f.GameRanges, db, shortPackageID(id), f.Version); h != "" {
			c.Notice("%s %s needs another Minecraft version; %s", label, f.Version, h)
		}
		return
	}
}

// comparePlanVersionsCLI orders two mod versions as semantic versions when
// both parse, and by the dotted compare otherwise.
func comparePlanVersionsCLI(a, b string) int {
	if _, ok := modindex.ParseSemver(a); ok {
		if _, ok := modindex.ParseSemver(b); ok {
			return modindex.CompareSemverLike(a, b)
		}
	}
	return modindex.CompareVersions(a, b)
}

// modIndexPackage is the catalogue package id, or nil when the index does
// not have it.
func modIndexPackage(index *modindex.Index, id string) *modindex.Package {
	if index == nil {
		return nil
	}
	if p, ok := index.Find(id); ok {
		return p
	}
	return nil
}
