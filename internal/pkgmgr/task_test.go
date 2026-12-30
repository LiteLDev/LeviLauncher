package pkgmgr

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/LiteLDev/lip/sdk/go/host"
)

type fakeProgressClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeProgressTimer
}

type fakeProgressTimer struct {
	due  time.Time
	f    func()
	done bool
}

func (c *fakeProgressClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func (c *fakeProgressClock) fireDue() {
	c.mu.Lock()
	var due []func()
	for _, tm := range c.timers {
		if !tm.done && !tm.due.After(c.now) {
			tm.done = true
			due = append(due, tm.f)
		}
	}
	c.mu.Unlock()
	for _, f := range due {
		f()
	}
}

func (c *fakeProgressClock) scheduled() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, tm := range c.timers {
		if !tm.done {
			n++
		}
	}
	return n
}

func useFakeProgressClock(t *testing.T) *fakeProgressClock {
	t.Helper()
	c := &fakeProgressClock{now: time.Unix(1700000000, 0)}
	oldNow, oldAfter := progressNow, progressAfterFunc
	progressNow = func() time.Time {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.now
	}
	progressAfterFunc = func(d time.Duration, f func()) func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		tm := &fakeProgressTimer{due: c.now.Add(d), f: f}
		c.timers = append(c.timers, tm)
		return func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			stopped := !tm.done
			tm.done = true
			return stopped
		}
	}
	t.Cleanup(func() { progressNow, progressAfterFunc = oldNow, oldAfter })
	return c
}

func progressEvents(t *testing.T, events []recordedEvent) []PackageTaskProgressEvent {
	t.Helper()
	var out []PackageTaskProgressEvent
	for _, ev := range events {
		if ev.name == EventPackageTaskProgress {
			out = append(out, ev.data.(PackageTaskProgressEvent))
		}
	}
	return out
}

func checkBar(t *testing.T, bar []PackageTaskProgressEvent) {
	t.Helper()
	if len(bar) == 0 {
		t.Fatal("bar has no updates")
	}
	for i, p := range bar {
		if p.ProgressID != bar[0].ProgressID {
			t.Fatalf("update %d has ID %q, want %q", i, p.ProgressID, bar[0].ProgressID)
		}
		if i > 0 && p.Current < bar[i-1].Current {
			t.Fatalf("update %d goes back: %d after %d", i, p.Current, bar[i-1].Current)
		}
		if p.Done != (i == len(bar)-1) {
			t.Fatalf("update %d Done=%v; want exactly one Done, last (%+v)", i, p.Done, bar)
		}
	}
}

func testTaskReporter(t *testing.T) (*taskReporter, *eventRecorder, *fakeProgressClock) {
	t.Helper()
	rec := recordEvents(t)
	clock := useFakeProgressClock(t)
	return newTaskReporter(newTaskMeta("Install", t.TempDir(), []string{"a@1.0.0"})), rec, clock
}

func TestStructuredProgressFields(t *testing.T) {
	r, rec, _ := testTaskReporter(t)
	pkg := "a@1.0.0"
	r.Progress(host.Progress{ID: "p1", Stage: host.StagePlace, Package: &pkg,
		Current: 1, Total: 4, Unit: host.UnitFiles})
	r.Progress(host.Progress{ID: "p2", Stage: host.StageResolve, Current: 7})
	r.Progress(host.Progress{ID: "p2", Stage: host.StageResolve, Current: 9, Done: true})

	got := progressEvents(t, rec.snapshot())
	if len(got) != 3 {
		t.Fatalf("got %d updates: %+v", len(got), got)
	}
	meta := r.meta
	for i, p := range got {
		if p.TaskID != meta.TaskID || p.Method != "Install" || p.Target != meta.Target || fmt.Sprint(p.Packages) != "[a@1.0.0]" {
			t.Fatalf("update %d has wrong task fields: %+v", i, p)
		}
	}
	place := got[0]
	if place.ProgressID != "p1" || place.Stage != "place" || place.Package != "a@1.0.0" ||
		place.Current != 1 || place.Total != 4 || place.Unit != "files" ||
		place.Percentage != 25 || place.Done || place.Indeterminate {
		t.Fatalf("unexpected place update: %+v", place)
	}
	if p := got[1]; p.Stage != "resolve" || p.Current != 7 || p.Total != 0 || !p.Indeterminate || p.Percentage != 0 || p.Done {
		t.Fatalf("unknown total must be indeterminate: %+v", p)
	}
	if p := got[2]; !p.Done || p.Indeterminate || p.Percentage != 100 {
		t.Fatalf("done bar with unknown total: %+v", p)
	}
}

func TestProgressThrottle(t *testing.T) {
	r, rec, clock := testTaskReporter(t)
	bar := func(cur, total int64) host.Progress {
		return host.Progress{ID: "b", Stage: host.StageDownload, Current: cur, Total: total, Unit: host.UnitBytes}
	}
	steps := []struct {
		p    host.Progress
		wait time.Duration
		sent bool
	}{
		{bar(0, 100), 0, true},
		{bar(10, 100), 10 * time.Millisecond, false},
		{bar(20, 100), 50 * time.Millisecond, false},
		{bar(30, 100), 40 * time.Millisecond, true},
		{bar(40, 100), 0, false},
		{bar(40, 200), 0, true},
		{bar(50, 200), 0, false},
		{host.Progress{ID: "b", Stage: host.StageExtract, Current: 60, Total: 200, Unit: host.UnitBytes}, 0, true},
		{host.Progress{ID: "b", Stage: host.StageExtract, Current: 70, Total: 200, Unit: host.UnitBytes}, 0, false},
		{host.Progress{ID: "b", Stage: host.StageExtract, Current: 200, Total: 200, Unit: host.UnitBytes}, 0, true},
		{host.Progress{ID: "b", Stage: host.StageExtract, Current: 200, Total: 200, Unit: host.UnitBytes, Done: true}, 0, true},
	}
	sent := 0
	for i, s := range steps {
		clock.advance(s.wait)
		r.Progress(s.p)
		got := progressEvents(t, rec.snapshot())
		if s.sent {
			sent++
		}
		if len(got) != sent {
			t.Fatalf("step %d: %d updates sent, want %d", i, len(got), sent)
		}
		if s.sent && got[len(got)-1].Current != s.p.Current {
			t.Fatalf("step %d sent %+v, want Current %d", i, got[len(got)-1], s.p.Current)
		}
	}
	checkBar(t, progressEvents(t, rec.snapshot()))
	if len(r.bars) != 0 {
		t.Fatalf("Done must forget the bar: %+v", r.bars)
	}

	r.Progress(bar(1, 100))
	if got := progressEvents(t, rec.snapshot()); len(got) != sent+1 {
		t.Fatalf("reopened bar not sent: %d updates", len(got))
	}
}

func TestProgressThrottlePerBar(t *testing.T) {
	r, rec, _ := testTaskReporter(t)
	for i := int64(0); i < 5; i++ {
		r.Progress(host.Progress{ID: "a", Stage: host.StagePlace, Current: i, Total: 10})
		r.Progress(host.Progress{ID: "b", Stage: host.StagePlace, Current: i, Total: 10})
	}
	counts := map[string]int{}
	for _, p := range progressEvents(t, rec.snapshot()) {
		counts[p.ProgressID]++
	}
	if counts["a"] != 1 || counts["b"] != 1 {
		t.Fatalf("unexpected update counts: %v", counts)
	}
}

func TestProgressThrottleStream(t *testing.T) {
	r, rec, clock := testTaskReporter(t)
	const total = 1000
	for i := int64(0); i <= total; i++ {
		r.Progress(host.Progress{ID: "s", Stage: host.StagePlace, Current: i, Total: total, Unit: host.UnitBytes, Done: i == total})
		clock.advance(time.Millisecond)
	}
	got := progressEvents(t, rec.snapshot())
	checkBar(t, got)
	if len(got) != 11 {
		t.Fatalf("sent %d updates for a 1s stream", len(got))
	}
	if last := got[len(got)-1]; last.Current != total || last.Percentage != 100 {
		t.Fatalf("stream ended at %+v", last)
	}
}

func TestProgressClose(t *testing.T) {
	r, rec, clock := testTaskReporter(t)
	r.Progress(host.Progress{ID: "f", Stage: host.StageRemove, Current: 1, Total: 5})
	r.Progress(host.Progress{ID: "f", Stage: host.StageRemove, Current: 3, Total: 5})
	r.Progress(host.Progress{ID: "g", Stage: host.StageRemove, Current: 1})
	r.close()
	r.close()
	r.Progress(host.Progress{ID: "h", Stage: host.StageRemove, Current: 1, Total: 5})
	clock.advance(time.Second)
	clock.fireDue()
	got := progressEvents(t, rec.snapshot())
	if len(got) != 4 {
		t.Fatalf("unexpected updates after close: %+v", got)
	}
	if p := got[2]; p.ProgressID != "f" || p.Current != 3 || p.Total != 5 || !p.Done || p.Percentage != 60 {
		t.Fatalf("held-back bar closed as %+v", p)
	}
	if p := got[3]; p.ProgressID != "g" || p.Current != 1 || !p.Done || p.Indeterminate {
		t.Fatalf("open bar closed as %+v", p)
	}
	if clock.scheduled() != 0 {
		t.Fatal("close left a send scheduled")
	}
	bars := map[string][]PackageTaskProgressEvent{}
	for _, p := range got {
		bars[p.ProgressID] = append(bars[p.ProgressID], p)
	}
	for _, bar := range bars {
		checkBar(t, bar)
	}
}

func TestProgressTrailingSend(t *testing.T) {
	r, rec, clock := testTaskReporter(t)
	bar := func(cur int64) host.Progress {
		return host.Progress{ID: "d", Stage: host.StageDownload, Current: cur, Total: 100 << 20, Unit: host.UnitBytes}
	}
	r.Progress(bar(40 << 20))
	clock.advance(50 * time.Millisecond)
	r.Progress(bar(45 << 20))
	r.Progress(bar(49 << 20))
	if n := clock.scheduled(); n != 1 {
		t.Fatalf("%d sends scheduled", n)
	}
	clock.advance(49 * time.Millisecond)
	clock.fireDue()
	if got := progressEvents(t, rec.snapshot()); len(got) != 1 {
		t.Fatalf("sent early: %+v", got)
	}
	clock.advance(time.Millisecond)
	clock.fireDue()
	got := progressEvents(t, rec.snapshot())
	if len(got) != 2 || got[1].Current != 49<<20 {
		t.Fatalf("stalled bar shows %+v", got)
	}

	clock.advance(10 * time.Millisecond)
	r.Progress(bar(50 << 20))
	r.mu.Lock()
	staleSeq := r.bars["d"].seq
	r.mu.Unlock()
	clock.advance(100 * time.Millisecond)
	r.Progress(bar(60 << 20))
	if n := clock.scheduled(); n != 0 {
		t.Fatalf("%d sends left scheduled", n)
	}
	r.Progress(bar(61 << 20))
	r.mu.Lock()
	b := r.bars["d"]
	r.mu.Unlock()
	r.sendPending("d", b, staleSeq)
	got = progressEvents(t, rec.snapshot())
	if len(got) != 3 || got[2].Current != 60<<20 {
		t.Fatalf("unexpected updates: %+v", got)
	}
	r.Progress(host.Progress{ID: "d", Stage: host.StageDownload, Current: 61 << 20, Total: 100 << 20, Done: true})
	clock.advance(time.Second)
	clock.fireDue()
	got = progressEvents(t, rec.snapshot())
	if len(got) != 4 {
		t.Fatalf("send after Done: %+v", got)
	}
	checkBar(t, got)
}

func TestRunPackageTaskFlushesProgress(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("fail=", fail), func(t *testing.T) {
			rec := recordEvents(t)
			useFakeProgressClock(t)
			state := useFakeEngine(t)
			state.onCall = func(ctx context.Context, r host.Reporter) error {
				for i := int64(1); i <= 3; i++ {
					r.Progress(host.Progress{ID: "t", Stage: host.StageTask, Current: i, Total: 5, Unit: host.UnitPackages})
				}
				if fail {
					return fmt.Errorf("boom")
				}
				return nil
			}
			err := InstallPackages(context.Background(), t.TempDir(), []string{"x"})
			if (err != nil) != fail {
				t.Fatalf("err = %v", err)
			}
			events := rec.snapshot()
			if events[len(events)-1].name != EventPackageTaskFinished {
				t.Fatalf("last event %s", events[len(events)-1].name)
			}
			got := progressEvents(t, events)
			if len(got) != 2 || got[0].Current != 1 || got[1].Current != 3 || !got[1].Done {
				t.Fatalf("unexpected updates: %+v", got)
			}
			checkBar(t, got)
		})
	}
}

func TestProgressConcurrentBars(t *testing.T) {
	r, rec, clock := testTaskReporter(t)
	var wg sync.WaitGroup
	for b := 0; b < 8; b++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			for i := int64(0); i <= 200; i++ {
				r.Progress(host.Progress{ID: id, Stage: host.StagePlace, Current: i, Total: 200, Done: i == 200})
				clock.advance(time.Millisecond)
			}
		}(fmt.Sprint("bar-", b))
	}
	wg.Wait()
	bars := map[string][]PackageTaskProgressEvent{}
	for _, p := range progressEvents(t, rec.snapshot()) {
		bars[p.ProgressID] = append(bars[p.ProgressID], p)
	}
	if len(bars) != 8 {
		t.Fatalf("got %d bars", len(bars))
	}
	for _, bar := range bars {
		checkBar(t, bar)
	}
}

func TestLogReporterIgnoresProgress(t *testing.T) {
	rec := recordEvents(t)
	(logReporter{}).Progress(host.Progress{ID: "x", Stage: host.StagePlace, Current: 1, Total: 2, Done: true})
	if len(rec.snapshot()) != 0 {
		t.Fatalf("logReporter emitted %+v", rec.snapshot())
	}
}

func TestCancelTaskCancelsRegisteredContext(t *testing.T) {
	if CancelTask("non-existent") {
		t.Fatal("expected CancelTask on unknown id to return false")
	}
	ctx, cancel := context.WithCancel(context.Background())
	registerTaskCancel("pkg-test-cancel", cancel)
	defer unregisterTaskCancel("pkg-test-cancel")

	if !CancelTask("pkg-test-cancel") {
		t.Fatal("expected CancelTask to return true for registered task")
	}
	if ctx.Err() != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", ctx.Err())
	}
}

func TestUpdateSessionOwnsEventsAndCancellation(t *testing.T) {
	rec := recordEvents(t)
	state := useFakeEngine(t)
	var taskID string
	state.onCall = func(ctx context.Context, r host.Reporter) error {
		events := rec.snapshot()
		started := events[0].data.(PackageTaskStartedEvent)
		taskID = started.TaskID
		const session = "pkg-session-42/"
		if len(taskID) <= len(session) || taskID[:len(session)] != session || !taskIDPattern.MatchString(taskID[len(session):]) {
			t.Fatalf("wrong session %q", taskID)
		}
		if CancelTask(taskID[len(session):]) || ctx.Err() != nil {
			t.Fatal("cancelled another session")
		}
		if !CancelTask(taskID) || ctx.Err() == nil {
			t.Fatal("did not cancel the matching task")
		}
		return ctx.Err()
	}
	err := UpdatePackages(WithUpdateSession(context.Background(), "pkg-session-42"), t.TempDir(), []string{"a@1.0.0"})
	if err == nil || taskID == "" || CancelTask(taskID) {
		t.Fatalf("unexpected result %v, task %q", err, taskID)
	}
	events := rec.snapshot()
	if last := events[len(events)-1].data.(PackageTaskFinishedEvent); last.TaskID != taskID || last.Success {
		t.Fatal("wrong finished event")
	}
}
