package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/mods"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/liteldev/LeviLauncher/internal/types"
)

// ImportService is the one import entry point for every kind of resource:
// LeviMC packages, mods, worlds, packs and add-ons, from files or
// directories.
type ImportService struct {
	mc      *Minecraft
	content contentService
}

func NewImportService(mc *Minecraft) *ImportService {
	s := &ImportService{mc: mc}
	if mc != nil {
		s.content = mc.contentManager
	}
	return s
}

// ClassifyImportPaths recognises what each path is, without importing it.
func (s *ImportService) ClassifyImportPaths(paths []string) []types.ImportItem {
	return resimport.ClassifyAll(paths)
}

// ImportResource imports one file or directory into an instance. The player
// is the one whose worlds or skin packs it goes to; blank for content shared
// by every player. A .dll is not imported here: it needs ImportDllMod.
func (s *ImportService) ImportResource(name string, player string, path string, overwrite bool) string {
	item := resimport.Classify(path)
	if item.Err != "" {
		return item.Err
	}
	switch item.Kind {
	case types.ImportKindLeviMC:
		return mcservice.InstallLocalPackage(s.ctx(), name, item.Path)
	case types.ImportKindDll:
		return "ERR_DLL_NEEDS_MANIFEST"
	case types.ImportKindUnsupported:
		return resimport.ErrUnsupported
	}
	data, err := resimport.Load(item.Path)
	if err != nil {
		if item.Kind == types.ImportKindMod {
			return "ERR_OPEN_MOD_PACKAGE"
		}
		return "ERR_OPEN_ZIP"
	}
	if item.Kind == types.ImportKindMod {
		return mods.ImportZipToMods(name, data, overwrite)
	}
	if s.content == nil {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	player = strings.TrimSpace(player)
	switch item.Kind {
	case types.ImportKindWorld:
		return s.content.ImportMcworld(name, player, item.Name, data, overwrite)
	case types.ImportKindPack:
		if player != "" {
			return s.content.ImportMcpackWithPlayer(name, player, item.Name, data, overwrite)
		}
		return s.content.ImportMcpack(name, data, overwrite)
	case types.ImportKindAddon:
		if player != "" {
			return s.content.ImportMcaddonWithPlayer(name, player, data, overwrite)
		}
		return s.content.ImportMcaddon(name, data, overwrite)
	}
	return resimport.ErrUnsupported
}

// PrepareModpackImport reads a modpack and works out the new instance an
// import sets up for it.
func (s *ImportService) PrepareModpackImport(path string) types.ModpackImportInfo {
	return mcservice.PrepareModpackImport(path)
}

// ImportDllMod adds a .dll as a mod with the manifest the user filled in.
// The entry is always the .dll file name.
func (s *ImportService) ImportDllMod(name string, path string, manifest types.ModManifestJson, overwrite bool) string {
	path = strings.TrimSpace(path)
	if !strings.EqualFold(filepath.Ext(path), ".dll") {
		return resimport.ErrUnsupported
	}
	if resimport.IsDir(path) {
		return resimport.ErrUnsupported
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "ERR_WRITE_FILE"
	}
	return mods.ImportDllToModsWithManifest(name, filepath.Base(path), data, manifest, overwrite)
}

func (s *ImportService) ctx() context.Context {
	if s.mc != nil && s.mc.ctx != nil {
		return s.mc.ctx
	}
	return context.Background()
}
