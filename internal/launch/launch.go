package launch

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/discord"
	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/utils"
	"github.com/liteldev/LeviLauncher/internal/versions"
)

const (
	EventMcLaunchPrepare        = "mc.launch.prepare"
	EventMcLaunchProcessReady   = "mc.launch.process_ready"
	EventMcLaunchStart          = "mc.launch.start"
	EventMcLaunchWindowDetected = "mc.launch.window_detected"
	EventMcLaunchDone           = "mc.launch.done"
	EventMcLaunchFailed         = "mc.launch.failed"
)

var (
	quitRequested   atomic.Bool
	userHidLauncher atomic.Bool
	closeBlocked    atomic.Bool

	// activeMonitors keys the running monitors by version directory. Force
	// launches skip the already-running check, so the same game can be asked
	// to start twice; a second monitor would apply the launch and exit
	// behaviors a second time.
	activeMonitors sync.Map
)

// QuitRequested reports whether the current shutdown was asked for through
// QuitLauncher. The window-close hook relies on this to tell an explicit quit
// apart from the user pressing the close button: if it hid the window on an
// explicit quit, the launcher would stay alive in the tray forever.
func QuitRequested() bool {
	return quitRequested.Load()
}

// SetCloseBlocked records whether the frontend is running an operation that
// must not be interrupted by closing the window (an install or an update).
func SetCloseBlocked(blocked bool) {
	closeBlocked.Store(blocked)
}

// CloseBlocked reports whether the window close button should hide the
// launcher instead of quitting, regardless of the minimise-to-tray setting.
func CloseBlocked() bool {
	return closeBlocked.Load()
}

// QuitLauncher terminates the launcher regardless of the minimise-to-tray
// setting. Every "quit" affordance outside the window close button goes
// through here.
func QuitLauncher() {
	quitRequested.Store(true)
	if app := application.Get(); app != nil {
		app.Quit()
	}
}

func isGameRunning(versionDir string) bool {
	return len(gameProcessIDs(versionDir)) != 0
}

func waitForGameProcess(ctx context.Context, versionDir string, launchPID uint32, timeout time.Duration) (bool, bool, bool) {
	if ctx.Err() != nil {
		return false, false, true
	}
	if isGameRunning(versionDir) {
		return true, false, false
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, false, true
		case <-timer.C:
			return false, false, false
		case <-ticker.C:
			if isGameRunning(versionDir) {
				return true, false, false
			}
			if launchPID != 0 && !isProcessAlive(launchPID) {
				return false, true, false
			}
		}
	}
}

// A game window can already exist while minimized or DWM-cloaked. That is
// enough to dismiss the launch prompt, but not to hide the launcher itself.
type gameWindowState struct {
	exists    bool
	presented bool
}

func waitForGameWindow(ctx context.Context, versionDir string, timeout time.Duration) (bool, bool, bool) {
	return waitForGameWindowObserved(ctx, versionDir, timeout, nil)
}

func waitForGameWindowObserved(ctx context.Context, versionDir string, timeout time.Duration, notifyWindow func()) (bool, bool, bool) {
	return waitForWindowState(ctx, timeout, func() (bool, gameWindowState) {
		pids := gameProcessIDs(versionDir)
		return len(pids) != 0, inspectGameWindows(pids)
	}, notifyWindow)
}

func waitForWindowState(ctx context.Context, timeout time.Duration, probe func() (bool, gameWindowState), notifyWindow func()) (bool, bool, bool) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	notified := false
	observe := func() (bool, gameWindowState) {
		running, window := probe()
		if running && window.exists && !notified && ctx.Err() == nil {
			notified = true
			if notifyWindow != nil {
				notifyWindow()
			}
		}
		return running, window
	}
	for {
		if ctx.Err() != nil {
			return false, false, true
		}
		running, window := observe()
		if !running {
			return false, false, false
		}
		if window.presented {
			return true, true, false
		}
		select {
		case <-ctx.Done():
			return false, false, true
		case <-timer.C:
			running, window := observe()
			return running, running && window.presented, false
		case <-ticker.C:
		}
	}
}

func newLaunchWindowNotifier() func() {
	// Share one notification across activation and its subsequent monitor.
	return sync.OnceFunc(func() {
		application.Get().Event.Emit(EventMcLaunchWindowDetected, struct{}{})
	})
}

func MonitorGameProcess(ctx context.Context, versionDir string, launchPID int) {
	// Different linked folder names can refer to the same running game.
	versionDir = utils.CanonicalWindowsPath(versionDir)
	if _, running := activeMonitors.LoadOrStore(versionDir, struct{}{}); running {
		return
	}
	monitorGameProcess(ctx, versionDir, launchPID, false, newLaunchWindowNotifier())
}

// Default limits of the game monitor: how long it waits for the game
// process, and then for its window.
const (
	defaultProcessTimeout = 120 * time.Second
	defaultWindowTimeout  = 60 * time.Second
)

type monitorTimeoutsKey struct{}

type monitorTimeouts struct{ process, window time.Duration }

// WithMonitorTimeouts makes a monitor started under ctx wait up to process
// for the game process and then up to window for its window, instead of the
// defaults (120s and 60s). A value <= 0 keeps that default.
func WithMonitorTimeouts(ctx context.Context, process, window time.Duration) context.Context {
	return context.WithValue(ctx, monitorTimeoutsKey{}, monitorTimeouts{process, window})
}

func timeoutsFrom(ctx context.Context) (process, window time.Duration) {
	process, window = defaultProcessTimeout, defaultWindowTimeout
	if t, ok := ctx.Value(monitorTimeoutsKey{}).(monitorTimeouts); ok {
		if t.process > 0 {
			process = t.process
		}
		if t.window > 0 {
			window = t.window
		}
	}
	return process, window
}

// The caller owns the activeMonitors entry, including during UWP activation.
func monitorGameProcess(ctx context.Context, versionDir string, launchPID int, launchBehaviorApplied bool, notifyWindow func()) {
	defer activeMonitors.Delete(versionDir)
	process, window := timeoutsFrom(ctx)
	monitorWithTimeoutsObserved(ctx, versionDir, launchPID, launchBehaviorApplied, process, window, notifyWindow)
}

// monitorWithTimeouts waits up to processTimeout for the game process and
// then up to windowTimeout for its window, and reports the outcome.
func monitorWithTimeouts(ctx context.Context, versionDir string, launchPID int, launchBehaviorApplied bool, processTimeout, windowTimeout time.Duration) {
	monitorWithTimeoutsObserved(ctx, versionDir, launchPID, launchBehaviorApplied, processTimeout, windowTimeout, nil)
}

func monitorWithTimeoutsObserved(ctx context.Context, versionDir string, launchPID int, launchBehaviorApplied bool, processTimeout, windowTimeout time.Duration, notifyWindow func()) {
	var pid uint32
	if launchPID > 0 {
		pid = uint32(launchPID)
	}

	found, launchExited, canceled := waitForGameProcess(ctx, versionDir, pid, processTimeout)
	if canceled {
		return
	}

	// Without a launcher window (the command line) there is nothing to
	// minimise, restore or quit, and no Discord presence to update: the
	// monitor only reports the outcome.
	gui := eventsink.HasApplication()
	sink := eventsink.From(ctx)

	if !found {
		if launchBehaviorApplied && !userHidLauncher.Load() {
			RestoreLauncherWindow()
		}
		if launchExited {
			sink.Emit(EventMcLaunchFailed, "ERR_LAUNCH_GAME: the game process exited right after starting")
		} else {
			sink.Emit(EventMcLaunchFailed, "ERR_LAUNCH_TIMEOUT")
		}
		if gui {
			discord.SetLauncherIdle()
		}
		return
	}

	if gui && runtime.GOOS == "darwin" {
		// Keep monitoring for the window and exit behavior. The launcher
		// can stop showing progress once Wine has started this executable.
		sink.Emit(EventMcLaunchProcessReady, struct{}{})
	}

	// An early observer already saw this instance's window. The user may
	// have minimized the game since then; do not wait for it to reappear.
	visible := launchBehaviorApplied
	if !visible {
		found, visible, canceled = waitForGameWindowObserved(ctx, versionDir, windowTimeout, notifyWindow)
	}
	if canceled {
		return
	}

	if !found {
		if launchBehaviorApplied && !userHidLauncher.Load() {
			RestoreLauncherWindow()
		}
		sink.Emit(EventMcLaunchFailed, "ERR_LAUNCH_GAME: the game process is running but never showed a window")
		if gui {
			discord.SetLauncherIdle()
		}
		return
	}

	if !gui {
		// Without a window to restore, a game that never showed one is a
		// timeout for the caller (the command line), not a success.
		if !visible {
			sink.Emit(EventMcLaunchFailed, "ERR_LAUNCH_TIMEOUT")
			return
		}
		sink.Emit(EventMcLaunchDone, struct{}{})
		return
	}
	sink.Emit(EventMcLaunchDone, struct{}{})

	// waitForGameWindow reports found without visible when it times out: the
	// game process is alive but never put a window on screen. Getting the
	// launcher out of the way then would leave the user with neither a game
	// window nor the launcher that could tell them what went wrong.
	if visible && !launchBehaviorApplied {
		if config.GetOnGameLaunch() == config.OnGameLaunchClose {
			QuitLauncher()
			return
		}
		applyReversibleLaunchBehavior()
	}

	// Presence updates may involve IPC. Keep them after the window action and
	// on this monitor so a slow update cannot postpone minimizing the launcher
	// or race with this instance's failure/exit presence update.
	meta, _ := versions.ReadMeta(versionDir)
	discord.SetPlayingVersion(strings.TrimSpace(meta.GameVersion))

	var gamePIDs map[uint32]struct{}
	if runtime.GOOS == "darwin" {
		gamePIDs = gameProcessIDs(versionDir)
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			running := false
			if runtime.GOOS == "darwin" {
				gamePIDs = runningGamePIDs(versionDir, gamePIDs)
				running = len(gamePIDs) != 0
			} else {
				running = isGameRunning(versionDir)
			}
			if !running {
				discord.SetLauncherIdle()

				switch config.GetOnGameExit() {
				case config.OnGameExitClose:
					QuitLauncher()
				case config.OnGameExitKeep:
					// leave the launcher where it is
				default: // config.OnGameExitReopen
					if !userHidLauncher.Load() {
						RestoreLauncherWindow()
					}
				}
				return
			}
		}
	}
}

// Check identified Wine processes with a syscall. Rediscover the instance
// only after those processes exit, in case the game restarted or was relaunched.
func runningGamePIDs(versionDir string, pids map[uint32]struct{}) map[uint32]struct{} {
	for pid := range pids {
		if !isProcessAlive(pid) {
			delete(pids, pid)
		}
	}
	if len(pids) == 0 {
		return gameProcessIDs(versionDir)
	}
	return pids
}

// GetMainWindow returns the launcher window, or nil while it does not exist
// yet: a monitor started from the single-instance pipe can run before the
// window is created.
func GetMainWindow() application.Window {
	app := application.Get()
	if app == nil || app.Window == nil {
		return nil
	}
	w, ok := app.Window.GetByName("main")
	if !ok {
		return nil
	}
	return w
}

// MarkLauncherHiddenByUser records that the user themselves sent the launcher
// to the tray. A finishing game must not drag it back out, which would override
// an explicit decision and cover whatever the user moved on to.
func MarkLauncherHiddenByUser() {
	userHidLauncher.Store(true)
}

// RestoreLauncherWindow brings the launcher back to the foreground, keeping
// whatever size state it had. UnMinimise is the only restore step: Restore and
// the raw SW_RESTORE both drop a maximised window back to its pre-maximised
// size, so a maximised launcher would shrink on every game exit and tray click.
func RestoreLauncherWindow() {
	userHidLauncher.Store(false)

	w := GetMainWindow()
	if w == nil {
		return
	}
	w.Show()
	w.UnMinimise()
	w.Focus()
}
