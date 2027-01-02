package pkgmgr

import (
	"context"
	"testing"
)

func TestHookPolicy(t *testing.T) {
	oldUI := ConfirmHooksUI
	t.Cleanup(func() { ConfirmHooksUI = oldUI })
	ConfirmHooksUI = nil

	ctx := context.Background()
	if hookPolicyOf(ctx).NoHooks {
		t.Fatal("default: hooks run")
	}
	if yes, err := confirmerFor(ctx).ConfirmHooks(ctx, nil); err != nil || !yes {
		t.Fatalf("default confirmer = %v, %v; want true, nil", yes, err)
	}
	if !hookPolicyOf(WithHookPolicy(ctx, HookPolicy{NoHooks: true})).NoHooks {
		t.Fatal("--no-hooks")
	}
	asked := 0
	ConfirmHooksUI = func(context.Context, []HookConfirmation) (bool, error) { asked++; return false, nil }
	if yes, _ := confirmerFor(ctx).ConfirmHooks(ctx, nil); yes || asked != 1 {
		t.Fatal("window confirmation not used")
	}
	cli := WithHookPolicy(ctx, HookPolicy{Confirm: func(context.Context, []HookConfirmation) (bool, error) { return true, nil }})
	if yes, _ := confirmerFor(cli).ConfirmHooks(cli, nil); !yes || asked != 1 {
		t.Fatal("the caller's confirmation wins")
	}
}

func TestWindowConfirmHooksWaitsForTheAnswer(t *testing.T) {
	var got PackageHooksConfirmEvent
	old := emitEvent
	t.Cleanup(func() { emitEvent = old })
	emitEvent = func(event string, data any) {
		if event == EventPackageHooksConfirm {
			got = data.(PackageHooksConfirmEvent)
			go AnswerHooksConfirmation(got.RequestID, true)
		}
	}
	yes, err := WindowConfirmHooks(context.Background(), []HookConfirmation{{Identity: "github.com/a/b"}})
	if err != nil || !yes || got.Packages[0].Identity != "github.com/a/b" {
		t.Fatalf("yes=%v err=%v event=%+v", yes, err, got)
	}
	if AnswerHooksConfirmation(got.RequestID, true) {
		t.Fatal("answered twice")
	}
	ctx, cancel := context.WithCancel(context.Background())
	emitEvent = func(string, any) { cancel() }
	if _, err := WindowConfirmHooks(ctx, nil); err == nil {
		t.Fatal("cancelled wait returned no error")
	}
}
