package pkgmgr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/liteldev/LeviLauncher/internal/httpx"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/httpclient"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/ref"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/report"
)

const defaultTaskTimeout = 5 * time.Minute

// packageEngine is the subset of *engine.Engine the adapter uses.
type packageEngine interface {
	Install(ctx context.Context, packages []string, dryRun, ignoreScripts, noDependencies bool) error
	Update(ctx context.Context, packages []string, dryRun, ignoreScripts bool) error
	Uninstall(ctx context.Context, packages []string, dryRun, ignoreScripts, noDependencies bool) error
	Packages(ctx context.Context) ([]engine.InstalledPackage, error)
	CacheClean(ctx context.Context) error
}

var _ packageEngine = (*engine.Engine)(nil)

// BedrockLayoutFor is where the Bedrock content of packages of an
// instance (an absolute workspace directory) goes: the instance's packs
// and worlds, the worlds of the player when not "" (WithPlayer). nil leaves
// the engine's server layout; mcservice sets it.
var BedrockLayoutFor func(workDir, player string) *install.BedrockLayout

type playerKey struct{}

// WithPlayer is a context whose package operations put the worlds of
// "mcworld" assets into the worlds of the player (a folder under the Users
// folder of the game data), instead of the player the layout picks.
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

// newEngine builds the engine for an absolute workspace directory (empty
// for directory-independent calls such as CacheClean); replaced in tests.
// It turns on the engine's temporary compatibility layer for tooth.json
// dependencies on "X#client" (internal/pkgcore/engine/compat_legacy_variants.go).
var newEngine = func(ctx context.Context, workDir string, r report.Reporter) packageEngine {
	options := engine.Options{GithubProxy: EffectiveGithubProxy(), HTTPClient: engineHTTPClient, LegacyRoleVariants: true}
	if BedrockLayoutFor != nil && workDir != "" {
		options.BedrockLayout = BedrockLayoutFor(workDir, playerOf(ctx))
	}
	if GameVersionFor != nil && workDir != "" {
		options.GameVersion = GameVersionFor(workDir)
	}
	if read := readCurseForge(); read != nil {
		options.ReadCurseForge = read
	}
	options.ConfirmHooks = confirmHooksFor(ctx)
	configureHostEngine(&options)
	return engine.New(workDir, options, r)
}

// engineHTTPClient carries the engine's git requests and downloads. Its
// transport follows the Windows system proxy and
// waits for PAC/WPAD resolution instead of
// falling back to a direct connection. It has no overall timeout (downloads
// use an idle timeout, git requests their own contexts) and, like Flurl,
// refuses https -> http redirects.
var engineHTTPClient = &http.Client{
	Transport:     httpx.NewBlockingProxyTransport(),
	CheckRedirect: httpclient.CheckRedirect,
}

// dirLocks serializes writing operations per workspace so the workspace
// (.lip/state.json) has one writer at a time. List does not take it:
// a List during an install reads the last saved state file, which the
// engine replaces atomically.
var dirLocks sync.Map // lock key -> chan struct{} (capacity 1)

// cacheLock lets package operations share the download cache while
// CacheClean waits for them and removes it exclusively. List does not take
// it: it never touches the cache.
var cacheLock ctxRWLock

// ctxRWLock is a writer-preferring read/write lock whose waits honour a
// context. Like sync.RWMutex, a waiting writer holds back new readers so
// CacheClean is not starved by back-to-back installs.
type ctxRWLock struct {
	mu             sync.Mutex
	readers        int
	writer         bool
	writersWaiting int
	changed        chan struct{} // closed and dropped on every state change
}

// waitCh returns the channel closed on the next state change; l.mu is held.
func (l *ctxRWLock) waitCh() chan struct{} {
	if l.changed == nil {
		l.changed = make(chan struct{})
	}
	return l.changed
}

// notify wakes all waiters; l.mu is held.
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
			// Readers held back by this writer may proceed now.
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
	// Resolve junctions/symlinks so aliases of one instance share a lock.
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
// calling goroutine into errors. With usesCache, it holds cacheLock (shared)
// for the call.
func callEngine(ctx context.Context, workDir string, r report.Reporter, usesCache bool, fn func(context.Context, packageEngine) error) (err error) {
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
	eng := newEngine(ctx, workDir, r)
	if c, ok := eng.(io.Closer); ok {
		defer c.Close()
	}
	return fn(ctx, eng)
}

// runPackageTask runs one operation on workDir. With track, it emits
// package_task_started, forwards reports as package_task_log/package_task_progress and
// ends with package_task_finished. With exclusive (a writing operation), it
// holds workDir's lock and a shared cacheLock for the whole operation.
func runPackageTask(ctx context.Context, method string, workDir string, packages []string, track, exclusive bool, fn func(context.Context, packageEngine) error) error {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return err
	}
	ctx, cancel := normalizeCtx(ctx)
	defer cancel()

	var meta packageTaskMeta
	var tracker *taskReporter
	var reporter report.Reporter = logReporter{}
	if track {
		meta = newTaskMeta(method, dir, packages)
		tracker = newTaskReporter(meta)
		reporter = tracker
		emitTaskStarted(meta)
	}

	err = func() error {
		if exclusive {
			unlock, err := lockDir(ctx, dir)
			if err != nil {
				return err
			}
			defer unlock()
		}
		// An installation written by an earlier launcher version, which used
		// older state file key names, is converted before the engine reads it.
		migrated, err := migrateWorkspaceState(dir)
		if err != nil {
			return err
		}
		if migrated {
			message := "Converted the state file of this instance from the keys of the package manager before v0.40" +
				" (\"platform\" and \"runtime\") to \"side\" and \"platform\"."
			if tracker != nil {
				tracker.Info(message)
			} else {
				log.Printf("pkg info: %s", message)
			}
		}
		// Before an operation changes the instance, the content no package
		// owns is recorded as the content packages it is (adoption).
		if exclusive {
			adoptLocked(dir, func(msg string) {
				if tracker != nil {
					tracker.Info(msg)
				} else {
					log.Printf("pkg info: %s", msg)
				}
			})
		}
		return callEngine(ctx, dir, reporter, exclusive, fn)
	}()

	if track {
		finishTask(meta, tracker, err)
	}
	return err
}

// finishTask ends the bars r still has open, then sends package_task_finished.
func finishTask(meta packageTaskMeta, r *taskReporter, err error) {
	r.close()
	if err != nil {
		emitTaskFinished(meta, false, formatEngineError(err))
	} else {
		emitTaskFinished(meta, true, "")
	}
}

// CacheClean clears the package download cache once running package operations
// have finished. It is a tracked task with Method "CacheClean", an empty
// Target (the cache is shared by all instances) and no packages; it starts
// before waiting for those operations, so the wait shows as a running task.
func CacheClean(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	meta := newTaskMeta("CacheClean", "", nil)
	tracker := newTaskReporter(meta)
	emitTaskStarted(meta)
	err := func() error {
		if err := cacheLock.Lock(ctx); err != nil {
			return err
		}
		defer cacheLock.Unlock()
		return callEngine(ctx, "", tracker, false, func(ctx context.Context, e packageEngine) error {
			return e.CacheClean(ctx)
		})
	}()
	if err != nil {
		err = fmt.Errorf("ERR_PKG_CACHE_CLEAN_FAILED: %w", err)
	}
	finishTask(meta, tracker, err)
	return err
}

// InstallPackages installs packages ("<id>[#<variant>][@<version>]") into
// workDir.
func InstallPackages(ctx context.Context, workDir string, packages []string) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Install", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine) error {
		return e.Install(ctx, pkgs, false, skipHooks(ctx), false)
	})
}

// UpdatePackages updates packages in workDir.
func UpdatePackages(ctx context.Context, workDir string, packages []string) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Update", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine) error {
		return e.Update(ctx, pkgs, false, skipHooks(ctx))
	})
}

// UninstallPackages uninstalls packages (identities or sources) from workDir. With
// noDependencies, dependencies that become unused are kept.
func UninstallPackages(ctx context.Context, workDir string, packages []string, noDependencies bool) error {
	pkgs := normalizePackages(packages)
	return runPackageTask(ctx, "Uninstall", workDir, pkgs, true, true, func(ctx context.Context, e packageEngine) error {
		return e.Uninstall(ctx, pkgs, false, skipHooks(ctx), noDependencies)
	})
}

// PackageInstallState describes the installed package of a workspace with
// one package id.
type PackageInstallState struct {
	// Identity is the identity the workspace records (<id>[#<variant>]),
	// e.g. "github.com/LiteLDev/LeviLamina#client" for a workspace migrated
	// from tooth_lock.json. Update and uninstall the package by it.
	Identity string
	// ID is the package id as recorded, Variant the variant ("" for none).
	ID                string
	Variant           string
	Installed         bool
	ExplicitInstalled bool
	InstalledVersion  string
	// Folders are the mod folders the workspace records as the package's
	// files ("mods/<folder>/..."), sorted case-insensitively; nil when it
	// records none.
	Folders []string
	// Name is the name the package file gives the package; "" for none.
	Name string
	// Logo, Description and Tags are the info.logo, info.description and
	// info.tags of the package file; empty for none.
	Logo        string
	Description string
	Tags        []string
	// Content is the Bedrock content the package installed: the folders of
	// its packs and the worlds of its "mcworld" assets, as absolute paths;
	// nil when it installed none (or the layout of the workspace is
	// unknown).
	Content []ContentDir
}

// ContentDir is a folder of Bedrock content of a package.
type ContentDir struct {
	// Kind is "behavior", "resource" or "skin" for a pack, "world" for a
	// world.
	Kind string
	Path string
}

// PackageSpec is a package argument "<id>[#<variant>][@<version>]" or an
// entry of List ("<identity>@<version>").
type PackageSpec struct {
	ID      string
	Variant string
	// Version is the part after "@" (a version, or another ref
	// such as "branch:main"); "" when there is none.
	Version string
}

// Identity is the identity of s: its id, followed by "#" and the variant
// when there is one.
func (s PackageSpec) Identity() string {
	return ref.Identity(s.ID, s.Variant)
}

// ParsePackageSpec parses "<id>[#<variant>][@<version>]" as the engine parses
// a remote repository source: everything after the first "@" is the ref,
// and a "#" before it starts the variant.
func ParsePackageSpec(raw string) (PackageSpec, bool) {
	spec := strings.TrimSpace(raw)
	if spec == "" {
		return PackageSpec{}, false
	}
	if r, _, ok := ref.TryParse(spec, false); ok && r.Kind == ref.KindSpec {
		out := PackageSpec{ID: r.Target, Variant: r.Variant}
		if r.GitRef != nil {
			out.Version = r.GitRef.String()
		}
		return out, true
	}
	// List entries come from the engine; split them leniently so a version
	// or variant the engine would not accept as an argument still yields a state.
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
	return ref.Fold(strings.TrimSpace(id))
}

// buildPackageInstallStateIndex indexes installed packages by package id
// (PackageKey). When several variants of one id are installed, the
// explicitly installed one is kept, otherwise the first.
func buildPackageInstallStateIndex(packages []engine.InstalledPackage) map[string]PackageInstallState {
	return buildPackageInstallStateIndexIn("", nil, packages)
}

// buildPackageInstallStateIndexIn is buildPackageInstallStateIndex with the
// Bedrock content of the packages of the workspace workDir with layout.
func buildPackageInstallStateIndexIn(workDir string, layout *install.BedrockLayout,
	packages []engine.InstalledPackage) map[string]PackageInstallState {
	states := make(map[string]PackageInstallState)
	// Every variant of a package id keeps its folders: the retained state
	// stands for all of them.
	filesByKey := make(map[string][]string)
	worldsByKey := make(map[string][]string)
	merge := func(explicit bool) {
		for _, p := range packages {
			if p.Explicit != explicit {
				continue
			}
			key := PackageKey(p.ID)
			filesByKey[key] = append(filesByKey[key], p.Files...)
			worldsByKey[key] = append(worldsByKey[key], p.Worlds...)
			if _, exists := states[key]; exists {
				// Explicit packages are merged first, so the first one wins.
				continue
			}
			states[key] = PackageInstallState{
				Identity:          p.Identity,
				ID:                p.ID,
				Variant:           p.Variant,
				Installed:         true,
				ExplicitInstalled: p.Explicit,
				InstalledVersion:  p.Version,
				Name:              p.Name,
				Logo:              p.Logo,
				Description:       p.Description,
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

// modFolders returns the folders of the "mods/<folder>/<file>" paths in
// files, without duplicates and sorted case-insensitively. Only files at the
// top of a mod folder count: a package with files deeper in another mod's
// folder only (a shader pack in mods/arke/shaderpacks/<pack>/) adds to that
// mod rather than being it.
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

// contentDirs are the folders of the packs among files (workspace-relative
// paths "<pack folder of layout>/<pack>/...") and the worlds, as absolute
// paths under workDir, without duplicates and in order.
func contentDirs(workDir string, layout *install.BedrockLayout, files, worlds []string) []ContentDir {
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
			p = filepath.Join(workDir, p) // a layout outside the instance records absolute paths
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

// modFolderOf returns <folder> of a workspace path "mods/<folder>/...".
func modFolderOf(file string) (string, bool) {
	f := strings.ReplaceAll(strings.TrimSpace(file), `\`, "/")
	parts := strings.Split(f, "/")
	if len(parts) < 3 || !strings.EqualFold(parts[0], "mods") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

// ListPackageStates returns the installed packages of workDir keyed by
// package id (PackageKey), with the mod folders their files record; the
// first call for an instance adopts its content first (AdoptContentOnce).
func ListPackageStates(ctx context.Context, workDir string) (map[string]PackageInstallState, error) {
	// The first time the launcher opens the instance, the content no package
	// owns is recorded as the content packages it is.
	AdoptContentOnce(ctx, workDir)
	var packages []engine.InstalledPackage
	err := runPackageTask(ctx, "List", workDir, nil, false, false, func(ctx context.Context, e packageEngine) error {
		var err error
		packages, err = e.Packages(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	var layout *install.BedrockLayout
	if BedrockLayoutFor != nil {
		layout = BedrockLayoutFor(workDir, "")
	}
	return buildPackageInstallStateIndexIn(workDir, layout, packages), nil
}

// GetPackageInstallState returns the state of the package with the id of
// packageRef ("<id>[#<variant>][@<version>]"; variant and version are
// ignored) in workDir; zero when no variant of it is installed.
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
// packageRef is installed explicitly (not only as a dependency) in workDir.
func IsPackageExplicitlyInstalled(ctx context.Context, workDir string, packageRef string) (bool, error) {
	state, err := GetPackageInstallState(ctx, workDir, packageRef)
	if err != nil {
		return false, err
	}
	return state.ExplicitInstalled, nil
}

// isAlreadyExplicitlyInstalled reports whether err is the engine's refusal to
// install a package that is already explicitly installed.
func isAlreadyExplicitlyInstalled(err error) bool {
	return errors.Is(err, engine.ErrAlreadyExplicitlyInstalled)
}

// IsAlreadyExplicitlyInstalled reports whether err is the engine's refusal to
// install a package that is already explicitly installed (the engine asks to run
// update instead).
func IsAlreadyExplicitlyInstalled(err error) bool {
	return isAlreadyExplicitlyInstalled(err)
}

// The checks of LeviLauncher's compatibility with tooth.json packages
// (internal/pkgcore/engine/compat_legacy_variants.go):
//   - IsClientVariantNotInPackageToml: a request "X#client" ("X#client_<y>")
//     found nothing because the release is read from a lip.toml, which keeps
//     the client build in "X" ("X#<y>"); IsClientVariantNotInToothJSON: a
//     tooth.json release without that label.
//   - IsClientBuildInRoleVariant: a request "X" over an installed lip.toml
//     "X" whose release is read from a tooth.json keeping its client build
//     in "X#client".
//   - IsRoleBuildClash: a failure to solve because a tooth.json "X#client"
//     and a lip.toml "X" cannot both be installed.
func IsClientVariantNotInPackageToml(err error) bool {
	return errors.Is(err, engine.ErrClientVariantNotInPackageToml)
}

func IsClientVariantNotInToothJSON(err error) bool {
	return errors.Is(err, engine.ErrClientVariantNotInToothJSON)
}

func IsClientBuildInRoleVariant(err error) bool {
	return errors.Is(err, engine.ErrClientBuildInRoleVariant)
}

func IsRoleBuildClash(err error) bool {
	return errors.Is(err, engine.ErrRoleBuildClash)
}

// PlannedPackage is a package an install or update would leave installed
// (PlanPackages).
type PlannedPackage struct {
	Identity, ID, Variant, Version string
	// FromToothJSON: read from a tooth.json (as LeviLauncher's compatibility
	// layer records it).
	FromToothJSON bool
}

// planner is the dry run of LeviLauncher's compatibility layer
// (internal/pkgcore/engine/compat_legacy_variants.go).
type planner interface {
	Plan(ctx context.Context, update bool, packages []string) ([]engine.PlannedPackage, error)
}

// PlanPackages runs an install (or, with update, an update) of packages in
// workDir as a dry run and returns the packages it would leave installed.
func PlanPackages(ctx context.Context, workDir string, update bool, packages []string) ([]PlannedPackage, error) {
	pkgs := normalizePackages(packages)
	var out []PlannedPackage
	err := runPackageTask(ctx, "Plan", workDir, pkgs, false, true, func(ctx context.Context, e packageEngine) error {
		p, ok := e.(planner)
		if !ok {
			return errors.New("pkg: the engine cannot plan")
		}
		planned, err := p.Plan(ctx, update, pkgs)
		for _, pp := range planned {
			out = append(out, PlannedPackage{Identity: pp.Identity, ID: pp.ID, Variant: pp.Variant,
				Version: pp.Version, FromToothJSON: pp.FromToothJSON})
		}
		return err
	})
	return out, err
}

// IsNoPackageFound reports whether err is the engine's failure to find a package
// that can be installed in the workspace for a package argument (for
// example a variant the package does not have).
func IsNoPackageFound(err error) bool {
	return errors.Is(err, engine.ErrNoPackageFound)
}

// formatEngineError is the full message of an engine error, as the engine reports
// it.
func formatEngineError(err error) string {
	if err == nil {
		return ""
	}
	return engine.FormatError(err)
}

// ErrorMessage is the full message of an error of a package operation, as
// the engine reports it.
func ErrorMessage(err error) string {
	return formatEngineError(err)
}
