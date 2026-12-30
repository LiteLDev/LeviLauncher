package app

import (
	"context"
	"encoding/base64"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/contentmgr"
	"github.com/liteldev/LeviLauncher/internal/curseforge"
	"github.com/liteldev/LeviLauncher/internal/curseforge/client"
	cursetypes "github.com/liteldev/LeviLauncher/internal/curseforge/client/types"
	"github.com/liteldev/LeviLauncher/internal/downloader"
	"github.com/liteldev/LeviLauncher/internal/explorer"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/gameinput"
	"github.com/liteldev/LeviLauncher/internal/lang"
	"github.com/liteldev/LeviLauncher/internal/launch"
	"github.com/liteldev/LeviLauncher/internal/leviloader"
	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/packages"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/registry"
	"github.com/liteldev/LeviLauncher/internal/resourcemeta"
	"github.com/liteldev/LeviLauncher/internal/storage"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/update"
	"github.com/liteldev/LeviLauncher/internal/utils"
	"github.com/liteldev/LeviLauncher/internal/vcruntime"
	"github.com/liteldev/LeviLauncher/internal/versionlaunch"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	EventGameInputEnsureStart      = "gameinput.ensure.start"
	EventGameInputEnsureDone       = "gameinput.ensure.done"
	EventGameInputDownloadStart    = "gameinput.download.start"
	EventGameInputDownloadProgress = "gameinput.download.progress"
	EventGameInputDownloadDone     = "gameinput.download.done"
	EventGameInputDownloadError    = "gameinput.download.error"

	EventFileDownloadStatus   = "file.download.status"
	EventFileDownloadProgress = "file.download.progress"
	EventFileDownloadDone     = "file.download.done"
	EventFileDownloadError    = "file.download.error"

	EventVcRuntimeEnsureStart      = "vcruntime.ensure.start"
	EventVcRuntimeEnsureDone       = "vcruntime.ensure.done"
	EventVcRuntimeDownloadStart    = "vcruntime.download.start"
	EventVcRuntimeDownloadProgress = "vcruntime.download.progress"
	EventVcRuntimeDownloadDone     = "vcruntime.download.done"
	EventVcRuntimeDownloadError    = "vcruntime.download.error"
	EventVcRuntimeMissing          = "vcruntime.missing"
)

var isPreloader = false

type FileDownloadProgress struct {
	Downloaded int64
	Total      int64
	Dest       string
}

var fileDownloader = downloader.NewManager(
	downloader.Events{
		Status:   EventFileDownloadStatus,
		Progress: EventFileDownloadProgress,
		Done:     EventFileDownloadDone,
		Error:    EventFileDownloadError,
		ProgressFactory: func(p downloader.DownloadProgress) any {
			return FileDownloadProgress{Downloaded: p.Downloaded, Total: p.Total, Dest: p.Dest}
		},
	},
	downloader.Options{Throttle: 250 * time.Millisecond, Resume: false, RemoveOnCancel: true},
)

type GameInputDownloadProgress struct {
	Downloaded int64
	Total      int64
}

func (a *Minecraft) StartFileDownload(url string, filename string) string {
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "ERR_INVALID_NAME"
	}
	dir := apppath.DownloadsDir()
	_ = os.MkdirAll(dir, 0o755)
	return fileDownloader.Start(a.ctx, url, filepath.Join(dir, name), "")
}

func (a *Minecraft) CancelFileDownload() {
	fileDownloader.Cancel()
}

func (a *Minecraft) GetDriveStats(root string) map[string]uint64 {
	return mcservice.GetDriveStats(root)
}

func (a *Minecraft) FetchHistoricalVersions(preferCN bool) map[string]interface{} {
	return mcservice.FetchHistoricalVersions(preferCN)
}

// IsMirrorEnabled reports whether mirrors should be used, honoring the user's
// saved switch and falling back to the China-user detection.
func (a *Minecraft) IsMirrorEnabled() bool { return mcservice.GetMirrorEnabled() }

func (a *Minecraft) SetMirrorEnabled(enabled bool) string {
	return mcservice.SetMirrorEnabled(enabled)
}

func (a *Minecraft) FetchLeviLaminaVersionDB() map[string][]string {
	res, err := mcservice.FetchLeviLaminaVersionDB()
	if err != nil {
		return map[string][]string{}
	}
	return res
}

func (a *Minecraft) InstallLeviLamina(mcVersion string, targetName string, llVersion string) string {
	return mcservice.InstallLeviLamina(a.ctx, mcVersion, targetName, llVersion)
}

func (a *Minecraft) UninstallLeviLamina(targetName string) string {
	return mcservice.UninstallLeviLamina(a.ctx, targetName)
}

func (a *Minecraft) InstallPackage(targetName string, identifier string, version string) string {
	return mcservice.InstallPackage(a.ctx, targetName, identifier, version)
}

// Background updates bind every engine event (including internal retries)
// to the session that actually requested it.
func (a *Minecraft) UpdatePackageTask(sessionID, targetName, identifier, version string) string {
	return mcservice.InstallPackage(pkgmgr.WithUpdateSession(a.ctx, sessionID), targetName, identifier, version)
}

func (a *Minecraft) UpdateCurseForgeTask(sessionID, targetName string, projectID, fileID, releaseType int64) string {
	return mcservice.InstallCurseForgeFile(pkgmgr.WithUpdateSession(a.ctx, sessionID), targetName, projectID, fileID, releaseType)
}

// CurseForgeInstallsAsPackage reports whether a CurseForge file named
// fileName installs into the instance as a package (InstallCurseForgeFile);
// otherwise it is downloaded and imported.
func (a *Minecraft) CurseForgeInstallsAsPackage(targetName string, fileName string) bool {
	return mcservice.CurseForgeInstallsAsPackage(targetName, fileName)
}

// GetCurseForgeFileGroups maps each file of files that installs together
// with other files of its project to the ids of all of them.
func (a *Minecraft) GetCurseForgeFileGroups(files []cursetypes.File) map[int64][]int64 {
	return mcservice.CurseForgeFileGroups(files)
}

// InstallCurseForgeFile installs a file of a CurseForge project into an
// instance as the package curseforge.com/<projectID>.
func (a *Minecraft) InstallCurseForgeFile(targetName string, projectID int64, fileID int64, releaseType int64) string {
	return mcservice.InstallCurseForgeFile(a.ctx, targetName, projectID, fileID, releaseType)
}

// EnsureArke installs Arke, which runs Java Edition shader packs, into an
// instance unless it is installed, before a shader pack is installed.
func (a *Minecraft) EnsureArke(targetName string) string {
	return mcservice.EnsureArke(a.ctx, targetName)
}

// InstallLocalPackage installs a package from a local ZIP archive, directory
// or lip.toml into an instance.
func (a *Minecraft) InstallLocalPackage(targetName string, path string) string {
	return mcservice.InstallLocalPackage(a.ctx, targetName, path)
}

func (a *Minecraft) UninstallPackage(targetName string, identifier string) string {
	return mcservice.UninstallPackage(a.ctx, targetName, identifier)
}

// CancelPackageTask cancels a running package task by its backend task ID.
func (a *Minecraft) CancelPackageTask(taskID string) bool {
	return pkgmgr.CancelTask(taskID)
}

func (a *Minecraft) GetPackageInstallState(targetName string, identifier string) types.PackageInstallState {
	return mcservice.GetPackageInstallState(a.ctx, targetName, identifier)
}

func (a *Minecraft) GetPackageInstallStates(targetName string, identifiers []string) []types.PackageInstallStateEntry {
	return mcservice.GetPackageInstallStates(a.ctx, targetName, identifiers)
}

// GetInstalledPackageStates returns the instance's installed packages with the
// mod folders the workspace records for each.
func (a *Minecraft) GetInstalledPackageStates(targetName string) []types.PackageInstallStateEntry {
	return mcservice.GetInstalledPackageStates(a.ctx, targetName)
}

type KnownFolder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (a *Minecraft) ListKnownFolders() []KnownFolder {
	var out []KnownFolder
	for _, k := range mcservice.ListKnownFolders() {
		out = append(out, KnownFolder{Name: k.Name, Path: k.Path})
	}
	return out
}

type ContentCounts struct {
	Worlds        int `json:"worlds"`
	ResourcePacks int `json:"resourcePacks"`
	BehaviorPacks int `json:"behaviorPacks"`
}

type ScreenshotInfo struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Dir         string `json:"dir"`
	CaptureTime int64  `json:"captureTime"`
}

func (a *Minecraft) ListServers(versionName string, player string) []types.Server {
	servers, _ := mcservice.ListServers(versionName, player)
	return servers
}

func (a *Minecraft) PingServer(host string) *mcservice.MotdBEInfo {
	info, _ := mcservice.MotdBE(host)
	return info
}

func (a *Minecraft) GetImageBase64(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	mime := http.DetectContentType(b)
	enc := base64.StdEncoding.EncodeToString(b)
	return "data:" + mime + ";base64," + enc
}

func (a *Minecraft) GetImageURL(path string) string {
	if a == nil || a.localImages == nil {
		return ""
	}
	return a.localImages.register(path)
}

type Minecraft struct {
	ctx            context.Context
	curseClient    client.CurseClient
	launcher       launchService
	contentManager contentService
	localImages    *localImageRegistry
	launcherStarts launcherStartState
	resourceMeta   *resourcemeta.Service
}

type launchService interface {
	Launch(ctx context.Context, versionName string, checkRunning bool) string
}

type contentService interface {
	ListPacksForVersion(versionName string, player string) []packages.Pack
	ListPackDetailsForVersion(versionName, player string, kind packages.PackType) []types.PackListEntry
	ImportMcpack(name string, data []byte, overwrite bool) string
	ImportMcpackPath(name string, path string, overwrite bool) string
	ImportMcaddon(name string, data []byte, overwrite bool) string
	ImportMcaddonPath(name string, path string, overwrite bool) string
	ImportMcaddonWithPlayer(name string, player string, data []byte, overwrite bool) string
	ImportMcaddonPathWithPlayer(name string, player string, path string, overwrite bool) string
	ImportMcpackWithPlayer(name string, player string, fileName string, data []byte, overwrite bool) string
	ImportMcpackPathWithPlayer(name string, player string, path string, overwrite bool) string
	IsMcpackSkinPackPath(path string) bool
	IsMcpackSkinPack(data []byte) bool
	ImportMcworld(name string, player string, fileName string, data []byte, overwrite bool) string
	ImportMcworldPath(name string, player string, path string, overwrite bool) string
	TransferPackToVersion(sourceVersionName string, sourcePackPath string, targetVersionName string, overwrite bool) string
	TransferWorldToVersion(sourceVersionName string, sourcePlayer string, sourceWorldPath string, targetVersionName string, targetPlayer string) string
	GetPackInfo(dir string) types.PackInfo
	DeletePack(name string, path string) string
	DeleteWorld(name string, path string) string
	ListScreenshots(versionName string, player string) []contentmgr.ScreenshotInfo
	DeleteScreenshot(versionName string, player string, path string) string
}

type MinecraftDeps struct {
	CurseClient    client.CurseClient
	PackManager    contentmgr.PackLoader
	Launcher       launchService
	ContentManager contentService
}

func NewMinecraft() *Minecraft {
	// The launcher window asks about the hook commands of packages.
	pkgmgr.ConfirmHooksUI = pkgmgr.WindowConfirmHooks
	return NewMinecraftWithDeps(MinecraftDeps{})
}

func NewMinecraftWithDeps(deps MinecraftDeps) *Minecraft {
	curseClient := deps.CurseClient
	if curseClient == nil {
		curseClient = client.NewCurseClient(curseforge.APIKey())
	}
	packManager := deps.PackManager
	if packManager == nil {
		packManager = packages.PackManager{}
	}
	launcher := deps.Launcher
	if launcher == nil {
		launcher = versionlaunch.New(isPreloader)
	}
	contentManager := deps.ContentManager
	if contentManager == nil {
		contentManager = contentmgr.New(contentmgr.Deps{
			BeforeDeletePack:  mcservice.UninstallLocalPack,
			BeforeDeleteWorld: mcservice.UninstallLocalWorld,
			PackLoader:        packManager,
			GetContentRoots:   mcservice.GetContentRoots,
			GetVersionGameInfo: func(name string) string {
				return mcservice.GetVersionMeta(name).GameVersion
			},
			ListDir: mcservice.ListDir,
		})
	}
	return &Minecraft{
		curseClient:    curseClient,
		launcher:       launcher,
		contentManager: contentManager,
		localImages:    newLocalImageRegistry(),
		resourceMeta:   newResourceMetaService(curseClient),
	}
}

// newResourceMetaService describes packages from the mod catalogue and
// CurseForge (with curseClient), cached in the launcher's cache folder.
func newResourceMetaService(curseClient client.CurseClient) *resourcemeta.Service {
	return &resourcemeta.Service{
		Path: filepath.Join(apppath.CacheDir(), "resource-meta.v1.json"),
		Fetch: resourcemeta.Fetchers{
			Catalog: func(ctx context.Context, id string) (*modindex.Detail, error) {
				return modindex.NewClient().FetchDetail(ctx, id)
			},
			CatalogStats: func(ctx context.Context) (map[string]modindex.IndexStats, error) {
				return modindex.NewClient().FetchIndexStats(ctx)
			},
			CurseForge: func(ctx context.Context, ids []int64) ([]cursetypes.ModData, error) {
				res, err := curseClient.GetModsByIDs(ctx, &client.GetModsByIdsListRequest{ModIds: ids})
				if err != nil {
					return nil, err
				}
				if res == nil {
					return nil, nil
				}
				return res.Data, nil
			},
		},
	}
}

// GetResourceMetas gives how the resource markets (the mod catalogue and
// CurseForge) describe the package ids they have, from the cache while it
// is fresh; refresh fetches them again. Offline, the cached ones are given.
func (a *Minecraft) GetResourceMetas(ids []string, refresh bool) []types.ResourceMeta {
	if a == nil || a.resourceMeta == nil {
		return []types.ResourceMeta{}
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.resourceMeta.Get(ctx, ids, refresh)
}

func (a *Minecraft) GetPackageReadme(projectURL string) (string, error) {
	return pkgmgr.FetchPackageReadme(projectURL)
}

func (a *Minecraft) GetGithubProxy() string {
	return pkgmgr.GithubProxy()
}

func (a *Minecraft) SetGithubProxy(proxy string) string {
	return pkgmgr.SetGithubProxy(proxy)
}

func (a *Minecraft) CacheClean() string {
	if err := pkgmgr.CacheClean(a.ctx); err != nil {
		log.Printf("pkg: cache clean failed: %v", err)
		return pkgmgr.ErrorResult(pkgmgr.ErrorCode(err), err)
	}
	return ""
}

// StartupEssential binds the Wails application context and anchors the working
// directory to the executable, so relative paths resolve regardless of how the
// launcher was started.
//
//wails:ignore
func (a *Minecraft) StartupEssential() {
	a.ctx = application.Get().Context()

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	os.Chdir(exeDir)
}

// StartupDeferred runs the startup work that may block, after the window is up.
//
//wails:ignore
func (a *Minecraft) StartupDeferred() {
	mcservice.ReconcileRegisteredFlags()
	storage.CleanImports()
	mcservice.RepairMigratedShortcuts()
}

// LocalImageMiddleware serves images registered through GetImageURL over the
// asset server.
//
//wails:ignore
func (a *Minecraft) LocalImageMiddleware(next http.Handler) http.Handler {
	return a.localImages.middleware(next)
}

func (a *Minecraft) EnsureGameInputInteractive() { go gameinput.EnsureInteractive(a.ctx) }

func (a *Minecraft) IsGameInputInstalled() bool { return gameinput.IsInstalled() }

func (a *Minecraft) EnsureVcRuntimeInteractive() { go vcruntime.EnsureInteractive(a.ctx) }

func (a *Minecraft) IsVcRuntimeInstalled() bool { return vcruntime.IsInstalled() }

func (a *Minecraft) NeedsLoaderMigration() bool { return leviloader.NeedsMigration() }

func (a *Minecraft) RunLoaderMigration() string {
	if _, err := leviloader.RunMigration(a.ctx); err != nil {
		return err.Error()
	}
	return ""
}

func (a *Minecraft) IsGamingServicesInstalled() bool {
	if _, err := registry.GetAppxInfo("Microsoft.GamingServices"); err == nil {
		return true
	}
	return false
}

func (a *Minecraft) StartMsixvcDownload(url string, md5sum string) (string, error) {
	return mcservice.StartMsixvcDownload(a.ctx, url, md5sum)
}
func (a *Minecraft) ResumeMsixvcDownload() { mcservice.ResumeMsixvcDownload() }
func (a *Minecraft) CancelMsixvcDownload() { mcservice.CancelMsixvcDownload() }
func (a *Minecraft) CancelMsixvcDownloadTask(dest string) {
	mcservice.CancelMsixvcDownloadTask(dest)
}

// PauseMsixvcDownloadTask pauses one download, keeping its partial file.
func (a *Minecraft) PauseMsixvcDownloadTask(dest string) {
	mcservice.PauseMsixvcDownloadTask(dest)
}

// ResumeMsixvcDownloadTask resumes a paused download from its partial file.
func (a *Minecraft) ResumeMsixvcDownloadTask(dest string) {
	mcservice.ResumeMsixvcDownloadTask(dest)
}

func (a *Minecraft) InstallExtractMsixvc(name string, folderName string, isPreview bool) string {
	return mcservice.InstallExtractMsixvc(a.ctx, name, folderName, isPreview)
}

func (a *Minecraft) ResolveDownloadedMsixvc(version string, versionType string) string {
	return mcservice.ResolveDownloadedMsixvc(version, versionType)
}

func (a *Minecraft) DeleteDownloadedMsixvc(version string, versionType string) string {
	return mcservice.DeleteDownloadedMsixvc(version, versionType)
}

func (a *Minecraft) OpenWorldsExplorer(name string, isPreview bool) error {
	return mcservice.OpenWorldsExplorer(name, isPreview)
}

func (a *Minecraft) OpenPathDir(dir string) error { return explorer.OpenPath(dir) }

// GetLogsDir is the folder holding the launcher's full log (startup.log), so
// the GUI can offer it next to an error message.
func (a *Minecraft) GetLogsDir() string { return apppath.LogsDir() }

func (a *Minecraft) OpenGameDataExplorer(isPreview bool) error {
	return mcservice.OpenGameDataExplorer(isPreview)
}

func (a *Minecraft) ListDrives() []string { return mcservice.ListDrives() }

func (a *Minecraft) ListDir(path string) []types.FileEntry { return mcservice.ListDir(path) }

func (a *Minecraft) GetPathSize(path string) int64 { return mcservice.GetPathSize(path) }

func (a *Minecraft) GetPathModTime(path string) int64 { return mcservice.GetPathModTime(path) }

func (a *Minecraft) GetWorldLevelName(worldDir string) string {
	return mcservice.GetWorldLevelName(worldDir)
}

func (a *Minecraft) SetWorldLevelName(worldDir string, name string) string {
	return mcservice.SetWorldLevelName(worldDir, name)
}

func (a *Minecraft) GetWorldIconDataUrl(worldDir string) string {
	return mcservice.GetWorldIconDataUrl(worldDir)
}

func (a *Minecraft) BackupWorld(worldDir string) string { return mcservice.BackupWorld(worldDir) }

func (a *Minecraft) BackupWorldWithVersion(worldDir string, versionName string) string {
	return mcservice.BackupWorldWithVersion(worldDir, versionName)
}

func (a *Minecraft) ReadWorldLevelDatFields(worldDir string) map[string]any {
	return mcservice.ReadWorldLevelDatFields(worldDir)
}

func (a *Minecraft) WriteWorldLevelDatFields(worldDir string, args map[string]any) string {
	return mcservice.WriteWorldLevelDatFields(worldDir, args)
}

func (a *Minecraft) ReadWorldLevelDatFieldsAt(worldDir string, path []string) map[string]any {
	return mcservice.ReadWorldLevelDatFieldsAt(worldDir, path)
}

func (a *Minecraft) WriteWorldLevelDatFieldsAt(worldDir string, args map[string]any) string {
	return mcservice.WriteWorldLevelDatFieldsAt(worldDir, args)
}

func (a *Minecraft) WriteTempFile(name string, data []byte) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return ""
	}
	outPath := filepath.Join(apppath.ImportsDir(), base)
	if err := fsx.WriteFileAtomic(outPath, data, 0o644); err != nil {
		return ""
	}
	return outPath
}

// RemoveTempFile removes a file that WriteTempFile or StartFileDownload
// created; any other path is left alone.
func (a *Minecraft) RemoveTempFile(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	for _, dir := range []string{apppath.ImportsDir(), apppath.DownloadsDir()} {
		if utils.NormalizeWindowsPath(filepath.Dir(p)) == utils.NormalizeWindowsPath(dir) {
			_ = os.Remove(p)
			return ""
		}
	}
	return "ERR_PATH_ESCAPE"
}

func (a *Minecraft) CreateFolder(parent string, name string) string {
	return mcservice.CreateFolder(parent, name)
}

func (a *Minecraft) GetLanguageNames() []types.LanguageJson {
	return lang.GetLanguageNames()
}

func (a *Minecraft) GetAppVersion() string { return update.GetAppVersion() }

func (a *Minecraft) GetIsBeta() bool { return update.IsBeta() }

func (a *Minecraft) CheckUpdate() types.CheckUpdate {
	cu := update.CheckUpdate(update.GetAppVersion())
	return cu
}

func (a *Minecraft) Update() bool {
	err := update.Update(update.GetAppVersion())
	if err != nil {
		log.Println(err)
		return false
	}
	return true
}

// DownloadUpdate downloads the newest launcher release in the background
// without installing or restarting. Returns "" on success, "ERR_UPDATE_CANCELLED"
// if cancelled, or an error code string on failure.
func (a *Minecraft) DownloadUpdate(expected string) string {
	_, err := update.DownloadUpdate(a.ctx, update.GetAppVersion(), expected)
	if err != nil {
		log.Println(err)
		return err.Error()
	}
	return ""
}

// CancelUpdateDownload aborts an active background launcher update download.
func (a *Minecraft) CancelUpdateDownload() bool {
	return update.CancelUpdateDownload()
}

// ApplyDownloadedUpdate installs the previously downloaded launcher update and
// restarts the launcher (or opens the macOS DMG).
func (a *Minecraft) ApplyDownloadedUpdate(expected string) string {
	if launch.CloseBlocked() {
		return "ERR_UPDATE_BUSY"
	}
	err := update.ApplyDownloadedUpdate(update.GetAppVersion(), expected)
	if err != nil {
		log.Println(err)
		return err.Error()
	}
	return ""
}

func (a *Minecraft) GetDownloadedUpdate() types.CheckUpdate { return update.DownloadedUpdate() }

func (a *Minecraft) TestMirrorLatencies(urls []string, timeoutMs int) []map[string]interface{} {
	return mcservice.TestMirrorLatencies(urls, timeoutMs)
}

func (a *Minecraft) GetBaseRoot() string { return mcservice.GetBaseRoot() }

func (a *Minecraft) SetBaseRoot(root string) string { return mcservice.SetBaseRoot(root) }

func (a *Minecraft) GetDisableDiscordRPC() bool { return mcservice.GetDisableDiscordRPC() }

func (a *Minecraft) SetDisableDiscordRPC(disable bool) string {
	return mcservice.SetDisableDiscordRPC(disable)
}

func (a *Minecraft) GetEnableBetaUpdates() bool { return mcservice.GetEnableBetaUpdates() }

// GetRunHooks returns run_hooks: whether package operations run the hook
// commands of packages.
func (a *Minecraft) GetRunHooks() bool { return mcservice.GetRunHooks() }

func (a *Minecraft) SetRunHooks(enabled bool) string { return mcservice.SetRunHooks(enabled) }

// AnswerHooksConfirmation answers a package_hooks_confirm event: yes runs the
// hook commands it listed, no skips them and the operation goes on.
func (a *Minecraft) AnswerHooksConfirmation(requestID string, yes bool) bool {
	return pkgmgr.AnswerHooksConfirmation(requestID, yes)
}

func (a *Minecraft) SetEnableBetaUpdates(enable bool) string {
	return mcservice.SetEnableBetaUpdates(enable)
}

func (a *Minecraft) GetGameLaunchBehavior() string {
	return mcservice.GetGameLaunchBehavior()
}

func (a *Minecraft) SetGameLaunchBehavior(behavior string) string {
	return mcservice.SetGameLaunchBehavior(behavior)
}

func (a *Minecraft) GetGameExitBehavior() string {
	return mcservice.GetGameExitBehavior()
}

func (a *Minecraft) SetGameExitBehavior(behavior string) string {
	return mcservice.SetGameExitBehavior(behavior)
}

func (a *Minecraft) GetMinimizeToTray() bool {
	return mcservice.GetMinimizeToTray()
}

func (a *Minecraft) SetMinimizeToTray(enable bool) string {
	return mcservice.SetMinimizeToTray(enable)
}

func (a *Minecraft) SetTrayLabels(show string, exit string) string {
	return mcservice.SetTrayLabels(show, exit)
}

func (a *Minecraft) QuitLauncher() { launch.QuitLauncher() }

// SetCloseBlocked lets the frontend mark an install or update in progress, so
// closing the window hides it to the tray instead of quitting.
func (a *Minecraft) SetCloseBlocked(blocked bool) { launch.SetCloseBlocked(blocked) }

func (a *Minecraft) ResetBaseRoot() string { return mcservice.ResetBaseRoot() }

func (a *Minecraft) CanWriteToDir(path string) bool { return mcservice.CanWriteToDir(path) }

func (a *Minecraft) GetSunTimes() mcservice.SunTimes {
	return mcservice.GetSunTimes()
}

func (a *Minecraft) ListMinecraftProcesses() []types.ProcessInfo {
	return mcservice.ListMinecraftProcesses()
}

func (a *Minecraft) KillProcess(pid int) string {
	err := mcservice.KillProcess(pid)
	if err != nil {
		return err.Error()
	}
	return ""
}

func (a *Minecraft) KillAllMinecraftProcesses() string {
	err := mcservice.KillAllMinecraftProcesses()
	if err != nil {
		return err.Error()
	}
	return ""
}

func (a *Minecraft) GetCurseForgeGameVersions(gameID string) ([]cursetypes.GameVersion, error) {
	resp, err := a.curseClient.GetGameVersions(a.ctx, gameID)
	if err != nil {
		return nil, err
	}
	var result []cursetypes.GameVersion
	seen := make(map[string]bool)
	for _, dt := range resp.Data {
		for _, v := range dt.Versions {
			if !seen[v.Name] {
				seen[v.Name] = true
				result = append(result, v)
			}
		}
	}
	return cursetypes.GameVersions(result).Sort(), nil
}

func (a *Minecraft) GetCurseForgeCategories(gameID string) ([]cursetypes.Categories, error) {
	resp, err := a.curseClient.GetCategories(a.ctx, gameID)
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func (a *Minecraft) SearchCurseForgeMods(gameID string, gameVersion string, classID int, categoryIDs []int, searchFilter string, sortField int, sortOrder int, pageSize int, index int) (*cursetypes.ModsResponse, error) {
	var opts []client.ModsQueryOption
	if gameID != "" {
		opts = append(opts, client.WithModsGameID(gameID))
	}
	if gameVersion != "" {
		opts = append(opts, client.WithModsGameVersion(gameVersion))
	}

	if classID > 0 {
		opts = append(opts, client.WithModsClassID(strconv.Itoa(classID)))
	}

	if len(categoryIDs) > 0 {
		var strIDs []string
		for _, id := range categoryIDs {
			strIDs = append(strIDs, strconv.Itoa(id))
		}
		jsonStr := "[" + strings.Join(strIDs, ",") + "]"
		opts = append(opts, client.WithModsCategoryIDs(jsonStr))
	}

	if searchFilter != "" {
		opts = append(opts, client.WithModsSeatchFilter(searchFilter))
	}
	if sortField > 0 {
		opts = append(opts, client.WithModsSortField(sortField))
	}
	if sortOrder == 1 {
		opts = append(opts, client.WithModsSortOrder("asc"))
	} else {
		opts = append(opts, client.WithModsSortOrder("desc"))
	}
	if pageSize > 0 {
		opts = append(opts, client.WithModsPageSize(int64(pageSize)))
	}
	if index > 0 {
		opts = append(opts, client.WithModsIndex(int64(index)))
	}

	return a.curseClient.GetMods(a.ctx, opts...)
}

func (a *Minecraft) GetCurseForgeModsByIDs(modIDs []int64) (*cursetypes.ModsResponse, error) {
	req := &client.GetModsByIdsListRequest{
		ModIds: modIDs,
	}

	return a.curseClient.GetModsByIDs(a.ctx, req)
}

func (a *Minecraft) GetCurseForgeModDescription(modID int64) (*cursetypes.StringResponse, error) {
	return a.curseClient.GetModDescription(a.ctx, modID)
}

func (a *Minecraft) GetCurseForgeModFiles(modID int64) (*cursetypes.GetModFilesResponse, error) {
	return a.curseClient.GetModFiles(a.ctx, modID)
}
