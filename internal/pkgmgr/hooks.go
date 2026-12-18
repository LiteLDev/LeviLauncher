package pkgmgr

import (
	"context"

	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/config"
)

// HookConfirmation is a package whose hook commands need the user's
// confirmation before they run.
type HookConfirmation struct {
	Identity  string   `json:"identity"`
	Version   string   `json:"version"`
	Uninstall bool     `json:"uninstall"`
	Commands  []string `json:"commands"`
}

// ConfirmHooksFunc asks the user, once for all the packages, whether to run
// their hook commands.
type ConfirmHooksFunc func(ctx context.Context, packages []HookConfirmation) (bool, error)

// HookPolicy is how one package operation treats hook commands, as lip's
// --no-hooks and --yes do.
type HookPolicy struct {
	// NoHooks runs no hook command (--no-hooks), whatever run_hooks says.
	NoHooks bool
	// Confirm asks about the hook commands that need a confirmation; nil is
	// ConfirmHooksUI. A command given --yes passes one that answers yes.
	Confirm ConfirmHooksFunc
}

type hookPolicyKey struct{}

// WithHookPolicy returns ctx carrying p for the package operations run with it.
func WithHookPolicy(ctx context.Context, p HookPolicy) context.Context {
	return context.WithValue(ctx, hookPolicyKey{}, p)
}

func hookPolicyOf(ctx context.Context) HookPolicy {
	if ctx == nil {
		return HookPolicy{}
	}
	p, _ := ctx.Value(hookPolicyKey{}).(HookPolicy)
	return p
}

// ConfirmHooksUI asks the launcher window's user about hook commands; set by
// the app (internal/app). nil, as in tests and without a window, answers yes,
// as lip does without a terminal.
var ConfirmHooksUI ConfirmHooksFunc

// runHooksSetting is config.GetRunHooks; replaced in tests.
var runHooksSetting = config.GetRunHooks

// skipHooks reports whether an operation runs no hook command: run_hooks is
// off, or the caller passed --no-hooks.
func skipHooks(ctx context.Context) bool {
	return hookPolicyOf(ctx).NoHooks || !runHooksSetting()
}

type launcherConfirmer struct {
	hooks ConfirmHooksFunc
}

func (c launcherConfirmer) ConfirmHooks(ctx context.Context, packages []host.HookConfirmation) (bool, error) {
	if c.hooks == nil {
		return true, nil
	}
	out := make([]HookConfirmation, len(packages))
	for i, p := range packages {
		out[i] = HookConfirmation{
			Identity:  p.Identity,
			Version:   p.Version,
			Uninstall: p.Uninstall,
			Commands:  p.Commands,
		}
	}
	return c.hooks(ctx, out)
}

func (c launcherConfirmer) ConfirmGame(_ context.Context, _ *versions.GameVersion, _ versions.GameVersion) (bool, error) {
	// Client game installs/upgrades are orchestrated by the launcher UI/CLI,
	// never silently by the package engine.
	return false, nil
}

// confirmerFor builds the host.Confirmer for an operation run with ctx.
func confirmerFor(ctx context.Context) host.Confirmer {
	confirm := hookPolicyOf(ctx).Confirm
	if confirm == nil {
		confirm = ConfirmHooksUI
	}
	return launcherConfirmer{hooks: confirm}
}
