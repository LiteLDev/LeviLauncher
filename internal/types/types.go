package types

type VersionJson struct {
	Name        string `json:"name"`
	Uuid        string `json:"uuid"`
	Version     string `json:"version"`
	IsPreview   bool   `json:"isPreview"`
	IsPreLoader bool   `json:"isPreLoader"`
}

type MinecraftVersion struct {
	Version   string `json:"version"`
	Uuid      string `json:"uuid"`
	Type      int    `json:"type"`
	SupportPL bool   `json:"supportPL"`
}

type LocalVersion struct {
	Name        string `json:"name"`
	Uuid        string `json:"uuid"`
	Path        string `json:"path"`
	Version     string `json:"version"`
	IsLaunched  bool   `json:"isLaunched"`
	IsPreview   bool   `json:"isPreview"`
	IsPreLoader bool   `json:"isPreLoader"`
}

type PreloaderJson struct {
	ColorLog bool   `json:"colorLog"`
	LogLevel int    `json:"logLevel"`
	LogPath  string `json:"logPath"`
	ModsPath string `json:"modsPath"`
	Version  int    `json:"version"`
}

type ModManifestJson struct {
	Name    string `json:"name"`
	Entry   string `json:"entry"`
	Version string `json:"version"`
	Type    string `json:"type"`
	Author  string `json:"author,omitempty"`
}

type ModInfo struct {
	Name    string `json:"name"`
	Entry   string `json:"entry"`
	Version string `json:"version"`
	Type    string `json:"type"`
	Author  string `json:"author,omitempty"`
	Folder  string `json:"folder"`
}

type LanguageJson struct {
	Code     string `json:"code"`
	Language string `json:"language"`
}

type CheckUpdate struct {
	IsUpdate bool   `json:"isUpdate"`
	Version  string `json:"version"`
	Body     string `json:"body"`
}

type FileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

type MirrorTestResult struct {
	URL       string `json:"url"`
	LatencyMs int64  `json:"latencyMs"`
	Ok        bool   `json:"ok"`
	Status    int    `json:"status"`
	Error     string `json:"error,omitempty"`
}

type ContentRoots struct {
	Base          string `json:"base"`
	PackageType   string `json:"packageType,omitempty"`
	ComMojangRoot string `json:"comMojangRoot,omitempty"`
	Worlds        string `json:"worlds,omitempty"`
	SkinPacks     string `json:"skinPacks,omitempty"`
	Screenshots   string `json:"screenshots,omitempty"`
	UsersRoot     string `json:"usersRoot"`
	ResourcePacks string `json:"resourcePacks"`
	BehaviorPacks string `json:"behaviorPacks"`
	IsIsolation   bool   `json:"isIsolation"`
	IsPreview     bool   `json:"isPreview"`
}

type InstanceBackupScope struct {
	Key         string                    `json:"key"`
	Label       string                    `json:"label"`
	Path        string                    `json:"path"`
	Size        int64                     `json:"size"`
	Selectable  bool                      `json:"selectable"`
	Exists      bool                      `json:"exists"`
	Shared      bool                      `json:"shared"`
	Modes       []InstanceBackupScopeMode `json:"modes,omitempty"`
	DefaultMode string                    `json:"defaultMode"`
	Warnings    []string                  `json:"warnings,omitempty"`
}

type InstanceBackupScopeMode struct {
	Key        string `json:"key"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Selectable bool   `json:"selectable"`
	Warning    string `json:"warning,omitempty"`
}

type InstanceBackupModsPackage struct {
	Identifier string `json:"identifier"`
	// PackageID is package id ("github.com/owner/repo") and Identity
	// the identity the workspace recorded (<id>[#<variant>]); both are filled
	// in by the backend when the backup is created and are absent from older
	// backups.
	PackageID         string   `json:"packageId,omitempty"`
	Identity          string   `json:"identity,omitempty"`
	Version           string   `json:"version"`
	ExplicitInstalled bool     `json:"explicitInstalled"`
	Folders           []string `json:"folders"`
}

type InstanceBackupRequest struct {
	Scopes       []string                    `json:"scopes"`
	ScopeModes   map[string]string           `json:"scopeModes"`
	ModsPackages []InstanceBackupModsPackage `json:"modsPackages"`
}

type InstanceBackupInfo struct {
	Name      string                `json:"name"`
	BackupDir string                `json:"backupDir"`
	Scopes    []InstanceBackupScope `json:"scopes"`
	ErrorCode string                `json:"errorCode"`
}

type InstanceBackupResult struct {
	ArchivePath    string   `json:"archivePath"`
	BackupDir      string   `json:"backupDir"`
	IncludedScopes []string `json:"includedScopes"`
	ErrorCode      string   `json:"errorCode"`
}

type InstanceBackupArchiveScope struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Mode     string   `json:"mode"`
	Warnings []string `json:"warnings,omitempty"`
}

type InstanceBackupArchiveInfo struct {
	FormatVersion         int                          `json:"formatVersion"`
	Name                  string                       `json:"name"`
	ArchivePath           string                       `json:"archivePath"`
	ArchiveName           string                       `json:"archiveName"`
	GameVersion           string                       `json:"gameVersion"`
	Type                  string                       `json:"type"`
	EnableIsolation       bool                         `json:"enableIsolation"`
	CreatedAt             string                       `json:"createdAt"`
	IncludedScopes        []string                     `json:"includedScopes"`
	ScopeModes            map[string]string            `json:"scopeModes"`
	Scopes                []InstanceBackupArchiveScope `json:"scopes"`
	ModsPackages          []InstanceBackupModsPackage  `json:"modsPackages"`
	RawModFolders         []string                     `json:"rawModFolders"`
	BedrockWhitelistRoots []string                     `json:"bedrockWhitelistRoots"`
	ErrorCode             string                       `json:"errorCode"`
}

type InstanceBackupRestoreRequest struct {
	ArchivePath         string                            `json:"archivePath"`
	Scopes              []string                          `json:"scopes"`
	ConflictResolutions []InstanceBackupRestoreResolution `json:"conflictResolutions,omitempty"`
}

type InstanceBackupRestoreResolution struct {
	ConflictID string `json:"conflictId"`
	Choice     string `json:"choice"`
}

type InstanceBackupRestoreConflictDiffField struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	BackupValue  string `json:"backupValue"`
	CurrentValue string `json:"currentValue"`
}

type InstanceBackupRestoreConflict struct {
	ID             string                                   `json:"id"`
	ScopeKey       string                                   `json:"scopeKey"`
	ScopeLabel     string                                   `json:"scopeLabel"`
	Path           string                                   `json:"path"`
	SourceType     string                                   `json:"sourceType"`
	TargetType     string                                   `json:"targetType"`
	IdentityKind   string                                   `json:"identityKind"`
	IdentityKey    string                                   `json:"identityKey"`
	BackupPath     string                                   `json:"backupPath"`
	CurrentPath    string                                   `json:"currentPath"`
	BackupSummary  string                                   `json:"backupSummary"`
	CurrentSummary string                                   `json:"currentSummary"`
	DiffFields     []InstanceBackupRestoreConflictDiffField `json:"diffFields,omitempty"`
}

type InstanceBackupRestoreConflictInfo struct {
	ArchivePath    string                          `json:"archivePath"`
	IncludedScopes []string                        `json:"includedScopes"`
	Conflicts      []InstanceBackupRestoreConflict `json:"conflicts"`
	ErrorCode      string                          `json:"errorCode"`
}

type InstanceBackupRestoreScopeResult struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Mode      string   `json:"mode"`
	Status    string   `json:"status"`
	ErrorCode string   `json:"errorCode"`
	Warnings  []string `json:"warnings,omitempty"`
	Details   []string `json:"details,omitempty"`
}

type InstanceBackupRestoreResult struct {
	ArchivePath    string                             `json:"archivePath"`
	Status         string                             `json:"status"`
	IncludedScopes []string                           `json:"includedScopes"`
	ScopeResults   []InstanceBackupRestoreScopeResult `json:"scopeResults"`
	ErrorCode      string                             `json:"errorCode"`
}

type InstanceBackupRestoreProgress struct {
	Phase       string `json:"phase"`
	CurrentStep int    `json:"currentStep"`
	TotalSteps  int    `json:"totalSteps"`
	ScopeKey    string `json:"scopeKey,omitempty"`
	ScopeLabel  string `json:"scopeLabel,omitempty"`
	Ts          int64  `json:"ts"`
	// Sub-progress inside the current step, measured from counted work only:
	// bytes extracted while "extracting", files copied while restoring a
	// scope, explicit packages reinstalled for the mods scope. SubTotal is
	// omitted when the step has no measured sub-progress; an omitted
	// SubCurrent next to a SubTotal means 0. SubUnit is "bytes", "files" or
	// "packages". SubLabel names the item being worked on and may be empty.
	// SubID identifies the bar: one step can run several bars in turn (the
	// mods scope runs "mods:files", "mods:packages", then "mods:verify"), so
	// a change of SubID starts a new bar rather than moving the old one back.
	SubID      string `json:"subId,omitempty"`
	SubCurrent int64  `json:"subCurrent,omitempty"`
	SubTotal   int64  `json:"subTotal,omitempty"`
	SubUnit    string `json:"subUnit,omitempty"`
	SubLabel   string `json:"subLabel,omitempty"`
}

// InstanceBackupCreateProgress reports BackupInstance progress. TotalFiles and
// TotalBytes come from a pre-scan of exactly the files the archive will hold
// (the backup manifest is not counted); Files and Bytes count file contents
// actually written. Phase is "scanning", "writing" or "done". A failed backup
// emits nothing after the failure: callers learn about it from the result.
type InstanceBackupCreateProgress struct {
	Phase       string `json:"phase"`
	Files       int    `json:"files"`
	TotalFiles  int    `json:"totalFiles"`
	Bytes       int64  `json:"bytes"`
	TotalBytes  int64  `json:"totalBytes"`
	CurrentFile string `json:"currentFile,omitempty"`
	Ts          int64  `json:"ts"`
}

type PackInfo struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	Version          string `json:"version"`
	MinEngineVersion string `json:"minEngineVersion"`
	IconDataUrl      string `json:"iconDataUrl"`
	Path             string `json:"path"`
}

type PackListEntry struct {
	PackInfo
	ModTime int64 `json:"modTime"` // Pack directory modification time in Unix seconds.
}

type LevelDatField struct {
	Name        string   `json:"name"`
	Tag         string   `json:"tag"`
	ValueString string   `json:"valueString"`
	ValueJSON   string   `json:"valueJSON"`
	IsBoolLike  bool     `json:"isBoolLike"`
	InData      bool     `json:"inData"`
	Path        []string `json:"path,omitempty"`
}

type ProcessInfo struct {
	Pid         int    `json:"pid"`
	ExePath     string `json:"exePath"`
	IsLauncher  bool   `json:"isLauncher"`
	VersionName string `json:"versionName"`
}

type ExtractProgress struct {
	Dir           string `json:"dir"`
	Files         int64  `json:"files"`
	Bytes         int64  `json:"bytes"`
	TotalBytes    int64  `json:"totalBytes"`
	GlobalCurrent int64  `json:"global_current"`
	GlobalTotal   int64  `json:"global_total"`
	CurrentFile   string `json:"currentFile"`
	Ts            int64  `json:"ts"`
}

type Server struct {
	Index     string `json:"index"`
	Name      string `json:"name"`
	IP        string `json:"ip"`
	Port      string `json:"port"`
	Timestamp int64  `json:"timestamp"`
}

type FilesDroppedEvent struct {
	Files  []string `json:"files"`
	Target string   `json:"target"`
}

type PackageInstallState struct {
	Identifier        string `json:"identifier"`
	PackageRef        string `json:"packageRef"`
	Installed         bool   `json:"installed"`
	ExplicitInstalled bool   `json:"explicitInstalled"`
	InstalledVersion  string `json:"installedVersion"`
	Error             string `json:"error"`
	// Folders are the mod folders the workspace records as the package's
	// files ("mods/<folder>/..."); empty when it records none.
	Folders []string `json:"folders,omitempty"`
	// Name is the name the package file gives the package; "" for none.
	Name string `json:"name,omitempty"`
	// Logo, Description and Tags are the info.logo (an https URL),
	// info.description and info.tags of the package file; empty for none.
	Logo        string   `json:"logo,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	// Content is the Bedrock content the package installed (the folders
	// of its packs, the worlds of its .mcworld files) as absolute paths.
	Content []PackageContentDir `json:"content,omitempty"`
}

// PackageContentDir is a folder of Bedrock content of a package.
type PackageContentDir struct {
	// Kind is "behavior", "resource" or "skin" for a pack, "world" for a
	// world.
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// ResourceMeta is how a resource market (the mod catalogue or CurseForge)
// describes a package. ID is the package id it was asked for; Source is
// "catalog" or "curseforge".
type ResourceMeta struct {
	ID        string   `json:"id"`
	Source    string   `json:"source"`
	Name      string   `json:"name"`
	Summary   string   `json:"summary"`
	Author    string   `json:"author"`
	AuthorURL string   `json:"authorUrl"`
	Logo      string   `json:"logo"`
	Tags      []string `json:"tags"`
	Stars     float64  `json:"stars"`
	Downloads int64    `json:"downloads"`
	// Heat is the catalogue's popularity value (0 for CurseForge).
	Heat       int64  `json:"heat"`
	Updated    string `json:"updated"`
	Created    string `json:"created"`
	License    string `json:"license"`
	ProjectURL string `json:"projectUrl"`
	SourceURL  string `json:"sourceUrl"`
	IssuesURL  string `json:"issuesUrl"`
	WebsiteURL string `json:"websiteUrl"`
	FetchedAt  string `json:"fetchedAt"`
}

type PackageInstallStateEntry struct {
	IdentifierKey string              `json:"identifierKey"`
	State         PackageInstallState `json:"state"`
}

// ImportKind is what a file or directory picked for import is.
type ImportKind string

const (
	ImportKindLeviMC      ImportKind = "levimc"
	ImportKindMod         ImportKind = "mod"
	ImportKindDll         ImportKind = "dll"
	ImportKindWorld       ImportKind = "world"
	ImportKindPack        ImportKind = "pack"
	ImportKindAddon       ImportKind = "addon"
	ImportKindUnsupported ImportKind = "unsupported"
)

// ImportItem is a file or directory picked for import and what it was
// recognised as. Skin is set when it holds a skin pack, which may need a
// player; Err is the error code of an item known not to import.
type ImportItem struct {
	Path string     `json:"path"`
	Name string     `json:"name"`
	Kind ImportKind `json:"kind"`
	Skin bool       `json:"skin"`
	// Modpack is, for a LeviMC package, whether its client entry is that of
	// a modpack ("@modpack"), which an import sets up a new instance for.
	Modpack bool   `json:"modpack,omitempty"`
	Err     string `json:"err,omitempty"`
}

// ModpackImportInfo is what importing a modpack as a new instance needs
// (ImportService.PrepareModpackImport).
type ModpackImportInfo struct {
	Path        string `json:"path"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	// Modpack is whether the package is a modpack; LeviLaminaRange is its
	// range of LeviLamina and GameRange the range of its game dependency, on
	// the client game (pkgmodel.MinecraftID), "" for none. A modpack has at
	// least one of them; a .mcmodpack has a game dependency.
	Modpack         bool   `json:"modpack"`
	LeviLaminaRange string `json:"leviLaminaRange,omitempty"`
	GameRange       string `json:"gameRange,omitempty"`
	// GameVersion and LeviLamina are what a new instance gets (the
	// LeviLamina version database and the release GDK builds decide);
	// LeviLamina is "" for a modpack that does not depend on it, whose new
	// instance gets no LeviLamina.
	GameVersion string `json:"gameVersion,omitempty"`
	LeviLamina  string `json:"leviLamina,omitempty"`
	// InstallerPath is a downloaded installer of GameVersion, "" when there
	// is none; DownloadURLs and MD5 then download one.
	InstallerPath string   `json:"installerPath,omitempty"`
	DownloadURLs  []string `json:"downloadUrls,omitempty"`
	MD5           string   `json:"md5,omitempty"`
	ErrorCode     string   `json:"errorCode,omitempty"`
}

// ModpackItem is one exportable item of an instance modpack.
type ModpackItem struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Detail   *string  `json:"detail,omitempty"`
	Size     int64    `json:"size"`
	Files    []string `json:"files"`
	Required bool     `json:"required"`
	Owner    *string  `json:"owner,omitempty"`
}

// ModpackMeta holds metadata written into an exported modpack's lip.toml.
type ModpackMeta struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ModpackExportPlan is what exporting an instance as a modpack shares
// (mcservice.PlanModpackExport).
type ModpackExportPlan struct {
	Name        string        `json:"name"`
	GameVersion string        `json:"gameVersion"`
	Items       []ModpackItem `json:"items"`
	// Game is the version of the game dependency of the modpack: GameVersion
	// as a SemVer version a.b.c. Every export is a modpack of its game.
	Game string `json:"game"`
	// LeviLamina is the version of LeviLamina the modpack depends on, ""
	// when the instance has none.
	LeviLamina string `json:"leviLamina,omitempty"`
	// SetupGameVersion is the game version an import sets up for the game
	// and the LeviLamina version, "" when unknown or without LeviLamina; it
	// may differ from GameVersion.
	SetupGameVersion string `json:"setupGameVersion,omitempty"`
	// Player is the player whose worlds are listed; Players are all of them.
	Player    string   `json:"player"`
	Players   []string `json:"players"`
	ErrorCode string   `json:"errorCode,omitempty"`
}

// ModpackExportRequest says what ExportModpack writes and where.
type ModpackExportRequest struct {
	Meta    ModpackMeta `json:"meta"`
	Player  string      `json:"player"`
	Exclude []string    `json:"exclude"`
	Output  string      `json:"output"`
}

// ModpackExportResult is the outcome of ExportModpack.
type ModpackExportResult struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	ErrorCode string `json:"errorCode,omitempty"`
}

// ModpackExportProgress is the payload of the modpack.export.progress
// event.
type ModpackExportProgress struct {
	Name  string `json:"name"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// GameOption is one "key:value" line of a player's options.txt.
type GameOption struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// PlayerOptions is the options.txt of a player of an instance.
type PlayerOptions struct {
	Path      string       `json:"path"`
	Options   []GameOption `json:"options"`
	ErrorCode string       `json:"errorCode"`
}
