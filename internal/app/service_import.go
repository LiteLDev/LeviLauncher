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
	mc *Minecraft
}

func NewImportService(mc *Minecraft) *ImportService {
	return &ImportService{mc: mc}
}

// ClassifyImportPaths recognises what each path is, without importing it.
func (s *ImportService) ClassifyImportPaths(paths []string) []types.ImportItem {
	return resimport.ClassifyAll(paths)
}

// ImportResource imports one file or directory into an instance. A LeviMC
// package is installed as it is; a mod, world, pack or add-on is installed
// through the package engine as its content package of levimc.internal
// (mcservice.InstallLocalPackageFor), which replaces an earlier import of the
// same content. The player is the one whose worlds it goes to; blank for the
// player the instance's layout picks. A .dll is not imported here: it needs
// ImportDllMod. A world whose name is taken is left as it is and reported
// as mcservice.ErrWorldExistsSkipped.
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
	}
	if !mcservice.IsLocalContentKind(item.Kind) {
		return resimport.ErrUnsupported
	}
	return mcservice.InstallLocalPackageFor(s.ctx(), name, strings.TrimSpace(player), item.Path)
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
