package pkgmgr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/httpx"
	"github.com/liteldev/LeviLauncher/internal/liphost"
)

const defaultTaskTimeout = 5 * time.Minute

// packageEngine is the subset of *lip.Lip the adapter uses.
type packageEngine interface {
	Install(ctx context.Context, workspace string, requests []string, options lip.OperationOptions) error
	Update(ctx context.Context, workspace string, requests []string, options lip.OperationOptions) error
	Uninstall(ctx context.Context, workspace string, requests []string, options lip.OperationOptions) error
	Plan(ctx context.Context, workspace string, requests []string, update bool) ([]lip.PlannedPackage, error)
	Packages(ctx context.Context, workspace string) ([]lip.InstalledPackage, error)
	ReadLocal(ctx context.Context, path string) (*lip.LocalPackage, error)
	Store(ctx context.Context, workspace string, pkg *lip.LocalPackage) (string, error)
	ReleaseLocalOwner(ctx context.Context, workspace, pathPrefix string) (bool, error)
	CacheClean(ctx context.Context) error
}

var _ packageEngine = (*lip.Lip)(nil)

// BedrockLayoutFor is where the Bedrock content of packages of an instance
// (an absolute workspace directory) goes: the instance's packs and worlds, the
// worlds of the player when not "" (WithPlayer). nil leaves the default
// layout; mcservice sets it.
var BedrockLayoutFor func(workDir, player string) *BedrockLayout

type playerKey struct{}

// WithPlayer is a context whose package operations put the worlds of "mcworld"
// assets into the worlds of the player (a folder under the Users folder of the
// game data), instead of the player the layout picks.
func WithPlayer(ctx context.Context, player string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, playerKey{}, strings.TrimSpace(player))
}

// playerOf is the player of WithPlayer, or "".
func playerOf(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	p, _ := ctx.Value(playerKey{}).(string)
	return p
}

// engineTransport carries the engine's git requests and downloads. Its
// transport follows the Windows system proxy and waits for PAC/WPAD resolution
// instead of falling back to a direct connection.
var engineTransport http.RoundTripper = httpx.NewBlockingProxyTransport()

// openSDK creates the lip SDK for one operation on workDir ("" for one that
// needs no workspace), with the launcher's settings as they are now.
func openSDK(ctx context.Context, workDir string, r lip.Reporter) (*lip.Lip, error) {
	var layout *BedrockLayout
	if BedrockLayoutFor != nil && workDir != "" {
		layout = BedrockLayoutFor(workDir, playerOf(ctx))
	}
	env := liphost.NewEnvironment(liphost.PackageCacheDir(), engineTransport)
	apiKey := ""
	if k := optCurseForgeAPIKey(); k != nil {
		apiKey = *k
	}
	return lip.New(lip.Host{
		Environment: env,
		Profile:     clientProfile(HostPlatform()),
		Config: lip.Config{
			GithubProxy:   EffectiveGithubProxy(),
			IgnoreScripts: !config.GetRunHooks(),
		},
		GameProvider:   launcherGameProvider{workDir: workDir},
		CommandRunner:  hostCommandRunner(),
		Reporter:       r,
		Confirmer:      confirmerFor(ctx),
		AssetHandler:   newClientAssetHandler(layout),
		SourceProvider: newClientSourceProvider(apiKey, env),
	})
}

// clientProfile is the environment of the instances of platform.
func clientProfile(platform string) lip.Profile {
	return lip.Profile{
		Side:               "client",
		Platform:           platform,
		LegacyRoleVariants: true,
		ProtectedDirs:      []string{modsDirName},
	}
}

// newEngine creates the SDK for an absolute workspace directory (empty for
// directory-independent calls such as CacheClean); replaced in tests.
var newEngine = func(ctx context.Context, workDir string, r lip.Reporter) (packageEngine, error) {
	return openSDK(ctx, workDir, r)
}

// dirLocks serializes writing operations per workspace so the workspace
// (.lip/state.json) has one writer at a time.
var dirLocks sync.Map // lock key -> chan struct{} (capacity 1)

// cacheLock lets package operations share the download cache while CacheClean
// waits for them and removes it exclusively.
var cacheLock ctxRWLock

type ctxRWLock struct {
	mu             sync.Mutex
	readers        int
	writer         bool
	writersWaiting int
	changed        chan struct{}
}

func (l *ctxRWLock) waitCh() chan struct{} {
	if l.changed == nil {
		l.changed = make(chan struct{})
	}
	return l.changed
}

func (l *ctxRWLock) notify() {
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
}

func (l *ctxRWLock) RLock(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	for l.writer || l.writersWaiting > 0 {
		ch := l.waitCh()
		l.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
		l.mu.Lock()
	}
	l.readers++
	l.mu.Unlock()
	return nil
}

func (l *ctxRWLock) RUnlock() {
	l.mu.Lock()
	l.readers--
	if l.readers == 0 {
		l.notify()
	}
	l.mu.Unlock()
}

func (l *ctxRWLock) Lock(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	l.writersWaiting++
	for l.writer || l.readers > 0 {
		ch := l.waitCh()
		l.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			l.mu.Lock()
			l.writersWaiting--
			l.notify()
			l.mu.Unlock()
			return ctx.Err()
		}
		l.mu.Lock()
	}
	l.writersWaiting--
	l.writer = true
	l.mu.Unlock()
	return nil
}

func (l *ctxRWLock) Unlock() {
	l.mu.Lock()
	l.writer = false
	l.notify()
	l.mu.Unlock()
}

func dirLockKey(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if runtime.GOOS == "windows" {
		return strings.ToLower(dir)
	}
	return dir
}

func lockDir(ctx context.Context, dir string) (func(), error) {
	value, _ := dirLocks.LoadOrStore(dirLockKey(dir), make(chan struct{}, 1))
	sem := value.(chan struct{})
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func normalizeCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.WithTimeout(context.Background(), defaultTaskTimeout)
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultTaskTimeout)
}

func resolveWorkDir(workDir string) (string, error) {
	if strings.TrimSpace(workDir) == "" {
		return "", fmt.Errorf("empty work directory")
	}
	abs, err := filepath.Abs(filepath.Clean(strings.TrimSpace(workDir)))
	if err != nil {
		return "", fmt.Errorf("resolve work directory: %w", err)
	}
	return abs, nil
}

// callEngine builds an engine and runs fn, turning panics raised on the
// calling goroutine into errors.
func callEngine(ctx context.Context, workDir string, r lip.Reporter, usesCache bool, fn func(ctx context.Context, e packageEngine, dir string) error) (err error) {
	if usesCache {
		if err := cacheLock.RLock(ctx); err != nil {
			return err
		}
		defer cacheLock.RUnlock()
	}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("package engine panic: %v", p)
		}
	}()
	eng, err := newEngine(ctx, workDir, r)
	if err != nil {
		return err
	}
	return fn(ctx, eng, workDir)
}

type updateSessionKey struct{}

func WithUpdateSession(ctx context.Context, sessionID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, updateSessionKey{}, sessionID)
}

// runPackageTask runs one operation on workDir.
func runPackageTask(ctx context.Context, method string, workDir string, packages []string, track, exclusive bool, fn func(ctx context.Context, e packageEngine, dir string) error) error {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return err
	}
	ctx, cancel := normalizeCtx(ctx)
	ctx, taskCancel := context.WithCancel(ctx)
	defer cancel()
	defer taskCancel()

	var meta packageTaskMeta
	var tracker *taskReporter
	var reporter lip.Reporter = logReporter{}
	if track {
		meta = newTaskMeta(method, dir, packages)
		if id, _ := ctx.Value(updateSessionKey{}).(string); id != "" {
			meta.TaskID = id + "/" + meta.TaskID
		}
		registerTaskCancel(meta.TaskID, taskCancel)
		defer unregisterTaskCancel(meta.TaskID)
		tracker = newTaskReporter(meta)
		reporter = tracker
		emitTaskStarted(meta)
	}

	err = func() error {
		if exclusive {
			// Without config.json it is not known whether hook commands may run.
			if _, err := config.Load(); err != nil {
				return err
			}
			unlock, err := lockDir(ctx, dir)
			if err != nil {
				return err
			}
			defer unlock()
		}
		migrated, err := migrateWorkspaceState(dir)
		if err != nil {
			return err
		}
		if migrated {
			message := "Converted the state file of this instance from the keys of the package manager before v0.40" +
				" (\"platform\" and \"runtime\") to \"side\" and \"platform\"."
			reporter.Info(message)
		}
		if exclusive {
			adoptLocked(ctx, dir, reporter)
		}
		return callEngine(ctx, dir, reporter, exclusive, fn)
	}()

	if track {
		finishTask(meta, tracker, err)
	}
	return err
}

func finishTask(meta packageTaskMeta, r *taskReporter, err error) {
	r.close()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			emitTaskFinished(meta, false, "ERR_PKG_TASK_CANCELLED")
			return
		}
		emitTaskFinished(meta, false, formatEngineError(err))
	} else {
		emitTaskFinished(meta, true, "")
	}
}

// CacheClean clears the package download cache once running package operations
// have finished.
func CacheClean(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, taskCancel := context.WithCancel(ctx)
	defer taskCancel()
	meta := newTaskMeta("CacheClean", "", nil)
	registerTaskCancel(meta.TaskID, taskCancel)
	defer unregisterTaskCancel(meta.TaskID)
	tracker := newTaskReporter(meta)
	emitTaskStarted(meta)
	err := func() error {
		if err := cacheLock.Lock(ctx); err != nil {
			return err
		}
		defer cacheLock.Unlock()
		return callEngine(ctx, "", tracker, false, func(ctx context.Context, e packageEngine, _ string) error {
			return e.CacheClean(ctx)
		})
	}()
	if err != nil && !errors.Is(err, context.Canceled) {
		err = fmt.Errorf("ERR_PKG_CACHE_CLEAN_FAILED: %w", err)
	}
	finishTask(meta, tracker, err)
	return err
}

// InstallPackages installs packages ("<id>[#<variant>][@<version>]") into
// workDir.
func InstallPackages(ctx context.Context, workDir string, packages []string) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Install", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine, dir string) error {
		return e.Install(ctx, dir, pkgs, lip.OperationOptions{IgnoreScripts: hookPolicyOf(ctx).NoHooks})
	})
}

// UpdatePackages updates packages in workDir.
func UpdatePackages(ctx context.Context, workDir string, packages []string) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Update", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine, dir string) error {
		return e.Update(ctx, dir, pkgs, lip.OperationOptions{IgnoreScripts: hookPolicyOf(ctx).NoHooks})
	})
}

// UninstallPackages uninstalls packages (identities or sources) from workDir.
func UninstallPackages(ctx context.Context, workDir string, packages []string, noDependencies bool) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Uninstall", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine, dir string) error {
		return e.Uninstall(ctx, dir, pkgs, lip.OperationOptions{IgnoreScripts: hookPolicyOf(ctx).NoHooks, NoDependencies: noDependencies})
	})
}

// ReadLocalPackage reads a local content path as a *lip.LocalPackage via
// Lip.ReadLocal (delegated to LeviLauncher's SourceProvider).
func ReadLocalPackage(ctx context.Context, workDir, path string) (*lip.LocalPackage, error) {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := normalizeCtx(ctx)
	defer cancel()
	eng, err := newEngine(ctx, dir, logReporter{})
	if err != nil {
		return nil, err
	}
	return eng.ReadLocal(ctx, path)
}

// StoreLocalPackage stores a LocalPackage read by ReadLocalPackage in
// <workDir>/.lip/local/<sha256> and returns its absolute path.
func StoreLocalPackage(ctx context.Context, workDir string, pkg *lip.LocalPackage) (string, error) {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return "", err
	}
	ctx, cancel := normalizeCtx(ctx)
	defer cancel()
	eng, err := newEngine(ctx, dir, logReporter{})
	if err != nil {
		return "", err
	}
	return eng.Store(ctx, dir, pkg)
}

// ReleaseLocalOwner drops the state record of a droppable locally-sourced
// package owning files under pathPrefix (e.g. "mods/<folder>/") without
// touching workspace files.
func ReleaseLocalOwner(ctx context.Context, workDir, pathPrefix string) (bool, error) {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return false, err
	}
	ctx, cancel := normalizeCtx(ctx)
	defer cancel()
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return false, err
	}
	defer unlock()
	eng, err := newEngine(ctx, dir, logReporter{})
	if err != nil {
		return false, err
	}
	return eng.ReleaseLocalOwner(ctx, dir, pathPrefix)
}

// PackageInstallState describes the installed package of a workspace with one
// package id.
type PackageInstallState struct {
	Identity          string
	ID                string
	Variant           string
	Installed         bool
	ExplicitInstalled bool
	InstalledVersion  string
	Folders           []string
	Name              string
	Logo              string
	Description       string
	Tags              []string
	Content           []ContentDir
}

// ContentDir is a folder of Bedrock content of a package.
type ContentDir struct {
	Kind string
	Path string
}

// PackageSpec is a package argument "<id>[#<variant>][@<version>]" or an entry
// of List ("<identity>@<version>").
type PackageSpec struct {
	ID      string
	Variant string
	Version string
}

// Identity is the identity of s: its id, followed by "#" and the variant when
// there is one.
func (s PackageSpec) Identity() string {
	return lip.Identity(s.ID, s.Variant)
}

// ParsePackageSpec parses "<id>[#<variant>][@<version>]" as the SDK parses a
// remote repository source.
func ParsePackageSpec(raw string) (PackageSpec, bool) {
	spec := strings.TrimSpace(raw)
	if spec == "" {
		return PackageSpec{}, false
	}
	if parsed, ok := lip.ParseSpec(spec); ok {
		out := PackageSpec{ID: parsed.ID, Variant: parsed.Variant}
		if parsed.Version != nil {
			out.Version = *parsed.Version
		}
		return out, true
	}
	// List entries may contain arbitrary refs or legacy variants; split leniently.
	head, version := spec, ""
	if at := strings.IndexByte(spec, '@'); at >= 0 {
		head, version = spec[:at], strings.TrimSpace(spec[at+1:])
	}
	id, variant := head, ""
	if hash := strings.IndexByte(head, '#'); hash >= 0 {
		id, variant = head[:hash], strings.TrimSpace(head[hash+1:])
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return PackageSpec{}, false
	}
	return PackageSpec{ID: id, Variant: variant, Version: version}, true
}

// PackageKey is the key of a package id in ListPackageStates: the id folded
// ASCII case-insensitively, as the engine compares package ids.
func PackageKey(id string) string {
	return lip.PackageKey(strings.TrimSpace(id))
}

func optString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func buildPackageInstallStateIndex(packages []lip.InstalledPackage) map[string]PackageInstallState {
	return buildPackageInstallStateIndexIn("", nil, packages)
}

func buildPackageInstallStateIndexIn(workDir string, layout *BedrockLayout,
	packages []lip.InstalledPackage) map[string]PackageInstallState {
	states := make(map[string]PackageInstallState)
	filesByKey := make(map[string][]string)
	worldsByKey := make(map[string][]string)
	merge := func(explicit bool) {
		for _, p := range packages {
			if p.Explicit != explicit {
				continue
			}
			key := PackageKey(p.ID)
			filesByKey[key] = append(filesByKey[key], p.Files...)
			worldsByKey[key] = append(worldsByKey[key], ReadWorldsFromAssetData(p.AssetData)...)
			if _, exists := states[key]; exists {
				continue
			}
			states[key] = PackageInstallState{
				Identity:          p.Identity,
				ID:                p.ID,
				Variant:           p.Variant,
				Installed:         true,
				ExplicitInstalled: p.Explicit,
				InstalledVersion:  p.Version,
				Name:              optString(p.Name),
				Logo:              optString(p.Logo),
				Description:       optString(p.Description),
				Tags:              append([]string(nil), p.Tags...),
			}
		}
	}
	merge(true)
	merge(false)
	for key, state := range states {
		state.Folders = modFolders(filesByKey[key])
		if workDir != "" && layout != nil {
			state.Content = contentDirs(workDir, layout, filesByKey[key], worldsByKey[key])
		}
		states[key] = state
	}
	return states
}

func modFolders(files []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, file := range files {
		folder, ok := modFolderOf(file)
		if !ok || strings.Count(strings.Trim(strings.ReplaceAll(file, `\`, "/"), "/ "), "/") != 2 {
			continue
		}
		key := strings.ToLower(folder)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, folder)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

func contentDirs(workDir string, layout *BedrockLayout, files, worlds []string) []ContentDir {
	roots := []struct{ kind, dir string }{
		{"behavior", layout.BehaviorPacks}, {"resource", layout.ResourcePacks}, {"skin", layout.SkinPacks},
	}
	seen := make(map[string]bool)
	var out []ContentDir
	add := func(kind, rel string) {
		key := kind + "\x00" + strings.ToLower(rel)
		if seen[key] {
			return
		}
		seen[key] = true
		p := filepath.FromSlash(rel)
		if !filepath.IsAbs(p) {
			p = filepath.Join(workDir, p)
		}
		out = append(out, ContentDir{Kind: kind, Path: filepath.Clean(p)})
	}
	for _, file := range files {
		f := strings.ReplaceAll(strings.TrimSpace(file), `\`, "/")
		for _, root := range roots {
			prefix := strings.TrimSuffix(root.dir, "/") + "/"
			if root.dir == "" || len(f) <= len(prefix) || !strings.EqualFold(f[:len(prefix)], prefix) {
				continue
			}
			if pack, _, ok := strings.Cut(f[len(prefix):], "/"); ok && pack != "" {
				add(root.kind, f[:len(prefix)]+pack)
			}
		}
	}
	for _, world := range worlds {
		if w := strings.TrimSuffix(strings.ReplaceAll(strings.TrimSpace(world), `\`, "/"), "/"); w != "" {
			add("world", w)
		}
	}
	return out
}

func modFolderOf(file string) (string, bool) {
	f := strings.ReplaceAll(strings.TrimSpace(file), `\`, "/")
	parts := strings.Split(f, "/")
	if len(parts) < 3 || !strings.EqualFold(parts[0], "mods") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

// ListPackageStates returns the installed packages of workDir keyed by package
// id (PackageKey), with the mod folders their files record.
func ListPackageStates(ctx context.Context, workDir string) (map[string]PackageInstallState, error) {
	AdoptContentOnce(ctx, workDir)
	var packages []lip.InstalledPackage
	err := runPackageTask(ctx, "List", workDir, nil, false, false, func(ctx context.Context, e packageEngine, dir string) error {
		var err error
		packages, err = e.Packages(ctx, dir)
		return err
	})
	if err != nil {
		return nil, err
	}
	var layout *BedrockLayout
	if BedrockLayoutFor != nil {
		layout = BedrockLayoutFor(workDir, "")
	}
	return buildPackageInstallStateIndexIn(workDir, layout, packages), nil
}

// GetPackageInstallState returns the state of the package with the id of
// packageRef in workDir; zero when no variant of it is installed.
func GetPackageInstallState(ctx context.Context, workDir string, packageRef string) (PackageInstallState, error) {
	spec, ok := ParsePackageSpec(packageRef)
	if !ok {
		return PackageInstallState{}, nil
	}
	states, err := ListPackageStates(ctx, workDir)
	if err != nil {
		return PackageInstallState{}, err
	}
	return states[PackageKey(spec.ID)], nil
}

// IsPackageExplicitlyInstalled reports whether a package with the id of
// packageRef is installed explicitly in workDir.
func IsPackageExplicitlyInstalled(ctx context.Context, workDir string, packageRef string) (bool, error) {
	state, err := GetPackageInstallState(ctx, workDir, packageRef)
	if err != nil {
		return false, err
	}
	return state.ExplicitInstalled, nil
}

func isAlreadyExplicitlyInstalled(err error) bool {
	return lip.CodeOf(err) == lip.CodeAlreadyInstalled
}

// IsAlreadyExplicitlyInstalled reports whether err is the engine's refusal to
// install a package that is already explicitly installed.
func IsAlreadyExplicitlyInstalled(err error) bool {
	return isAlreadyExplicitlyInstalled(err)
}

func IsClientVariantNotInPackageToml(err error) bool {
	return lip.CodeOf(err) == lip.CodeClientVariantInTOML
}

func IsClientVariantNotInToothJSON(err error) bool {
	return lip.CodeOf(err) == lip.CodeClientVariantInTooth
}

func IsClientBuildInRoleVariant(err error) bool {
	return lip.CodeOf(err) == lip.CodeClientBuildInRole
}

func IsRoleBuildClash(err error) bool {
	return lip.CodeOf(err) == lip.CodeRoleBuildClash
}

// PlannedPackage is a package an install or update would leave installed
// (PlanPackages).
type PlannedPackage struct {
	Identity, ID, Variant, Version string
	Action                         string
	FromToothJSON                  bool
}

// PlanPackages runs an install (or, with update, an update) of packages in
// workDir as a dry run and returns the planned package changes.
func PlanPackages(ctx context.Context, workDir string, update bool, packages []string) ([]PlannedPackage, error) {
	pkgs := normalizePackages(packages)
	var out []PlannedPackage
	err := runPackageTask(ctx, "Plan", workDir, pkgs, false, true, func(ctx context.Context, e packageEngine, dir string) error {
		planned, err := e.Plan(ctx, dir, pkgs, update)
		for _, pp := range planned {
			id, variant, _ := strings.Cut(pp.Identity, "#")
			out = append(out, PlannedPackage{
				Identity:      pp.Identity,
				ID:            id,
				Variant:       variant,
				Version:       pp.Version,
				Action:        pp.Action,
				FromToothJSON: pp.FromToothJSON,
			})
		}
		return err
	})
	return out, err
}

// IsNoPackageFound reports whether err is the engine's failure to find a
// package that can be installed in the workspace for a package argument.
func IsNoPackageFound(err error) bool {
	switch lip.CodeOf(err) {
	case lip.CodeUnresolved, lip.CodeClientVariantInTOML, lip.CodeClientVariantInTooth:
		return true
	}
	return false
}

func formatEngineError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ErrorMessage is the full message of an error of a package operation.
func ErrorMessage(err error) string {
	return formatEngineError(err)
}
