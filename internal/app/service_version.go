package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/instancereg"
	"github.com/liteldev/LeviLauncher/internal/mcservice"
	"github.com/liteldev/LeviLauncher/internal/mods"
	"github.com/liteldev/LeviLauncher/internal/registry"
	"github.com/liteldev/LeviLauncher/internal/storage"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/versionlaunch"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

// normalizePath lowercases, cleans, and strips UNC prefixes and trailing
// separators so that paths from the Windows registry (which may carry \\?\
// or \??\ prefixes) compare equal to regular paths.
func normalizePath(p string) string {
	norm := strings.ToLower(filepath.Clean(strings.TrimSpace(p)))
	norm = strings.TrimPrefix(norm, `\\?\`)
	norm = strings.TrimPrefix(norm, `\??\`)
	return strings.TrimSuffix(norm, string(os.PathSeparator))
}

type VersionService struct {
	launcher    launchService
	ctxProvider func() context.Context
}

type VersionMenuDetail struct {
	Name                string `json:"name"`
	Registered          bool   `json:"registered"`
	LogoDataURL         string `json:"logoDataUrl"`
	LeviLaminaInstalled bool   `json:"leviLaminaInstalled"`
}

type versionMenuDetailJob struct {
	index int
	meta  versions.VersionMeta
}

func buildVersionMenuDetails(
	metas []versions.VersionMeta,
	getLogo func(string) string,
	hasLeviLamina func(string) bool,
) []VersionMenuDetail {
	details := make([]VersionMenuDetail, len(metas))
	if len(metas) == 0 {
		return details
	}

	workerCount := min(4, len(metas))
	jobs := make(chan versionMenuDetailJob)
	var workers sync.WaitGroup
	workers.Add(workerCount)

	for range workerCount {
		go func() {
			defer workers.Done()
			for job := range jobs {
				name := job.meta.Name
				lookupName := strings.TrimSpace(name)
				detail := VersionMenuDetail{
					Name:       name,
					Registered: job.meta.Registered,
				}
				if lookupName != "" {
					if getLogo != nil {
						detail.LogoDataURL = getLogo(lookupName)
					}
					if hasLeviLamina != nil {
						detail.LeviLaminaInstalled = hasLeviLamina(lookupName)
					}
				}
				details[job.index] = detail
			}
		}()
	}

	for index, meta := range metas {
		jobs <- versionMenuDetailJob{index: index, meta: meta}
	}
	close(jobs)
	workers.Wait()
	return details
}

func NewVersionService(mc *Minecraft) *VersionService {
	if mc == nil {
		return &VersionService{}
	}
	return &VersionService{
		launcher: mc.launcher,
		// NOTE: mc.ctx is set later in mc.startupEssential(), so ctxProvider may return
		// nil before startup completes. launchContext() falls back to
		// context.Background() in that case, which means Wails app-level
		// context (events, etc.) won't be available for early callers.
		ctxProvider: func() context.Context {
			return mc.ctx
		},
	}
}

func (s *VersionService) launchContext() context.Context {
	if s.ctxProvider != nil {
		if ctx := s.ctxProvider(); ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

func (s *VersionService) LaunchVersionByName(name string) string {
	if s.launcher == nil {
		return "ERR_LAUNCH_GAME"
	}
	if errCode := versionlaunch.ValidateLaunchName(name); errCode != "" {
		return errCode
	}
	return s.launcher.Launch(s.launchContext(), name, true)
}

func (s *VersionService) LaunchVersionByNameForce(name string) string {
	if s.launcher == nil {
		return "ERR_LAUNCH_GAME"
	}
	if errCode := versionlaunch.ValidateLaunchName(name); errCode != "" {
		return errCode
	}
	return s.launcher.Launch(s.launchContext(), name, false)
}

func (s *VersionService) CreateDesktopShortcut(name string) string {
	return mcservice.CreateDesktopShortcut(name)
}

func (s *VersionService) SaveVersionMeta(name string, gameVersion string, typeStr string, enableIsolation bool, enableConsole bool, enableEditorMode bool, launchArgs string, envVars string) string {
	return mcservice.SaveVersionMeta(name, gameVersion, typeStr, enableIsolation, enableConsole, enableEditorMode, launchArgs, envVars)
}

func (s *VersionService) ListVersionMetas() []versions.VersionMeta {
	return mcservice.ListVersionMetas()
}

func (s *VersionService) ListVersionMetasWithRegistered() []versions.VersionMeta {
	metas := mcservice.ListVersionMetas()
	vdir, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vdir) == "" {
		return metas
	}
	var releaseLoc, previewLoc string
	if info, e := registry.GetAppxInfo("MICROSOFT.MINECRAFTUWP"); e == nil && info != nil {
		releaseLoc = normalizePath(storage.TranslateLegacyPath(info.InstallLocation))
	}
	if info, e := registry.GetAppxInfo("Microsoft.MinecraftWindowsBeta"); e == nil && info != nil {
		previewLoc = normalizePath(storage.TranslateLegacyPath(info.InstallLocation))
	}
	for i := range metas {
		m := &metas[i]
		isPreview := strings.EqualFold(strings.TrimSpace(m.Type), "preview")
		norm := normalizePath(filepath.Join(vdir, strings.TrimSpace(m.Name)))
		if isPreview {
			m.Registered = previewLoc != "" && norm == previewLoc
		} else {
			m.Registered = releaseLoc != "" && norm == releaseLoc
		}
	}
	return metas
}

func (s *VersionService) GetVersionMenuDetails() []VersionMenuDetail {
	return buildVersionMenuDetails(
		s.ListVersionMetasWithRegistered(),
		mcservice.GetVersionLogoDataUrl,
		func(name string) bool {
			return mods.HasNamedMod(name, "levilamina")
		},
	)
}

func (s *VersionService) GetVersionMeta(name string) versions.VersionMeta {
	return mcservice.GetVersionMeta(name)
}

func (s *VersionService) ListInheritableVersionNames(versionType string) []string {
	return mcservice.ListInheritableVersionNames(versionType)
}

func (s *VersionService) CopyVersionDataFromVersion(sourceName string, targetName string) string {
	return mcservice.CopyVersionDataFromVersion(sourceName, targetName)
}

func (s *VersionService) CopyVersionDataFromGDK(isPreview bool, targetName string) string {
	return mcservice.CopyVersionDataFromGDK(isPreview, targetName)
}

func (s *VersionService) SaveVersionLogoDataUrl(name string, dataUrl string) string {
	return mcservice.SaveVersionLogoDataUrl(name, dataUrl)
}

func (s *VersionService) SaveVersionLogoFromPath(name string, filePath string) string {
	return mcservice.SaveVersionLogoFromPath(name, filePath)
}

func (s *VersionService) GetVersionLogoDataUrl(name string) string {
	return mcservice.GetVersionLogoDataUrl(name)
}

func (s *VersionService) RemoveVersionLogo(name string) string {
	return mcservice.RemoveVersionLogo(name)
}

func (s *VersionService) ValidateVersionFolderName(name string) string {
	return mcservice.ValidateVersionFolderName(name)
}

func (s *VersionService) RenameVersionFolder(oldName string, newName string) string {
	return mcservice.RenameVersionFolder(oldName, newName)
}

func (s *VersionService) DeleteVersionFolder(name string) string {
	return mcservice.DeleteVersionFolder(name)
}

func (s *VersionService) GetInstanceBackupInfo(name string) types.InstanceBackupInfo {
	return mcservice.GetInstanceBackupInfo(name)
}

func (s *VersionService) BackupInstance(name string, request types.InstanceBackupRequest) types.InstanceBackupResult {
	return mcservice.BackupInstance(name, request)
}

func (s *VersionService) InspectInstanceBackupArchive(archivePath string) types.InstanceBackupArchiveInfo {
	return mcservice.InspectInstanceBackupArchive(archivePath)
}

func (s *VersionService) PreviewInstanceBackupRestoreConflicts(name string, request types.InstanceBackupRestoreRequest) types.InstanceBackupRestoreConflictInfo {
	return mcservice.PreviewInstanceBackupRestoreConflicts(name, request)
}

func (s *VersionService) RestoreInstanceBackup(name string, request types.InstanceBackupRestoreRequest) types.InstanceBackupRestoreResult {
	return mcservice.RestoreInstanceBackup(s.launchContext(), name, request)
}

// PlanModpackExport lists what exporting the instance as a modpack shares,
// the worlds those of player ("" picks one).
func (s *VersionService) PlanModpackExport(name string, player string) types.ModpackExportPlan {
	return mcservice.PlanModpackExport(name, player)
}

// ExportModpack writes the instance as a modpack, a .mcmodpack file.
func (s *VersionService) ExportModpack(name string, request types.ModpackExportRequest) types.ModpackExportResult {
	return mcservice.ExportModpack(s.launchContext(), name, request)
}

// RegisterVersionWithWdapp makes the instance the registered Minecraft of
// its channel. The command line uses the same code (instancereg).
func (s *VersionService) RegisterVersionWithWdapp(name string, isPreview bool) string {
	log.Printf("VersionService.RegisterVersionWithWdapp: name=%s isPreview=%t", strings.TrimSpace(name), isPreview)
	return instancereg.Register(s.launchContext(), name, isPreview)
}

// UnregisterVersionByName releases the instance's registration, keeping its
// game data.
func (s *VersionService) UnregisterVersionByName(name string) string {
	log.Printf("VersionService.UnregisterVersionByName: name=%s", strings.TrimSpace(name))
	return instancereg.Unregister(s.launchContext(), name)
}

type VersionStatus struct {
	Version      string `json:"version"`
	IsInstalled  bool   `json:"isInstalled"`
	IsDownloaded bool   `json:"isDownloaded"`
	Type         string `json:"type"`
	PackageType  string `json:"packageType"`
}

func (s *VersionService) GetInstallerDir() string {
	return mcservice.GetInstallerDir()
}

func (s *VersionService) GetVersionsDir() string {
	return mcservice.GetVersionsDir()
}

func (s *VersionService) GetVersionStatus(version string, versionType string) VersionStatus {
	return s.GetVersionStatusForPackage(version, versionType, "gdk")
}

func (s *VersionService) GetVersionStatusForPackage(version, versionType, packageType string) VersionStatus {
	st := mcservice.GetVersionStatusForPackage(version, versionType, packageType)
	return VersionStatus{
		Version:      st.Version,
		IsInstalled:  st.IsInstalled,
		IsDownloaded: st.IsDownloaded,
		Type:         st.Type,
		PackageType:  st.PackageType,
	}
}

func (s *VersionService) GetAllVersionsStatus(versionsData []map[string]interface{}) []VersionStatus {
	raw := mcservice.GetAllVersionsStatus(versionsData)
	out := make([]VersionStatus, 0, len(raw))
	for _, st := range raw {
		out = append(out, VersionStatus{
			Version:      st.Version,
			IsInstalled:  st.IsInstalled,
			IsDownloaded: st.IsDownloaded,
			Type:         st.Type,
			PackageType:  st.PackageType,
		})
	}
	return out
}

func (s *VersionService) ReconcileRegisteredFlags() {
	mcservice.ReconcileRegisteredFlags()
}
