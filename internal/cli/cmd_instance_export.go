package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/modpack"
	"github.com/liteldev/LeviLauncher/internal/catalog"
	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// Seams replaced by tests.
var (
	mpPlan   = mcservice.PlanModpackExport
	mpExport = mcservice.ExportModpack
)

func init() {
	Register(&Command{
		Path:    "instance export",
		Summary: "export an instance as a modpack",
		Args:    "[<instance>]",
		Description: `Writes the instance as a modpack: a .mcmodpack file (a ZIP archive with
lip.toml at its root; the extension is added when -o names another) that
'instance create --modpack' (or the launcher window's Import) sets up on
another machine. Game files are never included. Packages installed from
outside (LeviLamina, mods from the catalogue or CurseForge) become
exact-version dependencies; the configuration of their mods (the .json and
.toml files below config/, and config.json and config.toml) is included and
applied over theirs; worlds, packs, add-ons and mods added by hand or
imported are put into the file as .mcworld, .mcpack, .mcaddon and .mcmod
assets, and the files of other local packages as files. Every export is a
modpack ("@modpack") of
the instance's game version (the dependency github.com/LiteLDev/minecraft
on a.b.c of it), with LeviLamina when the instance has it; an instance whose
game version is unknown cannot be exported.

Without -o the file is <name>-<version>.mcmodpack in the current folder.
--dry-run lists what would be shared, with the ids --exclude takes.`,
		Examples: []string{
			"instance export Survival -o survival.mcmodpack",
			"instance export Survival --dry-run",
			`instance export Survival -o pack.mcmodpack --id example.com/me/pack --pack-version 1.2.0 --exclude "world:abc="`,
		},
		Flags: []*Flag{
			StringFlag("output", "o", "<file.mcmodpack>", "where to write the modpack (default: <name>-<version>.mcmodpack)"),
			BoolFlag("dry-run", "", "list what would be shared and write nothing"),
			StringsFlag("exclude", "", "<id>", "leave an item out (ids from --dry-run)"),
			StringFlag("id", "", "<module path>", "package id (default: modpack.local/<instance>)"),
			StringFlag("pack-version", "", "<version>", "package version (default: 1.0.0)"),
			StringFlag("title", "", "<name>", "name of the modpack (default: the instance name)"),
			StringFlag("description", "", "<text>", "description of the modpack"),
		},
		MaxArgs: 1,
		Run:     runInstanceExport,
	})
}

// instanceExportResult is `instance export --json`.
type instanceExportResult struct {
	Instance string `json:"instance"`
	// Game is the version of the modpack's game dependency.
	Game       string                `json:"game"`
	LeviLamina string                `json:"leviLamina,omitempty"`
	Items      []modpack.ModpackItem `json:"items"`
	Path       string                `json:"path,omitempty"`
	Bytes      int64                 `json:"bytes,omitempty"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9._~-]+`)

var unsafeFileName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// modpackFileName is the file an export writes without -o:
// "<name>-<version>.mcmodpack", as the launcher window names it
// (frontend modpackFileName).
func modpackFileName(name, version string) string {
	clean := func(s string) string {
		return strings.TrimRight(strings.TrimSpace(unsafeFileName.ReplaceAllString(s, "_")), ". ")
	}
	base := clean(name)
	if base == "" {
		base = "modpack"
	}
	if v := clean(version); v != "" {
		base += "-" + v
	}
	return base + mcservice.ModpackFileExtension
}

// modpackSlug is a package id element made from an instance name.
func modpackSlug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-._~")
	if s == "" {
		return "modpack"
	}
	return s
}

func runInstanceExport(c *Ctx) error {
	inst, err := c.ResolveInstance(c.Arg(0))
	if err != nil {
		return err
	}
	output := strings.TrimSpace(c.String("output"))
	plan := mpPlan(inst.Name, strings.TrimSpace(c.String("player")))
	if e := Backend(plan.ErrorCode); e != nil {
		return e
	}
	excluded := map[string]bool{}
	for _, id := range c.Strings("exclude") {
		found := false
		for _, it := range plan.Items {
			if it.ID == id {
				found = true
				if it.Required {
					return UsageError("%s cannot be left out", id)
				}
			}
		}
		if !found {
			return UsageError("there is no item %q", id).WithHint("list the items with --dry-run")
		}
		excluded[id] = true
	}
	var items []modpack.ModpackItem
	for _, it := range plan.Items {
		owner := ""
		if it.Owner != nil {
			owner = *it.Owner
		}
		if !excluded[it.ID] && (owner == "" || !excluded[owner]) {
			items = append(items, it)
		}
	}
	out := instanceExportResult{Instance: inst.Name, Game: plan.Game, LeviLamina: plan.LeviLamina, Items: items}
	if plan.LeviLamina != "" && plan.SetupGameVersion != "" && plan.SetupGameVersion != plan.GameVersion {
		c.Warn("the instance runs Minecraft %s, but LeviLamina %s sets up Minecraft %s on import",
			plan.GameVersion, plan.LeviLamina, plan.SetupGameVersion)
	}

	if !c.Bool("dry-run") {
		meta := modpack.ModpackMeta{
			ID:          strings.TrimSpace(c.String("id")),
			Version:     strings.TrimSpace(c.String("pack-version")),
			Name:        strings.TrimSpace(c.String("title")),
			Description: strings.TrimSpace(c.String("description")),
		}
		if meta.ID == "" {
			meta.ID = "modpack.local/" + modpackSlug(inst.Name)
		}
		if meta.Version == "" {
			meta.Version = "1.0.0"
		}
		if meta.Name == "" {
			meta.Name = inst.Name
		}
		if output == "" {
			output = modpackFileName(meta.Name, meta.Version)
		}
		if abs, err := filepath.Abs(output); err == nil {
			output = abs
		}
		ex := make([]string, 0, len(excluded))
		for id := range excluded {
			ex = append(ex, id)
		}
		p := c.Progress()
		p.Phase("Exporting %s", inst.Name)
		res := mpExport(c.Context(), inst.Name, types.ModpackExportRequest{
			Meta: meta, Player: plan.Player, Exclude: ex, Output: output,
		})
		p.Done()
		if e := Backend(res.ErrorCode); e != nil {
			return e
		}
		out.Path, out.Bytes = res.Path, res.Size
	}

	return c.Render(out, []string{out.Path}, func(w io.Writer) error {
		kind := "modpack of Minecraft " + out.Game + " without LeviLamina"
		if out.LeviLamina != "" {
			kind = "modpack of Minecraft " + out.Game + " with LeviLamina " + out.LeviLamina
		}
		if _, err := fmt.Fprintf(w, "%s: %s\n", inst.Name, kind); err != nil {
			return err
		}
		for _, it := range out.Items {
			detail := ""
			if it.Detail != nil && *it.Detail != "" {
				detail = " " + *it.Detail
			}
			size := ""
			if it.Size > 0 {
				size = " (" + Size(it.Size) + ")"
			}
			if _, err := fmt.Fprintf(w, "  %-14s %s%s%s  [%s]\n", it.Kind, it.Name, detail, size, it.ID); err != nil {
				return err
			}
		}
		if out.Path != "" {
			c.Notice("Import it with: %s instance create --modpack %s", ProgramName, quoteArg(out.Path))
			_, err := fmt.Fprintln(w, out.Path)
			return err
		}
		return nil
	})
}

// ciInstallLocal installs a package from a local file; replaced in tests.
var ciInstallLocal = mcservice.InstallLocalPackage

// planModpack reads the modpack of instance create --modpack and returns
// the game version to install, as lip sets up a pack from its game
// dependency: with a dependency on LeviLamina, it chooses LeviLamina too;
// with one on the client game alone, it installs no LeviLamina unless asked.
func (g *giCreate) planModpack(path string) (string, error) {
	c := g.c
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	d, err := resimport.ReadPackage(abs)
	if err != nil {
		return "", Backend("ERR_MODPACK_READ").WithDetail(err.Error())
	}
	entry := resimport.ClientEntry(d)
	if entry == nil || !entry.Modpack {
		return "", UsageError("%s is not a modpack: it sets up no game", filepath.Base(abs)).
			WithHint("install it into an instance: %s mod install %s", ProgramName, quoteArg(abs))
	}
	if strings.EqualFold(filepath.Ext(abs), mcservice.ModpackFileExtension) && !resimport.EntryHasClientGame(entry) {
		return "", Backend(resimport.ErrNotAModpack)
	}
	var ranges, gameRanges []string
	for _, dep := range entry.Deps {
		ck, err := ids.ClassifyDependency(dep.Key, dep.Range)
		if err != nil {
			continue
		}
		switch ck.Kind {
		case "virtual":
			if ck.BuildHint == nil || *ck.BuildHint == "" {
				gameRanges = append(gameRanges, dep.Range)
			}
		case "normal":
			if ck.ID != nil && strings.EqualFold(*ck.ID, "github.com/LiteLDev/LeviLamina") {
				ranges = append(ranges, dep.Range)
			}
		}
	}
	if len(ranges) == 0 && len(gameRanges) == 0 {
		return "", Backend("ERR_MODPACK_NO_GAME_DEPENDENCY")
	}
	var db catalog.LoaderDB
	if len(ranges) > 0 {
		if db, err = giLoaderDB(c); err != nil {
			return "", err
		}
	}
	game, loader, ok := modSetupTarget(c, ranges, gameRanges, db)
	if !ok {
		return "", Backend("ERR_MODPACK_NO_GAME")
	}
	g.modpack = abs
	if loader != "" {
		g.loader, g.loaderWant = true, loader
	}
	if d.Info != nil && d.Info.Name != nil && strings.TrimSpace(*d.Info.Name) != "" {
		g.packName = strings.TrimSpace(*d.Info.Name)
	}
	if loader != "" {
		c.Notice("The modpack %s %s needs Minecraft %s with LeviLamina %s.", d.ID, d.Version, game, loader)
	} else {
		c.Notice("The modpack %s %s needs Minecraft %s, without LeviLamina.", d.ID, d.Version, game)
	}
	return game, nil
}

// installModpack installs the modpack of --modpack into the new instance.
func (g *giCreate) installModpack() error {
	if g.modpack == "" {
		return nil
	}
	p := g.c.Progress()
	p.Phase("Installing the modpack")
	code := ciInstallLocal(g.c.Context(), g.name, g.modpack)
	p.Done()
	return giCtxErr(g.c, code)
}
