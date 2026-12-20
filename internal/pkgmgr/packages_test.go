package pkgmgr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	lip "github.com/LiteLDev/lip/sdk/go"
	"github.com/LiteLDev/lip/sdk/go/engine"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/liteldev/LeviLauncher/internal/httpx"
)

type recordedEvent struct {
	name string
	data any
}

type eventRecorder struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (r *eventRecorder) snapshot() []recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedEvent{}, r.events...)
}

func recordEvents(t *testing.T) *eventRecorder {
	t.Helper()
	rec := &eventRecorder{}
	old := emitEvent
	emitEvent = func(event string, data any) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		rec.events = append(rec.events, recordedEvent{name: event, data: data})
	}
	t.Cleanup(func() { emitEvent = old })
	return rec
}

type engineCall struct {
	method         string
	dir            string
	packages       []string
	dryRun         bool
	ignoreScripts  bool
	noDependencies bool
}

type fakeEngine struct {
	dir      string
	reporter host.Reporter
	shared   *fakeEngineState
}

type fakeEngineState struct {
	mu       sync.Mutex
	calls    []engineCall
	err      error
	explicit []string
	implicit []string
	// files are the workspace files of a package id, by folded id.
	files map[string][]string
	// onCall runs inside every operation (after recording the call).
	onCall func(ctx context.Context, r host.Reporter) error
	// onCacheClean runs inside CacheClean.
	onCacheClean func(ctx context.Context, r host.Reporter) error
	closes       int
}

func (f *fakeEngine) record(ctx context.Context, c engineCall) error {
	c.dir = f.dir
	f.shared.mu.Lock()
	f.shared.calls = append(f.shared.calls, c)
	onCall := f.shared.onCall
	err := f.shared.err
	f.shared.mu.Unlock()
	if onCall != nil {
		if hookErr := onCall(ctx, f.reporter); hookErr != nil {
			return hookErr
		}
	}
	return err
}

func (f *fakeEngine) Install(ctx context.Context, packages []string, opts engine.OperationOptions) error {
	return f.record(ctx, engineCall{method: "Install", packages: packages, dryRun: opts.DryRun, ignoreScripts: opts.IgnoreScripts, noDependencies: opts.NoDependencies})
}

func (f *fakeEngine) Update(ctx context.Context, packages []string, opts engine.OperationOptions) error {
	return f.record(ctx, engineCall{method: "Update", packages: packages, dryRun: opts.DryRun, ignoreScripts: opts.IgnoreScripts})
}

func (f *fakeEngine) Uninstall(ctx context.Context, packages []string, opts engine.OperationOptions) error {
	return f.record(ctx, engineCall{method: "Uninstall", packages: packages, dryRun: opts.DryRun, ignoreScripts: opts.IgnoreScripts, noDependencies: opts.NoDependencies})
}

func (f *fakeEngine) Plan(ctx context.Context, packages []string, update bool) ([]engine.PlannedPackage, error) {
	if err := f.record(ctx, engineCall{method: "Plan", packages: packages, dryRun: true}); err != nil {
		return nil, err
	}
	return nil, nil
}

func (f *fakeEngine) Adopt(ctx context.Context) ([]string, error) { return nil, nil }

func (f *fakeEngine) ReadLocal(ctx context.Context, path string) (*engine.LocalPackage, error) {
	return nil, nil
}

func (f *fakeEngine) Store(ctx context.Context, pkg *engine.LocalPackage) (string, error) {
	return "", nil
}

func (f *fakeEngine) ReleaseLocalOwner(ctx context.Context, pathPrefix string) (bool, error) {
	return true, nil
}

func (f *fakeEngine) Packages(ctx context.Context) ([]engine.InstalledPackage, error) {
	if err := f.record(ctx, engineCall{method: "List"}); err != nil {
		return nil, err
	}
	var out []engine.InstalledPackage
	appendSpecs := func(specs []string, explicit bool) {
		for _, raw := range specs {
			spec, ok := ParsePackageSpec(raw)
			if !ok {
				continue
			}
			out = append(out, engine.InstalledPackage{
				Identity: spec.Identity(),
				ID:       spec.ID,
				Variant:  spec.Variant,
				Version:  spec.Version,
				Explicit: explicit,
				Files:    f.shared.files[strings.ToLower(spec.ID)],
			})
		}
	}
	appendSpecs(f.shared.explicit, true)
	appendSpecs(f.shared.implicit, false)
	return out, nil
}

// CacheClean records the call and runs onCacheClean (not onCall, so tests
// can block package operations without blocking the clean).
func (f *fakeEngine) CacheClean(ctx context.Context) error {
	f.shared.mu.Lock()
	f.shared.calls = append(f.shared.calls, engineCall{method: "CacheClean", dir: f.dir})
	clean := f.shared.onCacheClean
	f.shared.mu.Unlock()
	if clean != nil {
		return clean(ctx, f.reporter)
	}
	return nil
}

func (f *fakeEngine) Close() error {
	f.shared.mu.Lock()
	f.shared.closes++
	f.shared.mu.Unlock()
	return nil
}

func useFakeEngine(t *testing.T) *fakeEngineState {
	t.Helper()
	state := &fakeEngineState{}
	old := newEngine
	newEngine = func(_ context.Context, workDir string, r host.Reporter) (packageEngine, error) {
		return &fakeEngine{dir: workDir, reporter: r, shared: state}, nil
	}
	t.Cleanup(func() { newEngine = old })
	return state
}

var taskIDPattern = regexp.MustCompile(`^pkg-\d+-\d+$`)

func TestInstallEmitsTaskEventsInOrder(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		r.Info("resolving")
		r.Success("step done")
		r.Warning("careful")
		r.Error("oops")
		r.Progress(host.Progress{ID: "dl-1", Stage: host.StageDownload, Current: 425, Total: 1000, Unit: host.UnitBytes})
		return nil
	}

	dir := filepath.Join(t.TempDir(), "MyInstance")
	if err := InstallPackages(context.Background(), dir, []string{" github.com/LiteLDev/LeviLamina#client@1.0.0 ", ""}); err != nil {
		t.Fatalf("install failed: %v", err)
	}

	if len(state.calls) != 1 {
		t.Fatalf("expected 1 engine call, got %+v", state.calls)
	}
	call := state.calls[0]
	if call.method != "Install" || call.dryRun || call.ignoreScripts || call.noDependencies {
		t.Fatalf("unexpected call: %+v", call)
	}
	if len(call.packages) != 1 || call.packages[0] != "github.com/LiteLDev/LeviLamina#client@1.0.0" {
		t.Fatalf("unexpected packages: %q", call.packages)
	}
	if !filepath.IsAbs(call.dir) || filepath.Base(call.dir) != "MyInstance" {
		t.Fatalf("unexpected engine dir: %q", call.dir)
	}

	events := rec.snapshot()
	wantNames := []string{EventPackageTaskStarted, EventPackageTaskLog, EventPackageTaskLog, EventPackageTaskLog, EventPackageTaskLog, EventPackageTaskProgress, EventPackageTaskProgress, EventPackageTaskFinished}
	if len(events) != len(wantNames) {
		t.Fatalf("got %d events, want %d: %+v", len(events), len(wantNames), events)
	}
	for i, name := range wantNames {
		if events[i].name != name {
			t.Fatalf("event %d = %s, want %s", i, events[i].name, name)
		}
	}

	started := events[0].data.(PackageTaskStartedEvent)
	if !taskIDPattern.MatchString(started.TaskID) {
		t.Fatalf("unexpected task id %q", started.TaskID)
	}
	if started.Method != "Install" || started.Target != "MyInstance" {
		t.Fatalf("unexpected started event: %+v", started)
	}
	if len(started.Packages) != 1 || started.Packages[0] != "github.com/LiteLDev/LeviLamina#client@1.0.0" {
		t.Fatalf("unexpected started packages: %q", started.Packages)
	}

	wantLogs := []struct{ level, message string }{
		{"info", "resolving"}, {"info", "step done"}, {"warning", "careful"}, {"error", "oops"},
	}
	for i, want := range wantLogs {
		got := events[1+i].data.(PackageTaskLogEvent)
		if got.TaskID != started.TaskID || got.Method != "Install" || got.Target != "MyInstance" {
			t.Fatalf("log %d has wrong task fields: %+v", i, got)
		}
		if got.Level != want.level || got.Message != want.message {
			t.Fatalf("log %d = %s/%q, want %s/%q", i, got.Level, got.Message, want.level, want.message)
		}
	}

	progress := events[5].data.(PackageTaskProgressEvent)
	if progress.TaskID != started.TaskID || progress.ProgressID != "dl-1" || progress.Percentage != 42.5 ||
		progress.Stage != "download" {
		t.Fatalf("unexpected progress event: %+v", progress)
	}

	finished := events[7].data.(PackageTaskFinishedEvent)
	if finished.TaskID != started.TaskID || !finished.Success || finished.Error != "" || finished.DurationMs < 0 {
		t.Fatalf("unexpected finished event: %+v", finished)
	}
}

func TestOperationMethodsAndArguments(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	dir := t.TempDir()

	if err := UpdatePackages(context.Background(), dir, []string{"a@1.0.0"}); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if err := UninstallPackages(context.Background(), dir, []string{"a"}, true); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if err := UninstallPackages(context.Background(), dir, []string{"b"}, false); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}

	if len(state.calls) != 3 {
		t.Fatalf("unexpected calls: %+v", state.calls)
	}
	if c := state.calls[0]; c.method != "Update" || c.dryRun || c.ignoreScripts {
		t.Fatalf("unexpected update call: %+v", c)
	}
	if c := state.calls[1]; c.method != "Uninstall" || c.dryRun || c.ignoreScripts || !c.noDependencies {
		t.Fatalf("noDependencies must reach the noDependencies argument: %+v", c)
	}
	if c := state.calls[2]; c.method != "Uninstall" || c.dryRun || c.ignoreScripts || c.noDependencies {
		t.Fatalf("unexpected uninstall call: %+v", c)
	}

	var methods []string
	for _, ev := range rec.snapshot() {
		if started, ok := ev.data.(PackageTaskStartedEvent); ok {
			methods = append(methods, started.Method)
		}
	}
	if fmt.Sprint(methods) != "[Update Uninstall Uninstall]" {
		t.Fatalf("unexpected started methods: %v", methods)
	}
}

func TestInstallErrorIsReturnedAndReported(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	state.err = errors.New("Package 'github.com/LiteLDev/LeviLamina#client' is already explicitly installed")

	err := InstallPackages(context.Background(), t.TempDir(), []string{"github.com/LiteLDev/LeviLamina#client@1.0.0"})
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != state.err.Error() {
		t.Fatalf("engine message must be preserved, got %q", err.Error())
	}
	if code := ErrorCode(err); code != "ERR_LEVILAMINA_INSTALL_FAILED" {
		t.Fatalf("unexpected code %q", code)
	}

	events := rec.snapshot()
	last := events[len(events)-1]
	finished, ok := last.data.(PackageTaskFinishedEvent)
	if !ok || last.name != EventPackageTaskFinished {
		t.Fatalf("last event is %s", last.name)
	}
	if finished.Success || finished.Error != state.err.Error() {
		t.Fatalf("unexpected finished event: %+v", finished)
	}
}

func TestEnginePanicBecomesError(t *testing.T) {
	rec := recordEvents(t)
	old := newEngine
	newEngine = func(context.Context, string, host.Reporter) (packageEngine, error) { panic("engine: not implemented") }
	t.Cleanup(func() { newEngine = old })

	err := InstallPackages(context.Background(), t.TempDir(), []string{"x"})
	if err == nil {
		t.Fatal("expected error")
	}
	events := rec.snapshot()
	if len(events) != 2 || events[1].name != EventPackageTaskFinished || events[1].data.(PackageTaskFinishedEvent).Success {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestEmptyWorkDirRejected(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	if err := InstallPackages(context.Background(), "  ", []string{"x"}); err == nil {
		t.Fatal("expected error for empty work dir")
	}
	if _, err := ListPackageStates(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty work dir")
	}
	if len(state.calls) != 0 || len(rec.snapshot()) != 0 {
		t.Fatalf("nothing should run: calls=%+v events=%+v", state.calls, rec.snapshot())
	}
}

func TestListPackageStates(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	state.explicit = []string{"github.com/LiteLDev/LeviLamina#client@1.2.3"}
	state.implicit = []string{"github.com/LiteLDev/CrashLogger@1.3.3", "github.com/LiteLDev/PeEditor@3.9.2"}
	state.files = map[string][]string{
		"github.com/liteldev/levilamina": {"mods/LeviLamina/LeviLamina.dll", "mods/LeviLamina/manifest.json"},
	}
	dir := t.TempDir()

	states, err := ListPackageStates(context.Background(), dir)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(rec.snapshot()) != 0 {
		t.Fatalf("list must not emit task events: %+v", rec.snapshot())
	}
	// A workspace migrated from tooth_lock.json records "#client"; the state
	// is keyed by the package id and keeps the recorded identity.
	ll := states["github.com/liteldev/levilamina"]
	want := PackageInstallState{
		Identity:          "github.com/LiteLDev/LeviLamina#client",
		ID:                "github.com/LiteLDev/LeviLamina",
		Variant:           "client",
		Installed:         true,
		ExplicitInstalled: true,
		InstalledVersion:  "1.2.3",
		Folders:           []string{"LeviLamina"},
	}
	if !reflect.DeepEqual(ll, want) {
		t.Fatalf("LeviLamina state = %+v, want %+v", ll, want)
	}
	dep := states["github.com/liteldev/crashlogger"]
	if !dep.Installed || dep.ExplicitInstalled || dep.InstalledVersion != "1.3.3" || dep.Identity != "github.com/LiteLDev/CrashLogger" {
		t.Fatalf("unexpected dependency state: %+v", dep)
	}
	if len(states) != 3 {
		t.Fatalf("unexpected states: %+v", states)
	}

	// Lookups match the package id whatever variant or version is asked for.
	for _, ref := range []string{"github.com/LiteLDev/LeviLamina", "github.com/liteldev/levilamina#client@9.9.9", "github.com/LiteLDev/LeviLamina@1.0.0"} {
		got, err := GetPackageInstallState(context.Background(), dir, ref)
		if err != nil || !reflect.DeepEqual(got, ll) {
			t.Fatalf("GetPackageInstallState(%q) = %+v, %v", ref, got, err)
		}
	}
	explicit, err := IsPackageExplicitlyInstalled(context.Background(), dir, "github.com/LiteLDev/CrashLogger")
	if err != nil || explicit {
		t.Fatalf("CrashLogger explicit = %v, %v", explicit, err)
	}
	missing, err := GetPackageInstallState(context.Background(), dir, "github.com/x/y")
	if err != nil || missing.Installed {
		t.Fatalf("missing = %+v, %v", missing, err)
	}

	state.err = errors.New("boom")
	if _, err := ListPackageStates(context.Background(), dir); err == nil {
		t.Fatal("expected list error")
	}
}

// installedPackage is an installed package from a "<id>[#<variant>][@<version>]"
// spec, with the given workspace files.
func installedPackage(spec string, explicit bool, files ...string) engine.InstalledPackage {
	s, ok := ParsePackageSpec(spec)
	if !ok {
		panic("invalid package spec: " + spec)
	}
	return engine.InstalledPackage{
		Identity: s.Identity(),
		ID:       s.ID,
		Variant:  s.Variant,
		Version:  s.Version,
		Explicit: explicit,
		Files:    files,
	}
}

func TestBuildPackageInstallStateIndexKeysByPackageID(t *testing.T) {
	states := buildPackageInstallStateIndex([]engine.InstalledPackage{
		installedPackage("example.com/a/b#x@2.0.0", true),
		installedPackage("Example.com/A/B@1.0.0", false),
		installedPackage("example.com/c/d#y@1.0.0", false),
		installedPackage("example.com/c/d@1.1.0", false),
	})
	if len(states) != 2 {
		t.Fatalf("unexpected states: %+v", states)
	}
	// The explicit variant is preferred over a dependency variant.
	if s := states["example.com/a/b"]; !s.ExplicitInstalled || s.InstalledVersion != "2.0.0" || s.Identity != "example.com/a/b#x" {
		t.Fatalf("unexpected state: %+v", s)
	}
	// Otherwise the first installed variant wins.
	if s := states["example.com/c/d"]; s.ExplicitInstalled || s.InstalledVersion != "1.0.0" || s.Variant != "y" {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestBuildPackageInstallStateIndexGivesPackageInfo(t *testing.T) {
	p := installedPackage("example.com/a/b@1.0.0", true)
	name, logo, desc := "A", "https://example.com/a.png", "The A."
	p.Name, p.Logo, p.Description, p.Tags = &name, &logo, &desc, []string{"x", "y"}
	s := buildPackageInstallStateIndex([]engine.InstalledPackage{p})["example.com/a/b"]
	if s.Name != "A" || s.Logo != logo || s.Description != "The A." || !reflect.DeepEqual(s.Tags, p.Tags) {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestBuildPackageInstallStateIndexPrefersLaterExplicitVariant(t *testing.T) {
	states := buildPackageInstallStateIndex([]engine.InstalledPackage{
		installedPackage("example.com/a/b@2.0.0", true),
		installedPackage("example.com/a/b#x@1.0.0", false),
	})
	if s := states["example.com/a/b"]; !s.ExplicitInstalled || s.Identity != "example.com/a/b" {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestBuildPackageInstallStateIndexKeepsFoldersOfEveryVariant(t *testing.T) {
	states := buildPackageInstallStateIndex([]engine.InstalledPackage{
		installedPackage("example.com/a/b#client@1.0.0", true, "mods/client/client.dll"),
		installedPackage("example.com/a/b#server@1.0.0", false, "mods/server/server.dll"),
	})
	s := states["example.com/a/b"]
	if s.Identity != "example.com/a/b#client" || !reflect.DeepEqual(s.Folders, []string{"client", "server"}) {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestBuildPackageInstallStateIndexGivesModFolders(t *testing.T) {
	states := buildPackageInstallStateIndex([]engine.InstalledPackage{
		installedPackage("example.com/a/b@1.0.0", true,
			"mods/zeta/zeta.dll",
			"mods/Alpha/Alpha.dll",
			"mods/zeta/config.json",
			"bedrock_runtime_data",
			`mods\Beta\manifest.json`,
		),
	})
	got := states["example.com/a/b"].Folders
	want := []string{"Alpha", "Beta", "zeta"}
	// Files deeper in another mod's folder do not make it the package's.
	shader := buildPackageInstallStateIndex([]engine.InstalledPackage{
		installedPackage("curseforge.com/1@2.0.0", true, "mods/arke/shaderpacks/Pack/shaders/final.fsh"),
	})["curseforge.com/1"]
	if len(shader.Folders) != 0 {
		t.Fatalf("shader pack folders = %v, want none", shader.Folders)
	}
	if len(got) != len(want) {
		t.Fatalf("folders = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("folders = %v, want %v", got, want)
		}
	}
}

func TestParsePackageSpec(t *testing.T) {
	tests := []struct {
		in   string
		want PackageSpec
		ok   bool
	}{
		{in: "github.com/LiteLDev/LeviLamina", want: PackageSpec{ID: "github.com/LiteLDev/LeviLamina"}, ok: true},
		{in: " github.com/LiteLDev/LeviLamina#client@1.2.3 ", want: PackageSpec{ID: "github.com/LiteLDev/LeviLamina", Variant: "client", Version: "1.2.3"}, ok: true},
		{in: "github.com/a/b@1.0.0-rc.1+build", want: PackageSpec{ID: "github.com/a/b", Version: "1.0.0-rc.1+build"}, ok: true},
		{in: "github.com/a/b#x/y@branch:main", want: PackageSpec{ID: "github.com/a/b", Variant: "x/y", Version: "branch:main"}, ok: true},
		// Lenient split of engine output the CLI would not take as an argument.
		{in: "a/b#C@v1", want: PackageSpec{ID: "a/b", Variant: "C", Version: "v1"}, ok: true},
		{in: "  ", ok: false},
		{in: "#x@1.0.0", ok: false},
	}
	for _, tt := range tests {
		got, ok := ParsePackageSpec(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Fatalf("ParsePackageSpec(%q) = %+v, %v; want %+v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
	if id := (PackageSpec{ID: "a", Variant: "b"}).Identity(); id != "a#b" {
		t.Fatalf("Identity = %q", id)
	}
	if id := (PackageSpec{ID: "a"}).Identity(); id != "a" {
		t.Fatalf("Identity = %q", id)
	}
}

func TestIsAlreadyExplicitlyInstalled(t *testing.T) {
	alreadyErr := &lip.Error{Code: lip.CodeAlreadyInstalled, Message: "already installed"}
	tests := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("boom"), false},
		{errors.New("Cannot install 'github.com/a/b@1.0.0': package 'github.com/a/b' is already explicitly installed (version 1.0.0)."), false},
		{alreadyErr, true},
		{fmt.Errorf("wrapped: %w", alreadyErr), true},
	}
	for _, tt := range tests {
		if got := IsAlreadyExplicitlyInstalled(tt.err); got != tt.want {
			t.Fatalf("IsAlreadyExplicitlyInstalled(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestOperationsSerializedPerWorkDir(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	var active, maxActive int
	var mu sync.Mutex
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		return nil
	}

	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = InstallPackages(context.Background(), dir, []string{"x"})
		}()
	}
	wg.Wait()
	if maxActive != 1 {
		t.Fatalf("operations on one dir overlapped: max %d", maxActive)
	}
}

func TestLockWaitHonorsContext(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		entered <- struct{}{}
		<-release
		return nil
	}
	dir := t.TempDir()
	done := make(chan error, 1)
	go func() { done <- InstallPackages(context.Background(), dir, []string{"x"}) }()
	<-entered

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := UpdatePackages(ctx, dir, []string{"x"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first install failed: %v", err)
	}
}

// List only reads the state file; as with a CLI (one process per call) it
// must not wait for an install running on the same instance.
func TestListDoesNotWaitForRunningInstall(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	state.explicit = []string{"github.com/LiteLDev/LeviLamina#client@1.2.3"}
	release := make(chan struct{})
	entered := make(chan struct{})
	var first sync.Once
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		blocked := false
		first.Do(func() { blocked = true })
		if blocked {
			close(entered)
			<-release
		}
		return nil
	}
	dir := t.TempDir()
	done := make(chan error, 1)
	go func() { done <- InstallPackages(context.Background(), dir, []string{"x"}) }()
	<-entered

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	states, err := ListPackageStates(ctx, dir)
	close(release)
	if err != nil {
		t.Fatalf("List during install: %v", err)
	}
	if !states["github.com/liteldev/levilamina"].Installed {
		t.Fatalf("unexpected states: %+v", states)
	}
	if err := <-done; err != nil {
		t.Fatalf("install failed: %v", err)
	}
}

// The real engine reaches GitHub through httpx's blocking system-proxy
// transport, which waits for PAC/WPAD like .NET's HttpClient.DefaultProxy
// (the shared UI transport would go direct when the lookup is slow), and
// refuses https -> http redirects like Flurl.
func TestNewEngineUsesSystemProxyClient(t *testing.T) {
	setProxyConfig(t, "", false)
	eng, err := newEngine(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatalf("newEngine: %v", err)
	}
	if _, ok := eng.(*engine.Engine); !ok {
		t.Fatal("newEngine did not return *engine.Engine")
	}
	if engineTransport == nil || engineTransport == httpx.DefaultClient().Transport {
		t.Fatal("engine must use httpx's blocking proxy transport, not the shared UI transport")
	}
}

func TestNormalizeCtxAddsDefaultTimeout(t *testing.T) {
	ctx, cancel := normalizeCtx(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > defaultTaskTimeout || time.Until(deadline) < defaultTaskTimeout-time.Minute {
		t.Fatalf("unexpected deadline %v (ok=%v)", deadline, ok)
	}

	parent, parentCancel := context.WithTimeout(context.Background(), time.Second)
	defer parentCancel()
	got, c := normalizeCtx(parent)
	defer c()
	if got != parent {
		t.Fatal("context with deadline must be kept")
	}
}

func TestCacheClean(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	var cleanErr error
	state.onCacheClean = func(context.Context, host.Reporter) error { return cleanErr }

	if err := CacheClean(context.Background()); err != nil {
		t.Fatalf("cache clean failed: %v", err)
	}
	if len(state.calls) != 1 || state.calls[0].method != "CacheClean" || state.calls[0].dir != "" {
		t.Fatalf("expected 1 directory-independent clean, got %+v", state.calls)
	}

	cleanErr = errors.New("locked")
	err := CacheClean(context.Background())
	if code := ErrorCode(err); code != "ERR_PKG_CACHE_CLEAN_FAILED" {
		t.Fatalf("unexpected code %q (%v)", code, err)
	}
	if !errors.Is(err, cleanErr) {
		t.Fatalf("engine error must be wrapped: %v", err)
	}

	state.onCacheClean = func(context.Context, host.Reporter) error { panic("boom") }
	if code := ErrorCode(CacheClean(context.Background())); code != "ERR_PKG_CACHE_CLEAN_FAILED" {
		t.Fatalf("panic must become ERR_PKG_CACHE_CLEAN_FAILED, got %q", code)
	}
	if state.closes != 3 {
		t.Fatalf("engine closed %d times, want 3", state.closes)
	}
}

// CacheClean is a tracked task: started, the engine's cache_clean bar and
// finished, all with Method "CacheClean", Target "" and no packages.
func TestCacheCleanEmitsTaskEvents(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	state.onCacheClean = func(ctx context.Context, r host.Reporter) error {
		for i := int64(0); i <= 3; i++ {
			r.Progress(host.Progress{ID: "cache_clean", Stage: host.StageCacheClean,
				Current: i, Total: 3, Unit: host.UnitFiles, Done: i == 3})
		}
		return nil
	}
	if err := CacheClean(context.Background()); err != nil {
		t.Fatal(err)
	}
	events := rec.snapshot()
	if len(events) < 3 || events[0].name != EventPackageTaskStarted || events[len(events)-1].name != EventPackageTaskFinished {
		t.Fatalf("unexpected events: %+v", events)
	}
	started := events[0].data.(PackageTaskStartedEvent)
	if started.Method != "CacheClean" || started.Target != "" || len(started.Packages) != 0 || !taskIDPattern.MatchString(started.TaskID) {
		t.Fatalf("unexpected started event: %+v", started)
	}
	finished := events[len(events)-1].data.(PackageTaskFinishedEvent)
	if finished.TaskID != started.TaskID || finished.Method != "CacheClean" || !finished.Success {
		t.Fatalf("unexpected finished event: %+v", finished)
	}
	var bar []PackageTaskProgressEvent
	for _, ev := range events[1 : len(events)-1] {
		p, ok := ev.data.(PackageTaskProgressEvent)
		if !ok {
			t.Fatalf("unexpected event %s", ev.name)
		}
		if p.TaskID != started.TaskID || p.Method != "CacheClean" || p.Stage != "cache_clean" || p.Unit != "files" || p.Total != 3 {
			t.Fatalf("unexpected progress event: %+v", p)
		}
		bar = append(bar, p)
	}
	checkBar(t, bar)
	if last := bar[len(bar)-1]; last.Current != 3 || last.Percentage != 100 {
		t.Fatalf("bar ended at %+v", last)
	}
}

// A failed clean still ends its task, with the error.
func TestCacheCleanFailureFinishesTask(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	state.onCacheClean = func(ctx context.Context, r host.Reporter) error {
		r.Progress(host.Progress{ID: "cache_clean", Stage: host.StageCacheClean, Current: 1, Total: 3, Unit: host.UnitFiles})
		r.Progress(host.Progress{ID: "cache_clean", Stage: host.StageCacheClean, Current: 1, Total: 3, Unit: host.UnitFiles, Done: true})
		return errors.New("access denied")
	}
	err := CacheClean(context.Background())
	events := rec.snapshot()
	names := make([]string, len(events))
	for i, ev := range events {
		names[i] = ev.name
	}
	want := []string{EventPackageTaskStarted, EventPackageTaskProgress, EventPackageTaskProgress, EventPackageTaskFinished}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("events = %v, want %v", names, want)
	}
	finished := events[3].data.(PackageTaskFinishedEvent)
	if finished.Success || finished.Error != err.Error() || ErrorCode(err) != "ERR_PKG_CACHE_CLEAN_FAILED" {
		t.Fatalf("unexpected finished event %+v (err %v)", finished, err)
	}
}

func TestCacheCleanWaitsForRunningTasks(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		entered <- struct{}{}
		<-release
		return nil
	}
	cleaned := make(chan struct{}, 1)
	state.onCacheClean = func(context.Context, host.Reporter) error {
		cleaned <- struct{}{}
		return nil
	}

	installDone := make(chan error, 1)
	go func() { installDone <- InstallPackages(context.Background(), t.TempDir(), []string{"x"}) }()
	<-entered
	cleanDone := make(chan error, 1)
	go func() { cleanDone <- CacheClean(context.Background()) }()

	select {
	case <-cleaned:
		t.Fatal("cache cleaned while a task was running")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if err := <-installDone; err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if err := <-cleanDone; err != nil {
		t.Fatalf("cache clean failed: %v", err)
	}
}

// blockInstallThenClean starts an install that holds the cache until
// release is closed, then a CacheClean that waits behind it. It returns once
// the clean is pending; cleanup releases both.
func blockInstallThenClean(t *testing.T, state *fakeEngineState, cleanCtx context.Context) (release chan struct{}, cleanDone chan error) {
	t.Helper()
	release = make(chan struct{})
	entered := make(chan struct{})
	var first sync.Once
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		blocked := false
		first.Do(func() { blocked = true })
		if blocked {
			close(entered)
			<-release
		}
		return nil
	}
	installDone := make(chan error, 1)
	go func() { installDone <- InstallPackages(context.Background(), t.TempDir(), []string{"x"}) }()
	<-entered
	cleanDone = make(chan error, 1)
	go func() { cleanDone <- CacheClean(cleanCtx) }()
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
		cacheLock.mu.Lock()
		pending := cacheLock.writersWaiting > 0
		cacheLock.mu.Unlock()
		if pending || len(cleanDone) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("CacheClean never started waiting")
		}
	}
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		if err := <-installDone; err != nil {
			t.Errorf("install failed: %v", err)
		}
		<-cleanDone
	})
	return release, cleanDone
}

// List never touches the download cache, so a CacheClean queued behind a
// running install must not hold it back.
func TestListDoesNotWaitForPendingCacheClean(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	blockInstallThenClean(t, state, context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := ListPackageStates(ctx, t.TempDir())
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("List: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("List blocked behind a pending CacheClean")
	}
}

// A writing operation queued behind a pending CacheClean gives up at its
// deadline.
func TestCacheWaitHonorsContext(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	blockInstallThenClean(t, state, context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- UpdatePackages(ctx, t.TempDir(), []string{"x"}) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Update ignored its context while waiting for the cache")
	}
}

// CacheClean gives up at its deadline while an install holds the cache, and
// operations held back by it then proceed.
func TestCacheCleanHonorsContext(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	cleanCtx, cancelClean := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelClean()
	_, cleanDone := blockInstallThenClean(t, state, cleanCtx)

	select {
	case err := <-cleanDone:
		cleanDone <- err // for the cleanup
		if code := ErrorCode(err); code != "ERR_PKG_CACHE_CLEAN_FAILED" || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CacheClean ignored its context")
	}
	// The clean task started before waiting and finished with the error.
	var cleanEvents []string
	for _, ev := range rec.snapshot() {
		switch data := ev.data.(type) {
		case PackageTaskStartedEvent:
			if data.Method == "CacheClean" {
				cleanEvents = append(cleanEvents, ev.name)
			}
		case PackageTaskFinishedEvent:
			if data.Method == "CacheClean" && !data.Success && strings.Contains(data.Error, "ERR_PKG_CACHE_CLEAN_FAILED") {
				cleanEvents = append(cleanEvents, ev.name)
			}
		}
	}
	if fmt.Sprint(cleanEvents) != fmt.Sprint([]string{EventPackageTaskStarted, EventPackageTaskFinished}) {
		t.Fatalf("unexpected CacheClean task events: %v", cleanEvents)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := UpdatePackages(ctx, t.TempDir(), []string{"x"}); err != nil {
		t.Fatalf("Update after abandoned clean: %v", err)
	}
}

func TestNormalizeTaskTarget(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Inst A")
	if got := normalizeTaskTarget(dir); got != "Inst A" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeTaskTarget(""); got != "" {
		t.Fatalf("got %q", got)
	}
}

// Every operation closes its engine, releasing retained git packs.
func TestOperationsCloseEngine(t *testing.T) {
	recordEvents(t)
	state := useFakeEngine(t)
	dir := t.TempDir()
	ctx := context.Background()
	if err := InstallPackages(ctx, dir, []string{"example.com/a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ListPackageStates(ctx, dir); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.closes != 2 {
		t.Fatalf("engine closed %d times, want 2", state.closes)
	}
}

func TestBuildPackageInstallStateIndexReportsBedrockContent(t *testing.T) {
	shared := "Minecraft Bedrock/Users/Shared/games/com.mojang"
	layout := &BedrockLayout{BehaviorPacks: shared + "/behavior_packs",
		ResourcePacks: shared + "/resource_packs", SkinPacks: shared + "/skin_packs"}
	pkg := installedPackage("curseforge.com/100@5000.0.0", true)
	name := "Furniture"
	pkg.Name = &name
	pkg.Files = []string{
		shared + "/behavior_packs/bp/manifest.json", shared + "/behavior_packs/bp/blocks/a.json",
		shared + "/resource_packs/rp/manifest.json", "mods/m/m.dll", shared + "/behavior_packs/loose.json",
	}
	pkg.AssetData = map[string]json.RawMessage{
		"mcworld": serializeWorldsState([]string{"Minecraft Bedrock/Users/1/games/com.mojang/minecraftWorlds/Castle"}),
	}
	root := filepath.Join(t.TempDir(), "New")
	s := buildPackageInstallStateIndexIn(root, layout, []engine.InstalledPackage{pkg})["curseforge.com/100"]
	abs := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	want := []ContentDir{
		{Kind: "behavior", Path: abs(shared + "/behavior_packs/bp")},
		{Kind: "resource", Path: abs(shared + "/resource_packs/rp")},
		{Kind: "world", Path: abs("Minecraft Bedrock/Users/1/games/com.mojang/minecraftWorlds/Castle")},
	}
	if s.Name != "Furniture" || !reflect.DeepEqual(s.Content, want) || !reflect.DeepEqual(s.Folders, []string{"m"}) {
		t.Fatalf("state %+v, want content %v", s, want)
	}
}

func TestBuildPackageInstallStateIndexReportsSharedContent(t *testing.T) {
	// A layout outside the instance (shared game data) records absolute
	// paths, which stay absolute.
	shared := filepath.ToSlash(filepath.Join(t.TempDir(), "com.mojang"))
	layout := &BedrockLayout{BehaviorPacks: shared + "/behavior_packs", ResourcePacks: shared + "/resource_packs"}
	pkg := installedPackage("levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001@1.0.0", true)
	pkg.Files = []string{shared + "/resource_packs/rp/manifest.json"}
	pkg.AssetData = map[string]json.RawMessage{
		"mcworld": serializeWorldsState([]string{shared + "/minecraftWorlds/Castle"}),
	}
	root := filepath.Join(t.TempDir(), "Instance")
	s := buildPackageInstallStateIndexIn(root, layout, []engine.InstalledPackage{pkg})["levimc.internal/mcpack/aaaaaaaa-0000-0000-0000-000000000001"]
	want := []ContentDir{
		{Kind: "resource", Path: filepath.FromSlash(shared + "/resource_packs/rp")},
		{Kind: "world", Path: filepath.FromSlash(shared + "/minecraftWorlds/Castle")},
	}
	if !reflect.DeepEqual(s.Content, want) {
		t.Fatalf("content %+v, want %v", s.Content, want)
	}
}
