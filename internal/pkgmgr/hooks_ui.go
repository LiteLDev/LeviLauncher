package pkgmgr

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
)

// EventPackageHooksConfirm asks the launcher window whether to run the hook
// commands of packages; the frontend answers with AnswerHooksConfirmation.
const EventPackageHooksConfirm = "package_hooks_confirm"

// PackageHooksConfirmEvent is the payload of EventPackageHooksConfirm.
type PackageHooksConfirmEvent struct {
	RequestID string             `json:"requestId"`
	Packages  []HookConfirmation `json:"packages"`
}

var (
	hookRequests   sync.Map // request id -> chan bool
	hookRequestSeq atomic.Uint64
)

// WindowConfirmHooks is a ConfirmHooksFunc that asks the launcher window: it
// emits EventPackageHooksConfirm and waits for AnswerHooksConfirmation. A
// cancelled operation stops waiting.
func WindowConfirmHooks(ctx context.Context, packages []HookConfirmation) (bool, error) {
	id := strconv.FormatUint(hookRequestSeq.Add(1), 10)
	answer := make(chan bool, 1)
	hookRequests.Store(id, answer)
	defer hookRequests.Delete(id)
	emitEvent(EventPackageHooksConfirm, PackageHooksConfirmEvent{RequestID: id, Packages: packages})
	select {
	case yes := <-answer:
		return yes, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// AnswerHooksConfirmation answers the request id of EventPackageHooksConfirm;
// false when no such request is waiting.
func AnswerHooksConfirmation(id string, yes bool) bool {
	v, ok := hookRequests.LoadAndDelete(id)
	if !ok {
		return false
	}
	v.(chan bool) <- yes
	return true
}
