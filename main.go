//go:build windows

package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	win "golang.org/x/sys/windows"
	"gopkg.in/natefinch/npipe.v2"

	"github.com/joho/godotenv"
	"github.com/liteldev/LeviLauncher/internal/app"
	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/cli"
	"github.com/liteldev/LeviLauncher/internal/config"
	"github.com/liteldev/LeviLauncher/internal/deeplink"
	"github.com/liteldev/LeviLauncher/internal/discord"
	"github.com/liteldev/LeviLauncher/internal/launch"

	"github.com/liteldev/LeviLauncher/internal/oslang"

	"github.com/liteldev/LeviLauncher/internal/processinfo"
	"github.com/liteldev/LeviLauncher/internal/storage"
	"github.com/liteldev/LeviLauncher/internal/tray"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/update"
	"github.com/liteldev/LeviLauncher/internal/vcruntime"
	"github.com/liteldev/LeviLauncher/internal/versionlaunch"
	"github.com/liteldev/LeviLauncher/internal/webview2runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var appIcon []byte

var singleInstanceGuard win.Handle

const singleInstancePipe = `\\.\pipe\LeviLauncher_SingleInstance_Pipe`

const (
	ATTACH_PARENT_PROCESS = ^uint32(0)
	CP_UTF8               = 65001
	SW_SHOW               = 5
	SW_RESTORE            = 9
	MB_OK                 = 0x00000000
	MB_ICONERROR          = 0x00000010
	minWindowWidth        = minLauncherWindowWidth
	minWindowHeight       = minLauncherWindowHeight
	defaultWindowWidth    = 1024
	defaultWindowHeight   = 640
)

var (
	kernel32                = win.NewLazySystemDLL("kernel32.dll")
	procAttachConsole       = kernel32.NewProc("AttachConsole")
	procAllocConsole        = kernel32.NewProc("AllocConsole")
	procSetConsoleOutputCP  = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleCP        = kernel32.NewProc("SetConsoleCP")
	user32                  = win.NewLazySystemDLL("user32.dll")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
)

type startupLogger struct {
	start time.Time
}

func newStartupLogger(start time.Time) *startupLogger {
	if start.IsZero() {
		start = time.Now()
	}
	return &startupLogger{start: start}
}

func (s *startupLogger) Mark(phase string) {
	log.Printf("[startup] %s (+%dms)", phase, time.Since(s.start).Milliseconds())
}

type startupDiagnostics struct {
	logPath         string
	logFile         *os.File
	logger          *slog.Logger
	debugMode       bool
	reportOnce      sync.Once
	startupComplete atomic.Bool
	showDialog      func(title string, message string)
}

func initStartupDiagnostics(debugMode bool) *startupDiagnostics {
	logPath := apppath.StartupLogPath()
	writers := []io.Writer{}

	var logFile *os.File
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|rotateStartupLogs(logPath), 0o644)
	if err == nil {
		logFile = file
		writers = append(writers, file)
	}
	if debugMode {
		writers = append(writers, os.Stderr)
	}
	if len(writers) == 0 {
		writers = append(writers, io.Discard)
	}

	logWriter := io.MultiWriter(writers...)
	log.SetOutput(logWriter)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	diag := &startupDiagnostics{
		logPath:    logPath,
		logFile:    logFile,
		logger:     slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: slog.LevelDebug})),
		debugMode:  debugMode,
		showDialog: showStartupFailureDialog,
	}

	if err != nil {
		log.Printf("[startup] failed to open startup log %s: %v", logPath, err)
	} else {
		log.Printf("[startup] startup log path: %s", logPath)
	}

	return diag
}

// startupLogsKept is how many startup logs are kept: startup.log and
// startup.1.log up to startup.4.log, the oldest last.
const startupLogsKept = 5

// rotateStartupLogs shifts the previous startup logs and returns the open
// flag for the new one. When startup.log is still open in a running instance,
// it is not rotated and is appended to rather than truncated.
func rotateStartupLogs(logPath string) int {
	ext := filepath.Ext(logPath)
	stem := strings.TrimSuffix(logPath, ext)
	numbered := func(i int) string { return fmt.Sprintf("%s.%d%s", stem, i, ext) }
	if _, err := os.Stat(logPath); err != nil {
		return os.O_TRUNC
	}
	_ = os.Remove(numbered(startupLogsKept - 1))
	for i := startupLogsKept - 2; i >= 1; i-- {
		_ = os.Rename(numbered(i), numbered(i+1))
	}
	if err := os.Rename(logPath, numbered(1)); err != nil {
		return os.O_APPEND
	}
	return os.O_TRUNC
}

func (s *startupDiagnostics) Logger() *slog.Logger {
	if s == nil {
		return nil
	}
	return s.logger
}

func (s *startupDiagnostics) Close() {
	if s == nil || s.logFile == nil {
		return
	}
	_ = s.logFile.Sync()
	_ = s.logFile.Close()
}

func (s *startupDiagnostics) flush() {
	if s == nil || s.logFile == nil {
		return
	}
	_ = s.logFile.Sync()
}

func (s *startupDiagnostics) MarkStartupComplete() {
	if s == nil {
		return
	}
	s.startupComplete.Store(true)
}

func (s *startupDiagnostics) HandleError(source string, err error) {
	if err == nil {
		return
	}
	s.logError(source, err)
	if s == nil || s.startupComplete.Load() {
		s.flush()
		return
	}
	s.reportOnce.Do(func() {
		if s.showDialog == nil {
			s.flush()
			return
		}
		s.flush()
		s.showDialog(startupFailureDialogTitle(), buildStartupFailureDialogMessage(s.logPath, s.debugMode))
		s.flush()
	})
}

func (s *startupDiagnostics) HandlePanic(source string, err error, stackTrace string) {
	if err == nil {
		err = fmt.Errorf("unknown panic")
	}
	if strings.TrimSpace(stackTrace) == "" {
		stackTrace = string(debug.Stack())
	}
	log.Printf("[startup] panic in %s: %v", source, err)
	if strings.TrimSpace(stackTrace) != "" {
		log.Printf("[startup] panic stack trace:\n%s", stackTrace)
	}
	s.flush()
	if s == nil || s.startupComplete.Load() {
		return
	}
	s.reportOnce.Do(func() {
		if s.showDialog != nil {
			s.showDialog(startupFailureDialogTitle(), buildStartupFailureDialogMessage(s.logPath, s.debugMode))
		}
		s.flush()
	})
}

func (s *startupDiagnostics) logError(source string, err error) {
	if err == nil {
		return
	}
	if strings.TrimSpace(source) == "" {
		log.Printf("[startup] error: %v", err)
		return
	}
	log.Printf("[startup] %s: %v", source, err)
}

func startupFailureDialogTitle() string {
	if oslang.IsChineseUI() {
		return "LeviLauncher - 启动失败"
	}
	return "LeviLauncher - Startup Failed"
}

func buildStartupFailureDialogMessage(logPath string, debugMode bool) string {
	if strings.TrimSpace(logPath) == "" {
		logPath = "Unavailable"
	}
	if debugMode {
		if oslang.IsChineseUI() {
			return fmt.Sprintf(
				"LeviLauncher 启动失败。\n\n调试模式已启用。请复制当前控制台输出，并在提交 GitHub issue 时附上 startup.log。\n\n日志路径:\n%s",
				logPath,
			)
		}
		return fmt.Sprintf(
			"LeviLauncher failed to start.\n\nDebug mode is enabled. Please copy the current console output and attach startup.log when opening a GitHub issue.\n\nLog path:\n%s",
			logPath,
		)
	}
	if oslang.IsChineseUI() {
		return "LeviLauncher 启动失败。\n\n请从 PowerShell 或 Windows Terminal 使用 --debug 重新启动，以捕获控制台日志。\n\n命令行示例:\n.\\LeviLauncher.exe --debug\n\n也可以在快捷方式目标末尾追加 --debug。支持参数: debug, --debug, -debug, /debug。\n\n如果仍然失败，请在 GitHub issue 中附上控制台输出。"
	}
	return "LeviLauncher failed to start.\n\nRestart it from PowerShell or Windows Terminal with --debug to capture console logs.\n\nCommand-line example:\n.\\LeviLauncher.exe --debug\n\nYou can also append --debug to the shortcut Target. Supported arguments: debug, --debug, -debug, /debug.\n\nIf it still fails, attach the console output when opening a GitHub issue."
}

func panicErrorValue(v any) error {
	if err, ok := v.(error); ok {
		return err
	}
	return fmt.Errorf("%v", v)
}

func showStartupFailureDialog(title string, message string) {
	titlePtr, err := win.UTF16PtrFromString(title)
	if err != nil {
		log.Printf("[startup] failed to encode error dialog title: %v", err)
		return
	}
	messagePtr, err := win.UTF16PtrFromString(message)
	if err != nil {
		log.Printf("[startup] failed to encode error dialog message: %v", err)
		return
	}
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(messagePtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(MB_OK|MB_ICONERROR),
	)
}

// focusExistingWindow is the fallback for when the running launcher has not
// opened its pipe yet. SW_RESTORE is reserved for a minimised window: on a
// maximised one it would drop the window back to its pre-maximised size.
func focusExistingWindow() {
	var hwnd uintptr
	for _, windowTitle := range []string{"LeviLauncher", "LeviLauncher [Administrator]"} {
		title, _ := win.UTF16PtrFromString(windowTitle)
		hwnd, _, _ = procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
		if hwnd != 0 {
			break
		}
	}
	if hwnd == 0 {
		return
	}
	showCmd := SW_SHOW
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		showCmd = SW_RESTORE
	}
	_, _, _ = procShowWindow.Call(hwnd, uintptr(showCmd))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
}

func isDebugArg(arg string) bool {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "debug", "-debug", "--debug", "/debug":
		return true
	default:
		return false
	}
}

func isDebugModeRequested(args []string) bool {
	for _, arg := range args {
		if isDebugArg(arg) {
			return true
		}
	}
	return false
}

func attachOrAllocateConsole() error {
	r1, _, attachErr := procAttachConsole.Call(uintptr(ATTACH_PARENT_PROCESS))
	if r1 != 0 || attachErr == win.ERROR_ACCESS_DENIED {
		return nil
	}

	r1, _, allocErr := procAllocConsole.Call()
	if r1 != 0 {
		return nil
	}

	return fmt.Errorf("AttachConsole failed: %v; AllocConsole failed: %v", attachErr, allocErr)
}

func redirectStandardStreamsToConsole() error {
	stdout, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open CONOUT$ for stdout: %w", err)
	}
	stderr, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		_ = stdout.Close()
		return fmt.Errorf("open CONOUT$ for stderr: %w", err)
	}
	if stdin, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = stdin
		_ = win.SetStdHandle(win.STD_INPUT_HANDLE, win.Handle(stdin.Fd()))
		win.Stdin = win.Handle(stdin.Fd())
	}

	os.Stdout = stdout
	os.Stderr = stderr
	_ = win.SetStdHandle(win.STD_OUTPUT_HANDLE, win.Handle(stdout.Fd()))
	_ = win.SetStdHandle(win.STD_ERROR_HANDLE, win.Handle(stderr.Fd()))
	win.Stdout = win.Handle(stdout.Fd())
	win.Stderr = win.Handle(stderr.Fd())
	log.SetOutput(os.Stderr)
	return nil
}

func enableDebugConsole() error {
	if err := attachOrAllocateConsole(); err != nil {
		return err
	}
	_, _, _ = procSetConsoleOutputCP.Call(uintptr(CP_UTF8))
	_, _, _ = procSetConsoleCP.Call(uintptr(CP_UTF8))
	return redirectStandardStreamsToConsole()
}

func parseArgs() (initialURL string, autoLaunchVersion string, waitForPreviousInstance bool, debugMode bool) {
	initialURL = "/"
	debugMode = isDebugModeRequested(os.Args[1:])
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "--self-update=") {
			initialURL = "/#/updating"
			// ShellExecute can start the elevated process before its caller exits.
			// Treat this as a handoff, just like the restart after installation.
			waitForPreviousInstance = true
			continue
		}
		if arg == "--post-update-restart" {
			waitForPreviousInstance = true
			continue
		}
		if strings.HasPrefix(arg, "--launch=") {
			v := strings.TrimSpace(strings.TrimPrefix(arg, "--launch="))
			v = strings.Trim(v, `"'`)
			autoLaunchVersion = v
		}
	}
	return initialURL, autoLaunchVersion, waitForPreviousInstance, debugMode
}

// deepLinkFromArgs returns the levimc:// link the launcher was started
// with (Windows passes it as "%1"), or nil when there is none or it is not a
// valid link; err explains a rejected one.
func deepLinkFromArgs(args []string) (*deeplink.Request, error) {
	raw, ok := deeplink.FromArgs(args)
	if !ok {
		return nil, nil
	}
	r, err := deeplink.Parse(raw)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// singleInstanceCommand is the pipe line sent to the running launcher: a
// link to open, else a version to launch, else just a focus request. The
// link is sent in its canonical form, which holds no tab or line break.
func singleInstanceCommand(version string, link *deeplink.Request) string {
	if link != nil {
		return "uri\t" + link.String() + "\n"
	}
	if v := strings.TrimSpace(version); v != "" {
		return "launch\t" + v + "\n"
	}
	return "focus\t1\n"
}

// sendToExistingInstance hands the command line over to the launcher that
// already holds the single-instance mutex. Going through the pipe lets that
// process act on its own window handle instead of this one guessing at it.
func sendToExistingInstance(command string) bool {
	for i := 0; i < 8; i++ {
		conn, err := npipe.DialTimeout(singleInstancePipe, 200*time.Millisecond)
		if err == nil && conn != nil {
			func() {
				defer conn.Close()
				_, _ = conn.Write([]byte(command))
			}()
			return true
		}
		time.Sleep(120 * time.Millisecond)
	}
	return false
}

// singleInstanceActions carries out the pipe commands of a second launcher.
type singleInstanceActions struct {
	focus  func()
	launch func(name string)
	links  *deeplink.Inbox
}

// handle carries out one "<command>\t<payload>" line. Anyone on the machine
// can write to the pipe, so every payload is validated here.
func (a singleInstanceActions) handle(line string) {
	cmd, payload, ok := strings.Cut(strings.TrimSpace(line), "\t")
	if !ok {
		return
	}
	payload = strings.TrimSpace(payload)
	switch strings.TrimSpace(cmd) {
	case "focus":
		a.focus()
	case "uri":
		// A link only opens the mod's page (and brings the window up);
		// installing still needs the user's confirmation there.
		if _, err := a.links.DeliverRaw(payload); err != nil {
			log.Printf("Rejected single-instance uri payload: %v", err)
		}
	case "files":
		var files []string
		if json.Unmarshal([]byte(payload), &files) == nil {
			app.QueueContentFiles(files)
		}
	case "launch":
		if payload == "" {
			return
		}
		if errCode := versionlaunch.ValidateLaunchName(payload); errCode != "" {
			log.Printf("Rejected single-instance launch payload %q: %s", payload, errCode)
			return
		}
		a.launch(payload)
	}
}

func startSingleInstanceServer(versionService *app.VersionService) {
	ln, err := npipe.Listen(singleInstancePipe)
	if err != nil {
		return
	}
	actions := singleInstanceActions{
		focus: func() { go launch.RestoreLauncherWindow() },
		launch: func(name string) {
			go func() { _ = versionService.LaunchVersionByNameForce(name) }()
		},
		links: deeplink.Default,
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				s := bufio.NewScanner(c)
				for s.Scan() {
					actions.handle(s.Text())
				}
			}(conn)
		}
	}()
}

func ensureSingleInstance(autoLaunchVersion string, link *deeplink.Request, waitForPreviousInstance bool, files []string) (bool, error) {
	var wait time.Duration
	if waitForPreviousInstance {
		wait = 30 * time.Second
		log.Printf("[startup] update handoff: waiting up to %s for the previous instance to exit", wait)
	}
	h, err := acquireSingleInstanceMutex("Global\\LeviLauncher_SingleInstance", wait)
	if err == win.ERROR_ALREADY_EXISTS {
		if waitForPreviousInstance {
			return false, fmt.Errorf("update handoff timed out after %s: the previous launcher instance is still running", wait)
		}
		command := singleInstanceCommand(autoLaunchVersion, link)
		if len(files) > 0 {
			payload, _ := json.Marshal(files)
			command = "files\t" + string(payload) + "\n"
		}
		if !sendToExistingInstance(command) {
			if len(files) > 0 {
				log.Printf("[startup] the running launcher did not receive the files")
			} else if link != nil {
				log.Printf("[startup] the running launcher did not take the link %s", link)
			}
			focusExistingWindow()
		}
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("acquire launcher single-instance mutex: %w", err)
	}
	singleInstanceGuard = h
	if waitForPreviousInstance {
		log.Printf("[startup] update handoff: acquired the single-instance mutex")
	}
	return true, nil
}

func launcherWindowTitle() string {
	if processinfo.IsElevated() {
		return "LeviLauncher [Administrator]"
	}
	return "LeviLauncher"
}

func main() {
	// A command turns the launcher into a command-line tool; no arguments
	// and the window's own switches open the GUI.
	contentFiles := app.ContentFileArgs(os.Args[1:])
	if len(contentFiles) != len(os.Args[1:]) {
		contentFiles = nil
		if cli.Wants(os.Args[1:]) {
			os.Exit(cli.Run(os.Args[1:]))
		}
	}

	processStart := time.Now()
	initialURL, autoLaunchVersion, waitForPreviousInstance, debugMode := parseArgs()
	var debugConsoleErr error
	if debugMode {
		debugConsoleErr = enableDebugConsole()
		log.SetFlags(log.LstdFlags | log.Lmicroseconds)
		if debugConsoleErr == nil {
			log.Printf("[startup] debug console enabled")
		}
	}

	diagnostics := initStartupDiagnostics(debugMode)
	defer diagnostics.Close()
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnostics.HandlePanic("main", panicErrorValue(recovered), string(debug.Stack()))
			os.Exit(2)
		}
	}()

	startup := newStartupLogger(processStart)
	startup.Mark("process start")
	if debugMode {
		if debugConsoleErr != nil {
			log.Printf("[startup] debug console setup failed: %v", debugConsoleErr)
		} else {
			log.Printf("[startup] debug mode requested")
		}
	}

	webView2ConfigPath := webview2runtime.DefaultStartupConfigPath()
	webView2Options, err := webview2runtime.ResolveStartupOptions(os.Args[1:], webView2ConfigPath)
	if err != nil {
		log.Printf("[startup] WebView2 runtime configuration failed: %v", err)
		webview2runtime.ShowStartupConfigurationError(webView2ConfigPath, err)
		return
	}
	if webView2Options.BrowserExecutableFolder == "" {
		log.Printf("[startup] WebView2 runtime source: %s", webView2Options.Source)
	} else {
		log.Printf(
			"[startup] WebView2 runtime source: %s; path: %s",
			webView2Options.Source,
			webView2Options.BrowserExecutableFolder,
		)
	}

	_ = godotenv.Load()

	deepLink, deepLinkErr := deepLinkFromArgs(os.Args[1:])
	if deepLinkErr != nil {
		log.Printf("[startup] ignored the levimc:// link: %v", deepLinkErr)
	}
	if deepLink != nil && deeplink.Default.HandOff(*deepLink) {
		// A link of the server went to lip; the launcher has nothing to do.
		log.Printf("[startup] handed %s to lip", deepLink)
		return
	}
	if deepLink != nil {
		// A link opens the window on the mod's page; it never starts a game.
		autoLaunchVersion = ""
	}

	isFirstInstance, err := ensureSingleInstance(autoLaunchVersion, deepLink, waitForPreviousInstance, contentFiles)
	if err != nil {
		diagnostics.HandleError("single-instance startup failed", err)
		return
	}
	if !isFirstInstance {
		return
	}
	defer win.CloseHandle(singleInstanceGuard)
	// Decide the storage layout, migrating the legacy one, before anything
	// reads config.json or the data root.
	switch outcome, err := storage.Prepare(); {
	case err != nil && outcome == storage.Current:
		diagnostics.HandleError("storage migration could not be undone", err)
		return
	case outcome == storage.Legacy:
		log.Printf("[startup] storage migration deferred, running on the legacy layout %s: %v", apppath.LegacyMode(), err)
	case outcome == storage.Deferred:
		log.Printf("[startup] storage migration of legacy data deferred to the next start: %v", err)
	case outcome == storage.Migrated:
		log.Printf("[startup] storage migrated from the legacy layout")
	}
	if err := apppath.EnsureDirs(); err != nil {
		diagnostics.HandleError("failed to create the launcher directories", err)
		return
	}
	startup.Mark("storage ready")
	c, err := config.Load()
	if err != nil {
		diagnostics.HandleError("config.Load failed", err)
		return
	}
	update.Init()
	startup.Mark("config loaded")
	// The runtimes are checked once the layout is decided: a redistributable
	// they download goes to the data root's Cache\Installers.
	if !vcruntime.EnsureStartupInteractive(context.Background()) {
		startup.Mark("VC runtime unavailable")
		return
	}
	startup.Mark("VC runtime ready")
	if !webview2runtime.EnsureStartupInteractive(
		context.Background(),
		webView2Options.BrowserExecutableFolder,
	) {
		startup.Mark("WebView2 runtime unavailable")
		return
	}
	startup.Mark("WebView2 runtime ready")

	mc := app.NewMinecraft()
	contentService := app.NewContentService(mc)
	modsService := app.NewModsService(mc)
	userService := app.NewUserService(mc)
	versionService := app.NewVersionService(mc)
	if deepLink != nil {
		// Kept for the frontend to take once it has loaded; the service's
		// notifier, set next, is for links that come over the pipe later.
		log.Printf("[startup] opening %s", deepLink)
		deeplink.Default.Deliver(*deepLink)
	}
	app.QueueContentFiles(contentFiles)
	deepLinkService := app.NewDeepLinkService()

	assets, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		diagnostics.HandleError("failed to load frontend assets", err)
		return
	}

	wailsApp := application.New(application.Options{
		Name:        "LeviLauncher",
		Description: "A Minecraft Launcher",
		Icon:        appIcon,
		Logger:      diagnostics.Logger(),
		LogLevel:    slog.LevelDebug,
		// Device-code sign-in waits for user interaction; installations can also
		// outlast the server's 30-second default response deadline.
		Server: application.ServerOptions{WriteTimeout: 30 * time.Minute},
		ErrorHandler: func(err error) {
			diagnostics.HandleError("Wails/WebView2 error", err)
		},
		PanicHandler: func(details *application.PanicDetails) {
			if details == nil {
				diagnostics.HandlePanic("Wails panic", fmt.Errorf("panic details unavailable"), "")
				os.Exit(2)
			}
			diagnostics.HandlePanic("Wails panic", details.Error, details.FullStackTrace)
			os.Exit(2)
		},
		Services: []application.Service{
			application.NewService(mc),
			application.NewService(contentService),
			application.NewService(modsService),
			application.NewService(app.NewImportService(mc)),
			application.NewService(userService),
			application.NewService(versionService),
			application.NewService(app.NewDiagnosticsService()),
			application.NewService(deepLinkService),
			application.NewService(app.FileOpens),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: mc.LocalImageMiddleware,
		},
		Windows: application.WindowsOptions{
			WebviewBrowserPath:  webView2Options.BrowserExecutableFolder,
			WebviewUserDataPath: apppath.WebView2Dir(),
		},
	})
	tray.Setup(wailsApp, appIcon)
	mc.StartupEssential()
	startSingleInstanceServer(versionService)

	if strings.TrimSpace(autoLaunchVersion) != "" && initialURL == "/" {
		_ = versionService.LaunchVersionByName(autoLaunchVersion)
		return
	}
	if initialURL == "/" {
		mc.RecordLauncherStart()
	}

	w := defaultWindowWidth
	h := defaultWindowHeight
	if c.WindowWidth > 0 {
		if c.WindowWidth < minWindowWidth {
			w = minWindowWidth
		} else {
			w = c.WindowWidth
		}
	}
	if c.WindowHeight > 0 {
		if c.WindowHeight < minWindowHeight {
			h = minWindowHeight
		} else {
			h = c.WindowHeight
		}
	}
	// A size that does not fit the screen (saved on a bigger one, or the
	// default on a small one) is shrunk to its work area.
	areaW, areaH := primaryWorkArea(wailsApp)
	w, h = fitSize(w, h, areaW, areaH)
	if c.WindowWidth == 0 || c.WindowHeight == 0 {
		_ = config.Update(func(c *config.AppConfig) {
			c.WindowWidth = w
			c.WindowHeight = h
		})
	}
	windows := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     launcherWindowTitle(),
		Width:     w,
		Height:    h,
		MinWidth:  minWindowWidth,
		MinHeight: minWindowHeight,
		Mac:       application.MacWindow{},
		Frameless: true,
		BackgroundColour: application.RGBA{
			Red:   248,
			Green: 250,
			Blue:  252,
			Alpha: 255,
		},
		URL:            initialURL,
		EnableFileDrop: true,
	})
	userService.Attach(windows)
	startup.Mark("window created")
	reapplyWindowMinConstraints := func() {
		windows.SetMinSize(minWindowWidth, minWindowHeight)
		currentW := windows.Width()
		currentH := windows.Height()
		targetW := currentW
		targetH := currentH
		if targetW > 0 && targetW < minWindowWidth {
			targetW = minWindowWidth
		}
		if targetH > 0 && targetH < minWindowHeight {
			targetH = minWindowHeight
		}
		if targetW != currentW || targetH != currentH {
			windows.SetSize(targetW, targetH)
		}
	}
	syncWindowResizeHandles := func() {
		isMaximised := windows.IsMaximised()
		windows.ExecJS(`if (window._wails && typeof window._wails.setResizable === "function") { window._wails.setResizable(` + strconv.FormatBool(!isMaximised) + `); }`)
		if !isMaximised {
			reapplyWindowMinConstraints()
		}
	}

	if strings.TrimSpace(autoLaunchVersion) != "" {
		go func() {
			_ = versionService.LaunchVersionByName(autoLaunchVersion)
		}()
	}

	windows.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		details := event.Context().DropTargetDetails()
		if len(files) > 0 {
			target := ""
			if details != nil {
				target = details.ElementID
			}
			windows.EmitEvent("files-dropped", types.FilesDroppedEvent{
				Files:  files,
				Target: target,
			})
		}
	})
	windows.OnWindowEvent(events.Common.WindowMaximise, func(_ *application.WindowEvent) {
		syncWindowResizeHandles()
	})
	windows.OnWindowEvent(events.Common.WindowUnMaximise, func(_ *application.WindowEvent) {
		syncWindowResizeHandles()
	})
	windows.OnWindowEvent(events.Common.WindowRestore, func(_ *application.WindowEvent) {
		syncWindowResizeHandles()
	})
	var deferredStartupOnce sync.Once
	windows.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(_ *application.WindowEvent) {
		diagnostics.MarkStartupComplete()
		syncWindowResizeHandles()
		deferredStartupOnce.Do(func() {
			fitWindowToScreen(windows)
			startup.Mark("webview navigation completed")
			go func() {
				startup.Mark("deferred startup started")
				var wg sync.WaitGroup

				wg.Add(1)
				go func() {
					defer wg.Done()
					mc.StartupDeferred()
				}()

				if !config.GetDiscordRPCDisabled() {
					wg.Add(1)
					go func() {
						defer wg.Done()
						discord.Init()
					}()
				}

				wg.Wait()
				startup.Mark("deferred startup finished")
			}()
		})
	})
	persistWindowSize := func() {
		// Width/Height report the current frame, which for a minimised,
		// maximised or fullscreen window is not the size to restore next
		// launch. Keep the last normal size in those states.
		if windows.IsMinimised() || windows.IsMaximised() || windows.IsFullscreen() {
			return
		}
		w := windows.Width()
		h := windows.Height()
		if w <= 0 || h <= 0 {
			return
		}
		if w < minWindowWidth {
			w = minWindowWidth
		}
		if h < minWindowHeight {
			h = minWindowHeight
		}

		if err := config.Update(func(c *config.AppConfig) {
			c.WindowWidth = w
			c.WindowHeight = h
		}); err != nil {
			log.Printf("failed to persist window size: %v", err)
		}
	}
	// Quitting never reaches the WindowClosing hook: Wails drops its window
	// registry before the close event is dispatched, so the hook is looked up
	// against an empty map. Shutdown tasks still run while the window is alive.
	wailsApp.OnShutdown(persistWindowSize)
	windows.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		persistWindowSize()

		if launch.QuitRequested() {
			return
		}
		// While the frontend reports a critical operation (install, update)
		// a taskbar close or Alt+F4 must not kill the launcher mid-write, so
		// hide to the tray instead; the tray menu still offers an explicit quit.
		if config.GetMinimizeToTray() || launch.CloseBlocked() {
			event.Cancel()
			windows.Hide()
			launch.MarkLauncherHiddenByUser()
		}
	})
	err = wailsApp.Run()

	if err != nil {
		diagnostics.HandleError("wailsApp.Run failed", err)
		return
	}

}
