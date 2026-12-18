package mcservice

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/modpack"
	"github.com/LiteLDev/lip/sdk/go/packagefile"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/liphost"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

// modpackPlatform is the platform of the entry an export writes: the game
// is a Windows x64 program on every host.
const modpackPlatform = "win-x64"

// modpackLoaderDB is the LeviLamina version database; replaced in tests.
var modpackLoaderDB = func() (*lipcatalog.LoaderList, error) {
	raw, err := FetchLeviLaminaVersionDB()
	if err != nil {
		return nil, err
	}
	return liphost.LoaderListFromDB(raw), nil
}

type modpackExportSource struct {
	instanceDir string
	state       packagefile.StateFile
	game        versions.GameVersion
	options     modpack.PlanOptions
}

func modpackSource(name, player string) (modpackExportSource, types.ModpackExportPlan, string) {
	plan := types.ModpackExportPlan{Name: name}
	meta := GetVersionMeta(name)
	plan.GameVersion = meta.GameVersion
	if meta.PackageType == "uwp" {
		return modpackExportSource{}, plan, "ERR_UWP_UNSUPPORTED_FEATURE"
	}
	gv, ok := versions.ParseGame(meta.GameVersion)
	if !ok || strings.TrimSpace(gv.Release) == "" {
		return modpackExportSource{}, plan, "ERR_MODPACK_NO_GAME_VERSION"
	}
	// Client modpacks depend on the release line a.b.c (e.g. 1.21.130 for
	// 1.21.130.3), so drop Patch when building the modpack game dependency.
	gv.Patch = nil
	gv.BuildHint = ""

	vdir, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vdir) == "" {
		return modpackExportSource{}, plan, "ERR_ACCESS_VERSIONS_DIR"
	}
	dir := filepath.Join(vdir, strings.TrimSpace(name))
	if strings.TrimSpace(name) == "" || !utils.DirExists(dir) {
		return modpackExportSource{}, plan, "ERR_TARGET_NOT_FOUND"
	}
	sf, err := packagefile.ReadState(dir)
	if err != nil {
		return modpackExportSource{}, plan, "ERR_MODPACK_PACKAGE_STATE"
	}
	state := packagefile.StateFile{Format: 4, Side: "client", Platform: modpackPlatform}
	if sf != nil {
		state = *sf
	}
	roots := GetContentRoots(name)
	plan.Players = playerDirs(roots.UsersRoot)
	if player == "" || !slices.Contains(plan.Players, player) {
		player, _ = pkgWorldPlayer(roots.UsersRoot)
	}
	plan.Player = player
	opts := modpack.PlanOptions{
		BehaviorPacks: roots.BehaviorPacks,
		ResourcePacks: roots.ResourcePacks,
		SkinPacks:     roots.SkinPacks,
	}
	if player != "" && roots.UsersRoot != "" {
		opts.Worlds = filepath.Join(roots.UsersRoot, player, "games", "com.mojang", "minecraftWorlds")
	}
	return modpackExportSource{
		instanceDir: dir,
		state:       state,
		game:        gv,
		options:     opts,
	}, plan, ""
}

// PlanModpackExport is what exporting the instance as a modpack shares.
func PlanModpackExport(name, player string) types.ModpackExportPlan {
	src, result, code := modpackSource(name, player)
	if code != "" {
		result.ErrorCode = code
		return result
	}
	plan, err := modpack.Plan(context.Background(), src.instanceDir, src.state, src.game, &src.options)
	if err != nil {
		result.ErrorCode = "ERR_MODPACK_EXPORT"
		return result
	}
	result.Items = make([]types.ModpackItem, len(plan.Items))
	for i, it := range plan.Items {
		result.Items[i] = types.ModpackItem{
			ID:       it.ID,
			Kind:     string(it.Kind),
			Name:     it.Name,
			Detail:   it.Detail,
			Size:     it.Size,
			Files:    it.Files,
			Required: it.Required,
			Owner:    it.Owner,
		}
	}
	result.Game = src.game.Release
	if plan.Loader != nil {
		result.LeviLamina = *plan.Loader
	}
	if result.LeviLamina != "" {
		if loaders, err := modpackLoaderDB(); err == nil && loaders != nil {
			var gameRanges []string
			if result.Game != "" {
				gameRanges = []string{result.Game}
			}
			games := liphost.ParseGameBuilds(loaders.Games())
			if target, ok := lipcatalog.FindSetupTarget([]string{result.LeviLamina}, gameRanges, loaders, games); ok {
				result.SetupGameVersion = target.Game.Build
			}
		}
	}
	return result
}

// ModpackFileExtension is the file extension of a modpack: a ZIP archive
// whose lip.toml depends on "@modpack".
const ModpackFileExtension = ".mcmodpack"

type modpackProgressReporter struct {
	name string
	sink eventsink.Sink
	last time.Time
}

func (*modpackProgressReporter) Info(string)    {}
func (*modpackProgressReporter) Success(string) {}
func (*modpackProgressReporter) Warning(string) {}
func (*modpackProgressReporter) Error(string)   {}
func (r *modpackProgressReporter) Progress(p host.Progress) {
	if now := time.Now(); p.Done || p.Current == p.Total || now.Sub(r.last) >= 100*time.Millisecond {
		r.last = now
		r.sink.Emit(EventModpackExportProgress, types.ModpackExportProgress{Name: r.name, Done: p.Current, Total: p.Total})
	}
}

// ExportModpack writes the instance as a modpack to request.Output.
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
	plan, err := modpack.Plan(ctx, src.instanceDir, src.state, src.game, &src.options)
	if err != nil {
		result.ErrorCode = "ERR_MODPACK_EXPORT"
		return result
	}
	sdkMeta := modpack.ModpackMeta{
		ID:          request.Meta.ID,
		Version:     request.Meta.Version,
		Name:        request.Meta.Name,
		Description: request.Meta.Description,
	}
	if _, err := plan.Manifest(request.Exclude, sdkMeta, modpackPlatform); err != nil {
		result.ErrorCode = "ERR_MODPACK_INVALID_METADATA"
		return result
	}
	rep := &modpackProgressReporter{name: name, sink: eventsink.From(ctx)}
	if err := plan.Write(ctx, src.instanceDir, request.Exclude, sdkMeta, output, rep); err != nil {
		switch lip.CodeOf(err) {
		case lip.CodeTaskCancelled:
			result.ErrorCode = "ERR_CANCELED"
		case lip.CodeInvalidArgument:
			result.ErrorCode = "ERR_MODPACK_INVALID_METADATA"
		default:
			result.ErrorCode = "ERR_MODPACK_EXPORT"
		}
		return result
	}
	if info, err := os.Stat(output); err == nil {
		result.Size = info.Size()
	}
	return result
}
