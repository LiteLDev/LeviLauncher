package pkgmgr

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LiteLDev/lip/sdk/go/host"
)

const (
	EventPackageTaskStarted  = "package_task_started"
	EventPackageTaskLog      = "package_task_log"
	EventPackageTaskProgress = "package_task_progress"
	EventPackageTaskFinished = "package_task_finished"
)

var packageTaskCounter uint64

var (
	activeTaskCancelsMu sync.Mutex
	activeTaskCancels   = make(map[string]context.CancelFunc)
)

func registerTaskCancel(taskID string, cancel context.CancelFunc) {
	if taskID == "" || cancel == nil {
		return
	}
	activeTaskCancelsMu.Lock()
	activeTaskCancels[taskID] = cancel
	activeTaskCancelsMu.Unlock()
}

func unregisterTaskCancel(taskID string) {
	if taskID == "" {
		return
	}
	activeTaskCancelsMu.Lock()
	delete(activeTaskCancels, taskID)
	activeTaskCancelsMu.Unlock()
}

// CancelTask cancels a running package task by its TaskID.
func CancelTask(taskID string) bool {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return false
	}
	activeTaskCancelsMu.Lock()
	cancel := activeTaskCancels[id]
	activeTaskCancelsMu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

type PackageTaskStartedEvent struct {
	TaskID    string   `json:"taskId"`
	Method    string   `json:"method"`
	Target    string   `json:"target"`
	Packages  []string `json:"packages"`
	Timestamp int64    `json:"timestamp"`
}

type PackageTaskLogEvent struct {
	TaskID    string   `json:"taskId"`
	Method    string   `json:"method"`
	Target    string   `json:"target"`
	Packages  []string `json:"packages"`
	Timestamp int64    `json:"timestamp"`
	Level     string   `json:"level"`
	Message   string   `json:"message"`
	Raw       string   `json:"raw"`
}

// PackageTaskProgressEvent is one update of a progress bar of a task; updates
// with the same ProgressID replace each other. Structured updates carry
// Stage (a host.ProgressStage), Current and Total counted in Unit, and Done on
// the bar's last update.
type PackageTaskProgressEvent struct {
	TaskID     string   `json:"taskId"`
	Method     string   `json:"method"`
	Target     string   `json:"target"`
	Packages   []string `json:"packages"`
	Timestamp  int64    `json:"timestamp"`
	ProgressID string   `json:"progressId"`
	Message    string   `json:"message"`
	Percentage float64  `json:"percentage"`
	Stage      string   `json:"stage"`
	Package    string   `json:"package"`
	Current    int64    `json:"current"`
	Total      int64    `json:"total"`
	Unit       string   `json:"unit"`
	Item       string   `json:"item"`
	Done       bool     `json:"done"`
	// Indeterminate is set on structured updates of a running bar whose
	// total is unknown (Total <= 0).
	Indeterminate bool `json:"indeterminate"`
}

type PackageTaskFinishedEvent struct {
	TaskID     string   `json:"taskId"`
	Method     string   `json:"method"`
	Target     string   `json:"target"`
	Packages   []string `json:"packages"`
	Timestamp  int64    `json:"timestamp"`
	Success    bool     `json:"success"`
	Error      string   `json:"error"`
	Stderr     string   `json:"stderr"`
	DurationMs int64    `json:"durationMs"`
}

type packageTaskMeta struct {
	TaskID    string
	Method    string
	Target    string
	Packages  []string
	StartedAt time.Time
}

func nextPackageTaskID() string {
	seq := atomic.AddUint64(&packageTaskCounter, 1)
	return fmt.Sprintf("pkg-%d-%d", time.Now().UnixNano(), seq)
}

func currentUnixMilli() int64 {
	return time.Now().UnixMilli()
}

func normalizeTaskTarget(workDir string) string {
	trimmed := strings.TrimSpace(workDir)
	if trimmed == "" {
		return ""
	}
	cleaned := filepath.Clean(trimmed)
	base := strings.TrimSpace(filepath.Base(cleaned))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return cleaned
	}
	return base
}

func normalizePackages(packages []string) []string {
	out := make([]string, 0, len(packages))
	for _, item := range packages {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func newTaskMeta(method string, workDir string, packages []string) packageTaskMeta {
	return packageTaskMeta{
		TaskID:    nextPackageTaskID(),
		Method:    strings.TrimSpace(method),
		Target:    normalizeTaskTarget(workDir),
		Packages:  append([]string{}, packages...),
		StartedAt: time.Now(),
	}
}

func emitTaskStarted(meta packageTaskMeta) {
	emitEvent(EventPackageTaskStarted, PackageTaskStartedEvent{
		TaskID:    meta.TaskID,
		Method:    meta.Method,
		Target:    meta.Target,
		Packages:  append([]string{}, meta.Packages...),
		Timestamp: currentUnixMilli(),
	})
}

func emitTaskLog(meta packageTaskMeta, level string, message string, raw string) {
	emitEvent(EventPackageTaskLog, PackageTaskLogEvent{
		TaskID:    meta.TaskID,
		Method:    meta.Method,
		Target:    meta.Target,
		Packages:  append([]string{}, meta.Packages...),
		Timestamp: currentUnixMilli(),
		Level:     strings.TrimSpace(level),
		Message:   strings.TrimSpace(message),
		Raw:       strings.TrimSpace(raw),
	})
}

func progressPercentage(p host.Progress) float64 {
	if p.Total <= 0 {
		if p.Done {
			return 100
		}
		return 0
	}
	if p.Current <= 0 {
		return 0
	}
	if p.Current >= p.Total {
		return 100
	}
	return float64(p.Current) * 100 / float64(p.Total)
}

func emitTaskStructuredProgress(meta packageTaskMeta, p host.Progress) {
	pkg := ""
	if p.Package != nil {
		pkg = *p.Package
	}
	emitEvent(EventPackageTaskProgress, PackageTaskProgressEvent{
		TaskID:        meta.TaskID,
		Method:        meta.Method,
		Target:        meta.Target,
		Packages:      append([]string{}, meta.Packages...),
		Timestamp:     currentUnixMilli(),
		ProgressID:    strings.TrimSpace(p.ID),
		Percentage:    progressPercentage(p),
		Stage:         string(p.Stage),
		Package:       pkg,
		Current:       p.Current,
		Total:         p.Total,
		Unit:          string(p.Unit),
		Done:          p.Done,
		Indeterminate: p.Total <= 0 && !p.Done && p.Stage != "",
	})
}

func emitTaskFinished(meta packageTaskMeta, success bool, taskError string) {
	duration := time.Since(meta.StartedAt).Milliseconds()
	if duration < 0 {
		duration = 0
	}
	emitEvent(EventPackageTaskFinished, PackageTaskFinishedEvent{
		TaskID:     meta.TaskID,
		Method:     meta.Method,
		Target:     meta.Target,
		Packages:   append([]string{}, meta.Packages...),
		Timestamp:  currentUnixMilli(),
		Success:    success,
		Error:      strings.TrimSpace(taskError),
		DurationMs: duration,
	})
}

// progressInterval is the minimum time between two forwarded updates of one
// bar that only advance Current.
const progressInterval = 100 * time.Millisecond

// progressNow is the clock of the progress throttle; replaced in tests.
var progressNow = time.Now

// progressAfterFunc runs f after d unless the returned stop is called first;
// it schedules the trailing update of a throttled bar. Replaced in tests.
var progressAfterFunc = func(d time.Duration, f func()) (stop func() bool) {
	return time.AfterFunc(d, f).Stop
}

// barState is what a taskReporter remembers of one open bar.
type barState struct {
	last    host.Progress  // last forwarded update
	sentAt  time.Time      // when last was forwarded
	pending *host.Progress // latest update held back since, if any
	stop    func() bool    // cancels the scheduled send of pending, if any
	seq     uint64         // numbers scheduled sends, so a stale one is ignored
}

// taskReporter forwards engine reports of one task as package_task_* events.
// It throttles structured progress per bar; mu guards that state, so a
// taskReporter is safe for concurrent use.
type taskReporter struct {
	meta packageTaskMeta

	mu     sync.Mutex
	bars   map[string]*barState // open bars by ID
	closed bool                 // set by close; later structured updates are dropped
}

func newTaskReporter(meta packageTaskMeta) *taskReporter {
	return &taskReporter{meta: meta, bars: make(map[string]*barState)}
}

func (r *taskReporter) logMessage(level string, message string) {
	log.Printf("pkg %s: %s", level, message)
	emitTaskLog(r.meta, level, message, message)
}

func (r *taskReporter) Info(message string) { r.logMessage("info", message) }

// Success is reported as info: the engine reports step-level successes,
// which the UI would otherwise mistake for task completion.
func (r *taskReporter) Success(message string) { r.logMessage("info", message) }

func (r *taskReporter) Warning(message string) { r.logMessage("warning", message) }

func (r *taskReporter) Error(message string) { r.logMessage("error", message) }

// Progress forwards structured host.Progress updates with per-bar throttling.
func (r *taskReporter) Progress(p host.Progress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	now := progressNow()
	bar, open := r.bars[p.ID]
	send := !open || p.Done || (p.Total > 0 && p.Current >= p.Total) ||
		p.Stage != bar.last.Stage || p.Total != bar.last.Total ||
		now.Sub(bar.sentAt) >= progressInterval
	if !send {
		held := p
		bar.pending = &held
		if bar.stop == nil {
			bar.seq++
			seq := bar.seq
			bar.stop = progressAfterFunc(progressInterval-now.Sub(bar.sentAt), func() { r.sendPending(p.ID, bar, seq) })
		}
		return
	}
	switch {
	case p.Done:
		bar.cancel()
		delete(r.bars, p.ID)
	case open:
		bar.cancel()
		bar.last, bar.sentAt, bar.pending = p, now, nil
	default:
		r.bars[p.ID] = &barState{last: p, sentAt: now}
	}
	// Emitting under mu keeps the updates of a bar in order.
	emitTaskStructuredProgress(r.meta, p)
}

// cancel stops the scheduled send of bar's held-back update.
func (bar *barState) cancel() {
	if bar != nil && bar.stop != nil {
		bar.stop()
		bar.stop = nil
	}
}

// sendPending is the scheduled send of bar's held-back update.
func (r *taskReporter) sendPending(id string, bar *barState, seq uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.bars[id] != bar || bar.stop == nil || bar.seq != seq {
		return
	}
	bar.stop = nil
	if bar.pending == nil {
		return
	}
	p := *bar.pending
	bar.last, bar.sentAt, bar.pending = p, progressNow(), nil
	emitTaskStructuredProgress(r.meta, p)
}

// close ends every bar still open with one Done update carrying its latest
// measured values (the one held back, if any).
func (r *taskReporter) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	ids := make([]string, 0, len(r.bars))
	for id := range r.bars {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		bar := r.bars[id]
		bar.cancel()
		p := bar.last
		if bar.pending != nil {
			p = *bar.pending
		}
		p.Done = true
		emitTaskStructuredProgress(r.meta, p)
	}
	r.bars = nil
}

// logReporter writes engine reports of untracked (quiet) calls to the log.
type logReporter struct{}

func (logReporter) Info(message string)    { log.Printf("pkg info: %s", message) }
func (logReporter) Success(message string) { log.Printf("pkg success: %s", message) }
func (logReporter) Warning(message string) { log.Printf("pkg warning: %s", message) }
func (logReporter) Error(message string)   { log.Printf("pkg error: %s", message) }
func (logReporter) Progress(host.Progress) {}

var (
	_ host.Reporter = (*taskReporter)(nil)
	_ host.Reporter = logReporter{}
)
