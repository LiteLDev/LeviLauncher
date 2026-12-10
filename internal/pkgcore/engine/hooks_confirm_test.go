package engine

import (
	"context"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// confirmWith makes the engine answer hook confirmations with yes, counting
// the questions and recording the packages asked about.
func (h *harness) confirmWith(yes bool) (asked *[][]HookConfirmation) {
	asked = &[][]HookConfirmation{}
	h.e.opts.ConfirmHooks = func(_ context.Context, p []HookConfirmation) (bool, error) {
		*asked = append(*asked, p)
		return yes, nil
	}
	return asked
}

func TestHooksConfirmedOnceThenRecorded(t *testing.T) {
	h := newHarness(t)
	hooks := `"hooks": { "pre_install": [ "check" ], "post_uninstall": [ "bye" ] }`
	h.addEmptyLib(hooks)
	asked := h.confirmWith(true)

	h.must(h.install(libID))
	if len(*asked) != 1 || len((*asked)[0]) != 1 || h.ran("check") != 1 {
		t.Fatalf("asked %v, ran check %d", *asked, h.ran("check"))
	}
	got := (*asked)[0][0]
	if got.Identity != libID || got.Uninstall || len(got.Commands) != 2 ||
		got.Commands[0] != "pre_install: check" || got.Commands[1] != "post_uninstall: bye" {
		t.Fatalf("asked about %+v", got)
	}
	want := pkgmodel.HooksHash(pkgmodel.Hooks{PreInstall: []string{"check"}, PostUninstall: []string{"bye"}})
	if c := h.lock().Packages[0].HooksConfirmed; c != want {
		t.Fatalf("hooks_confirmed = %q, want %q", c, want)
	}

	// Recorded: uninstalling runs post_uninstall without asking again.
	h.restart()
	asked = h.confirmWith(false)
	h.must(h.uninstall(libID))
	if len(*asked) != 0 || h.ran("bye") != 1 {
		t.Fatalf("asked %v, ran bye %d", *asked, h.ran("bye"))
	}
}

func TestHooksDeclinedSkipsThemAndRecordsNothing(t *testing.T) {
	h := newHarness(t)
	h.addEmptyLib(`"hooks": { "pre_install": [ "check" ] }`)
	asked := h.confirmWith(false)

	h.must(h.install(libID))
	if len(*asked) != 1 || h.ran("check") != 0 || len(h.lock().Packages) != 1 {
		t.Fatalf("asked %v, ran %d", *asked, h.ran("check"))
	}
	if c := h.lock().Packages[0].HooksConfirmed; c != "" {
		t.Fatalf("hooks_confirmed = %q after no", c)
	}
}

func TestHooksIgnoredAsksNothing(t *testing.T) {
	h := newHarness(t)
	h.addEmptyLib(`"hooks": { "pre_install": [ "check" ] }`)
	asked := h.confirmWith(true)

	h.must(h.e.Install(context.Background(), []string{libID}, false, true, false))
	if len(*asked) != 0 || h.ran("check") != 0 || h.lock().Packages[0].HooksConfirmed != "" {
		t.Fatalf("asked %v", *asked)
	}
}

func TestHooksDryRunAsksNothing(t *testing.T) {
	h := newHarness(t)
	h.addEmptyLib(`"hooks": { "pre_install": [ "check" ] }`)
	asked := h.confirmWith(true)

	h.must(h.e.Install(context.Background(), []string{libID}, true, false, false))
	if len(*asked) != 0 || h.ran("check") != 0 {
		t.Fatalf("asked %v", *asked)
	}
}

func TestPackageWithoutHooksAsksNothing(t *testing.T) {
	h := newHarness(t)
	h.addEmptyLib(`"preserve": []`)
	asked := h.confirmWith(false)
	h.must(h.install(libID))
	if len(*asked) != 0 || h.lock().Packages[0].HooksConfirmed != "" {
		t.Fatalf("asked %v", *asked)
	}
}
