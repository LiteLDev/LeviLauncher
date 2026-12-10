package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
)

func init() {
	Register(&Command{
		Path:    "import",
		Summary: "import worlds, packs, add-ons, mods and LeviMC packages",
		Args:    "<file|folder>...",
		Description: `Imports files and folders into an instance, whatever they hold:
.mcworld, .mctemplate (imported as a world), .mcpack, .mcaddon, .mcmod,
.mcmodpack (a modpack), .zip, .toml
(a LeviMC package file), .dll, or a folder. A .zip or folder is read as, in
this order, a LeviMC package (lip.toml at its root), a mod (a mod
manifest.json), a world (level.dat), or packs (pack manifest.json files). A
.mcmodpack must be a modpack: a ZIP archive whose lip.toml depends on
"@modpack".

A .dll is a mod whose manifest --name, --type, --mod-version and --author
fill in (defaults: the file name, preload-native and 0.0.0); they need
exactly one .dll. Worlds, and skin packs stored per player, go to the player
chosen with -p (or the only/signed-in profile).

A mod, world, pack or add-on is installed through the package manager as
its own package, which importing the same content again replaces; a world
whose name is taken is skipped. For a .dll whose mod is already there,
--overwrite replaces it and --skip-existing keeps it; otherwise you are
asked on a console.`,
		Examples: []string{
			`import "D:\Downloads\Skyblock.mcworld" BetterChat.mcmod`,
			`import ./MyPlugin -i Survival`,
			`import Tweaks.dll --name Tweaks --mod-version 1.2.0 --author Steve`,
		},
		Flags: []*Flag{
			StringFlag("name", "", "<name>", "mod name (and folder) for a .dll"),
			StringFlag("type", "", "<type>", "mod type for a .dll").WithDefault("preload-native"),
			StringFlag("mod-version", "", "<version>", "mod version for a .dll").WithDefault("0.0.0"),
			StringFlag("author", "", "<author>", "mod author for a .dll"),
			BoolFlag("overwrite", "", "replace what is already installed"),
			BoolFlag("skip-existing", "", "keep what is already installed"),
		},
		MinArgs: 1, MaxArgs: Unlimited,
		Group: GroupManage,
		Run:   runImport,
	})
}

func runImport(c *Ctx) error {
	items := make([]types.ImportItem, len(c.Args))
	dlls := 0
	for i, a := range c.Args {
		items[i] = resimport.Classify(a)
		switch {
		case items[i].Err == "ERR_FILE_NOT_FOUND":
			return Errorf(ExitNotFound, "ERR_FILE_NOT_FOUND", "no file or folder %s", a)
		case items[i].Kind == types.ImportKindUnsupported && items[i].Err == resimport.ErrUnsupported:
			return UsageError("%s is not something to import (expected %s or a folder)",
				filepath.Base(a), strings.Join(resimport.Extensions, ", ")).withCode(resimport.ErrUnsupported)
		case items[i].Kind == types.ImportKindDll:
			dlls++
		}
	}
	if (c.Changed("name") || c.Changed("type") || c.Changed("mod-version") || c.Changed("author")) && (dlls != 1 || len(c.Args) != 1) {
		return UsageError("--name, --type, --mod-version and --author describe a single .dll; import other files separately")
	}
	if name := strings.TrimSpace(c.String("name")); name != "" {
		if err := checkModFolderName(name); err != nil {
			return err
		}
	}
	dups, err := newContentDuplicates(c)
	if err != nil {
		return err
	}
	inst, err := c.ResolveInstance("")
	if err != nil {
		return err
	}

	// Worlds, and skin packs stored per player, need the player; an add-on
	// uses one when it can be found.
	shared := contentSharedSkins(inst, contentRoots(inst))
	needPlayer, wantPlayer := false, false
	for _, it := range items {
		switch it.Kind {
		case types.ImportKindWorld:
			needPlayer = needPlayer || !contentIsUWP(contentRoots(inst))
		case types.ImportKindPack, types.ImportKindAddon:
			needPlayer = needPlayer || (it.Skin && !shared)
			wantPlayer = wantPlayer || (it.Kind == types.ImportKindAddon && !shared)
		}
	}
	player := Player{}
	switch {
	case needPlayer:
		if player, err = c.ResolvePlayer(inst); err != nil {
			return err
		}
	case wantPlayer:
		if player, err = contentLenientPlayer(c, inst); err != nil {
			return err
		}
	}

	b := newContentBatch(c, len(items), "imported")
	p := c.Progress()
	for _, item := range items {
		if err := c.Context().Err(); err != nil {
			return err
		}
		label := item.Name
		it := contentItem{Item: item.Path, Kind: string(item.Kind), qid: item.Path}
		p.Phase("Importing %s", label)
		if item.Err != "" {
			it.err = importError(item.Err, item)
			b.add(it)
			continue
		}
		if item.Kind == types.ImportKindLeviMC {
			if e := modBackendError(modOps.installLocal(c.Context(), inst, item.Path)); e != nil {
				it.err = e
			} else {
				it.Status, it.line = "installed", "installed "+label
			}
			b.add(it)
			continue
		}
		if item.Kind != types.ImportKindDll {
			// A mod, world, pack or add-on is installed as its content
			// package, which replaces an earlier import of the same content.
			pl := player.ID
			if shared && item.Kind != types.ImportKindWorld || item.Kind == types.ImportKindPack && !item.Skin {
				pl = ""
			}
			contentImportResult(&it, label, modOps.installContent(c.Context(), inst, pl, item.Path), item)
			b.add(it)
			continue
		}
		dllName := strings.TrimSpace(c.String("name"))
		if item.Kind == types.ImportKindDll && dllName == "" {
			dllName = strings.TrimSpace(strings.TrimSuffix(label, filepath.Ext(label)))
			if err := checkModFolderName(dllName); err != nil {
				it.err = err.WithHint("%s import %s --name <name>", ProgramName, quoteArg(item.Path))
				b.add(it)
				continue
			}
		}
		data, err := os.ReadFile(item.Path)
		if err != nil {
			it.err = Errorf(ExitFailure, "ERR_READ_FILE", "cannot read %s: %v", item.Path, err)
			b.add(it)
			continue
		}
		run := func(overwrite bool) string {
			return modOps.importDllWith(inst, label, data, types.ModManifestJson{
				Name: dllName, Type: c.String("type"), Version: c.String("mod-version"), Author: c.String("author"),
			}, overwrite)
		}
		res := run(false)
		status := "imported"
		if contentIsDuplicate(res) {
			p.Done()
			overwrite, derr := dups.decide(c, label, res)
			switch {
			case derr != nil:
				it.err = FromError(derr)
				b.add(it)
				continue
			case !overwrite:
				it.Status, it.line = "skipped", "skipped "+label+" (already installed)"
				b.add(it)
				continue
			}
			p.Phase("Importing %s", label)
			res, status = run(true), "overwritten"
		}
		if res != "" {
			it.err = importError(res, item)
		} else {
			it.Status, it.line = status, status+" "+label
		}
		b.add(it)
	}
	p.Done()
	return b.finish()
}

// importError explains a failed import with the error of the command for
// its kind.
func importError(code string, item types.ImportItem) *Error {
	switch item.Kind {
	case types.ImportKindLeviMC, types.ImportKindMod, types.ImportKindDll:
		return modBackendError(code)
	case types.ImportKindWorld:
		return worldImportError(code, item.Path)
	}
	e := Backend(code)
	switch code {
	case "ERR_OPEN_ZIP":
		e.Message = fmt.Sprintf("cannot read %s as a pack archive", item.Name)
	case "ERR_NO_PLAYER":
		e.Message = fmt.Sprintf("%s contains a skin pack, which is stored per player", item.Name)
		e.Hint = fmt.Sprintf("%s import %s -p <player>", ProgramName, quoteArg(item.Path))
	}
	return e
}

// contentImportResult fills in an item of a batch from the result of
// installing a mod, world, pack or add-on as its content package: a world
// whose name is taken is skipped, as the package engine leaves it there.
func contentImportResult(it *contentItem, label, res string, item types.ImportItem) {
	switch code, _, _ := SplitBackendCode(res); {
	case res == "":
		it.Status, it.line = "installed", "installed "+label
	case code == mcservice.ErrWorldExistsSkipped:
		it.Status, it.line = "skipped", "skipped "+label+" (a world of that name already exists)"
	default:
		it.err = importError(res, item)
	}
}
