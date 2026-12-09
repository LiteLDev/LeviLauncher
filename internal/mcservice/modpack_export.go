package mcservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/modpack"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// modpackPlatform is the platform of the entry an export writes: the game
// is a Windows x64 program on every host.
const modpackPlatform = "win-x64"

// modpackLoaderDB is the LeviLamina version database; replaced in tests.
var modpackLoaderDB = func() (modindex.LoaderDB, error) {
	raw, err := FetchLeviLaminaVersionDB()
	if err != nil {
		return nil, err
	}
	return modindex.NormalizeLoaderDB(raw), nil
}

// modpackSource is what exporting the instance reads, for the player (""
// picks one as installing a world does). The game version of the instance
// is the game dependency of the export: an instance whose game version is
// unknown, or cannot be written as a SemVer version a.b.c
// (pkgmodel.ClientGameVersions: 1.21.130.3 is 1.21.130), cannot be exported (ERR_MODPACK_NO_GAME_VERSION).
func modpackSource(name, player string) (modpack.Source, types.ModpackExportPlan, string) {
	plan := types.ModpackExportPlan{Name: name}
	meta := GetVersionMeta(name)
	plan.GameVersion = meta.GameVersion
	if meta.PackageType == "uwp" {
		return modpack.Source{}, plan, "ERR_UWP_UNSUPPORTED_FEATURE"
	}
	game, _, ok := pkgmodel.ClientGameVersions(meta.GameVersion)
	if !ok {
		return modpack.Source{}, plan, "ERR_MODPACK_NO_GAME_VERSION"
	}
	vdir, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vdir) == "" {
		return modpack.Source{}, plan, "ERR_ACCESS_VERSIONS_DIR"
	}
	dir := filepath.Join(vdir, strings.TrimSpace(name))
	if strings.TrimSpace(name) == "" || !utils.DirExists(dir) {
		return modpack.Source{}, plan, "ERR_TARGET_NOT_FOUND"
	}
	lock, _, err := pkgfile.LoadWorkspace(dir)
	if err != nil {
		return modpack.Source{}, plan, "ERR_MODPACK_PACKAGE_STATE"
	}
	roots := GetContentRoots(name)
	plan.Players = playerDirs(roots.UsersRoot)
	if player == "" || !slices.Contains(plan.Players, player) {
		player, _ = pkgWorldPlayer(roots.UsersRoot)
	}
	plan.Player = player
	src := modpack.Source{
		InstanceDir:   dir,
		Lock:          lock,
		Platform:      modpackPlatform,
		Game:          game,
		BehaviorPacks: roots.BehaviorPacks,
		ResourcePacks: roots.ResourcePacks,
		SkinPacks:     roots.SkinPacks,
	}
	if player != "" && roots.UsersRoot != "" {
		src.WorldsDir = filepath.Join(roots.UsersRoot, player, "games", "com.mojang", "minecraftWorlds")
	}
	return src, plan, ""
}

// PlanModpackExport is what exporting the instance as a modpack shares
// (LiteLDev/LeviLauncher#311), the worlds those of the player. Every export
// is a modpack of the game version of the instance, with LeviLamina when
// the instance has it.
func PlanModpackExport(name, player string) types.ModpackExportPlan {
	src, result, code := modpackSource(name, player)
	if code != "" {
		result.ErrorCode = code
		return result
	}
	plan, err := modpack.BuildPlan(src)
	if err != nil {
		result.ErrorCode = "ERR_MODPACK_EXPORT"
		return result
	}
	result.Items = plan.Items
	result.Game = plan.Game
	result.LeviLamina = plan.LeviLamina
	if plan.LeviLamina != "" {
		if db, err := modpackLoaderDB(); err == nil {
			var gameRanges []string
			if plan.Game != "" {
				gameRanges = []string{plan.Game}
			}
			if game, _, ok := modindex.SetupTarget([]string{plan.LeviLamina}, gameRanges, db, nil); ok {
				result.SetupGameVersion = game
			}
		}
	}
	return result
}

// ModpackFileExtension is the file extension of a modpack: a ZIP archive
// whose lip.toml depends on "@modpack".
const ModpackFileExtension = ".mcmodpack"

// ExportModpack writes the instance as a modpack to request.Output, a ZIP
// archive with the .mcmodpack extension (appended when the output has
// another one), through a staging file so that a failure leaves no partial
// file.
func ExportModpack(ctx context.Context, name string, request types.ModpackExportRequest) types.ModpackExportResult {
	result := types.ModpackExportResult{}
	output := strings.TrimSpace(request.Output)
	if output == "" {
		result.ErrorCode = "ERR_MODPACK_OUTPUT"
		return result
	}
	if !strings.EqualFold(filepath.Ext(output), ModpackFileExtension) {
		output += ModpackFileExtension
	}
	result.Path = output
	src, _, code := modpackSource(name, request.Player)
	if code != "" {
		result.ErrorCode = code
		return result
	}
	plan, err := modpack.BuildPlan(src)
	if err != nil {
		result.ErrorCode = "ERR_MODPACK_EXPORT"
		return result
	}
	if _, err := plan.Manifest(modpack.Exclude(request.Exclude), request.Meta, modpackPlatform); err != nil {
		result.ErrorCode = "ERR_MODPACK_INVALID_METADATA"
		return result
	}

	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		result.ErrorCode = "ERR_MODPACK_OUTPUT"
		return result
	}
	out, err := fsx.CreateTemp(filepath.Dir(output), output)
	if err != nil {
		result.ErrorCode = "ERR_MODPACK_OUTPUT"
		return result
	}
	staging := out.Name()
	defer os.Remove(staging) // a no-op once renamed

	sink := eventsink.From(ctx)
	var last time.Time
	progress := func(done, total int64) {
		if now := time.Now(); done == total || now.Sub(last) >= 100*time.Millisecond {
			last = now
			sink.Emit(EventModpackExportProgress, types.ModpackExportProgress{Name: name, Done: done, Total: total})
		}
	}
	werr := plan.Write(ctx, src, modpack.Exclude(request.Exclude), request.Meta, out, progress)
	cerr := out.Close()
	switch {
	case errors.Is(werr, context.Canceled):
		result.ErrorCode = "ERR_CANCELED"
		return result
	case errors.Is(werr, modpack.ErrInvalidMeta):
		result.ErrorCode = "ERR_MODPACK_INVALID_METADATA"
		return result
	case errors.Is(werr, modpack.ErrNoGameVersion):
		result.ErrorCode = "ERR_MODPACK_NO_GAME_VERSION"
		return result
	case werr != nil || cerr != nil:
		result.ErrorCode = "ERR_MODPACK_EXPORT"
		return result
	}
	_ = os.Remove(output)
	if err := os.Rename(staging, output); err != nil {
		result.ErrorCode = "ERR_MODPACK_OUTPUT"
		return result
	}
	if info, err := os.Stat(output); err == nil {
		result.Size = info.Size()
	}
	return result
}
