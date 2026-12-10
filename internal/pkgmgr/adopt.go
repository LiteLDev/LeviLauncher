package pkgmgr

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/engine"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/install"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/localcontent"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgfile"
)

// HostPlatform is the platform the launcher installs packages for (a .NET
// runtime identifier): the platform of the client entries of the content
// packages it makes for a workspace without a state file.
func HostPlatform() string {
	options := engine.Options{}
	configureHostEngine(&options)
	if options.Platform != "" {
		return options.Platform
	}
	return engine.CurrentPlatform()
}

// WorkspacePlatform is the platform of the workspace workDir: the one its
// state file records, else HostPlatform.
func WorkspacePlatform(workDir string) string {
	if lf, ok, err := pkgfile.LoadWorkspace(workDir); err == nil && ok && lf.Platform != "" {
		return lf.Platform
	}
	return HostPlatform()
}

// adopted are the workspaces adopted once since the launcher started
// (AdoptContentOnce).
var adopted sync.Map

// AdoptContentOnce adopts the content of an instance that no package owns
// (localcontent.Adopt) the first time the launcher opens it; later calls do
// nothing, as every package operation adopts first anyway. It does not wait
// for an operation that holds the instance: a later call tries again.
// Failures are logged and skipped.
func AdoptContentOnce(ctx context.Context, workDir string) {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return
	}
	key := dirLockKey(dir)
	if _, done := adopted.LoadOrStore(key, true); done {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	wait, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if !adoptContent(wait, dir) {
		adopted.Delete(key)
	}
}

// AdoptContent adopts the content of an instance that no package owns
// (localcontent.Adopt), holding the lock of the instance. Failures are
// logged and skipped.
func AdoptContent(ctx context.Context, workDir string) {
	dir, err := resolveWorkDir(workDir)
	if err != nil {
		return
	}
	ctx, cancel := normalizeCtx(ctx)
	defer cancel()
	adoptContent(ctx, dir)
}

// adoptContent adopts with the lock of the instance; false when it could
// not take it.
func adoptContent(ctx context.Context, dir string) bool {
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return false
	}
	defer unlock()
	if _, err := migrateWorkspaceState(dir); err != nil {
		log.Printf("pkg adopt: %s: %v", dir, err)
		return true
	}
	adoptLocked(dir, func(msg string) { log.Printf("pkg adopt: %s", msg) })
	return true
}

// adoptLocked is AdoptContent with the lock of the instance held.
func adoptLocked(dir string, logf func(string)) {
	var layout *install.BedrockLayout
	if BedrockLayoutFor != nil {
		layout = BedrockLayoutFor(dir, "")
	}
	if _, err := localcontent.Adopt(dir, layout, WorkspacePlatform(dir), logf); err != nil {
		log.Printf("pkg adopt: %s: %v", dir, err)
	}
}
