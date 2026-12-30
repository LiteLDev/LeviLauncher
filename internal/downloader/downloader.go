package downloader

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liteldev/LeviLauncher/internal/eventsink"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/httpx"
)

type Events struct {
	Status          string
	Progress        string
	Done            string
	Error           string
	ProgressFactory func(DownloadProgress) any
	StatusFactory   func(status string, dest string) any
	DoneFactory     func(dest string) any
	ErrorFactory    func(err string, dest string) any
}

type Options struct {
	Throttle       time.Duration
	Resume         bool
	RemoveOnCancel bool
}

type DownloadProgress struct {
	Downloaded int64
	Total      int64
	Dest       string
}

type Manager struct {
	mu        sync.Mutex
	tasks     map[string]*state
	events    Events
	opts      Options
	emitEvent func(name string, data ...any) bool
}

type state struct {
	expectedSize     int64
	ctx              context.Context
	url              string
	dest             string
	expectedMD5      string
	verify           func(string) error
	retryCount       int
	total            int64
	downloaded       int64
	paused           bool
	cancelled        bool
	running          bool
	transferComplete bool
	cancelFn         context.CancelFunc
	// unlock releases dest's lock file (see lockDownload); nil when the
	// task holds none.
	unlock func()
}

// dropTask removes s from the tasks and releases its lock. m.mu is held.
func (m *Manager) dropTask(s *state) {
	if cur, ok := m.tasks[s.dest]; ok && cur == s {
		delete(m.tasks, s.dest)
	}
	if s.unlock != nil {
		s.unlock()
		s.unlock = nil
	}
}

func NewManager(events Events, opts Options) *Manager {
	if opts.Throttle <= 0 {
		opts.Throttle = 250 * time.Millisecond
	}
	return &Manager{
		events: events,
		opts:   opts,
		tasks:  map[string]*state{},
		emitEvent: func(name string, data ...any) bool {
			eventsink.Emit(name, data...)
			return true
		},
	}
}

// Start starts a download to dest. A download that cannot start (another
// process holds dest's lock) is reported as an error event.
func (m *Manager) Start(ctx context.Context, src string, dest string, md5sum string) string {
	if _, err := m.start(ctx, src, dest, md5sum, nil); err != nil {
		m.emitError(err.Error(), dest)
	}
	return dest
}

// StartChecked is Start for a caller that reports a download that cannot
// start itself: it returns the error (ErrBusy when another process is
// downloading dest) and emits no event.
func (m *Manager) StartChecked(ctx context.Context, src, dest, md5sum string) (string, error) {
	return m.start(ctx, src, dest, md5sum, nil)
}

// StartVerified publishes the final file only after a package-specific integrity
// check. Progress and cancellation retain the same destination and event shape.
// Like StartChecked, it returns the error of a download that cannot start.
func (m *Manager) StartVerified(ctx context.Context, src, dest string, verify func(string) error) (string, error) {
	return m.start(ctx, src, dest, "", verify)
}

func (m *Manager) start(ctx context.Context, src, dest, md5sum string, verify func(string) error) (string, error) {
	dir := filepath.Dir(dest)
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	m.mu.Lock()
	if m.tasks == nil {
		m.tasks = map[string]*state{}
	}
	if existing, ok := m.tasks[dest]; ok && existing != nil && existing.running {
		m.mu.Unlock()
		m.emitStatus("started", dest)
		return dest, nil
	}
	local := &state{
		ctx:         ctx,
		url:         src,
		dest:        dest,
		expectedMD5: md5sum,
		verify:      verify,
		running:     true,
	}
	// The task keeps dest's lock until it ends, so another process (the
	// command line) does not write the same partial file meanwhile. A
	// paused task being replaced hands its lock over.
	if existing, ok := m.tasks[dest]; ok && existing != nil && existing.unlock != nil {
		local.unlock, existing.unlock = existing.unlock, nil
	} else {
		unlock, err := lockDownload(dest)
		if err != nil {
			m.mu.Unlock()
			return "", err
		}
		local.unlock = unlock
	}
	m.tasks[dest] = local
	m.mu.Unlock()
	go m.run(local)
	m.emitStatus("started", dest)
	return dest, nil
}

func (m *Manager) Pause() {
	m.mu.Lock()
	for _, st := range m.tasks {
		if st == nil {
			continue
		}
		st.paused = true
		if st.cancelFn != nil {
			st.cancelFn()
		}
		m.emitStatus("paused", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) Resume() {
	m.mu.Lock()
	for _, st := range m.tasks {
		if st == nil || st.cancelled {
			continue
		}
		if st.running {
			continue
		}
		st.paused = false
		st.running = true
		go m.run(st)
		m.emitStatus("resumed", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) Cancel() {
	m.mu.Lock()
	for _, st := range m.tasks {
		if st == nil {
			continue
		}
		st.cancelled = true
		if st.cancelFn != nil {
			st.cancelFn()
		}
		if !st.running {
			if m.opts.RemoveOnCancel {
				_ = os.Remove(fsx.PartialPath(st.dest))
			}
			m.dropTask(st)
		}
		m.emitStatus("cancelled", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) PauseTask(dest string) {
	m.mu.Lock()
	if st, ok := m.tasks[dest]; ok && st != nil {
		st.paused = true
		if st.cancelFn != nil {
			st.cancelFn()
		}
		m.emitStatus("paused", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) ResumeTask(dest string) {
	m.mu.Lock()
	if st, ok := m.tasks[dest]; ok && st != nil && !st.cancelled && !st.running {
		st.paused = false
		st.running = true
		go m.run(st)
		m.emitStatus("resumed", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) CancelTask(dest string) {
	m.mu.Lock()
	if st, ok := m.tasks[dest]; ok && st != nil {
		st.cancelled = true
		if st.cancelFn != nil {
			st.cancelFn()
		}
		if !st.running {
			if m.opts.RemoveOnCancel {
				_ = os.Remove(fsx.PartialPath(st.dest))
			}
			m.dropTask(st)
		}
		m.emitStatus("cancelled", st.dest)
	}
	m.mu.Unlock()
}

func (m *Manager) run(s *state) {
	m.mu.Lock()
	local := m.tasks[s.dest]
	if local != s {
		m.mu.Unlock()
		return
	}
	if local == nil || local.cancelled || local.paused {
		if local != nil {
			local.running = false
			if local.cancelled {
				m.dropTask(local)
			}
		}
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()

	for {
		downloadDest := fsx.PartialPath(local.dest)
		if m.finishIfInterrupted(local, downloadDest) {
			return
		}
		m.mu.Lock()
		complete := local.transferComplete
		m.mu.Unlock()
		if complete {
			if m.verifyAndPublish(local, downloadDest) {
				continue
			}
			return
		}

		var cur int64
		if m.opts.Resume {
			if fi, err := os.Stat(downloadDest); err == nil {
				cur = fi.Size()
			}
		}
		if local.expectedSize > 0 && cur >= local.expectedSize {
			if cur == local.expectedSize {
				m.mu.Lock()
				local.downloaded, local.total = cur, cur
				m.mu.Unlock()
				m.verifyAndPublish(local, downloadDest)
				return
			}
			cur = 0
		}
		m.mu.Lock()
		local.downloaded = cur
		m.mu.Unlock()
		ctx, cancel := context.WithCancel(local.ctx)
		m.mu.Lock()
		if m.tasks[local.dest] != local || local.cancelled || local.paused {
			local.running = false
			if local.cancelled && m.tasks[local.dest] == local {
				m.dropTask(local)
			}
			m.mu.Unlock()
			cancel()
			return
		}
		local.cancelFn = cancel
		m.mu.Unlock()

		req, err := http.NewRequestWithContext(ctx, "GET", local.url, nil)
		if err != nil {
			m.emitError(err.Error(), local.dest)
			m.finishRunning(local)
			return
		}
		httpx.ApplyDefaultHeaders(req)
		if m.opts.Resume && cur > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", cur))
		}
		resp, err := httpx.Do(req)
		if err != nil {
			cancelled, paused, _ := m.taskState(local)
			if paused || cancelled {
				if cancelled && m.opts.RemoveOnCancel && downloadDest != "" {
					_ = os.Remove(downloadDest)
				}
				m.finishRunning(local)
				return
			}
			m.emitError(err.Error(), local.dest)
			m.finishRunning(local)
			return
		}

		if local.expectedSize > 0 && resp.StatusCode == http.StatusPartialContent {
			want := fmt.Sprintf("bytes %d-%d/%d", cur, local.expectedSize-1, local.expectedSize)
			if resp.Header.Get("Content-Range") != want {
				resp.Body.Close()
				cancel()
				m.emitError("invalid download range", local.dest)
				m.finishRunning(local)
				return
			}
		}
		if local.expectedSize > 0 && cur > 0 && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			resp.Body.Close()
			cancel()
			if err := os.Remove(downloadDest); err != nil {
				m.emitError(err.Error(), local.dest)
				m.finishRunning(local)
				return
			}
			continue
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			resp.Body.Close()
			m.emitError(fmt.Sprintf("HTTP %s", resp.Status), local.dest)
			m.finishRunning(local)
			return
		}

		if m.opts.Resume && cur > 0 && resp.StatusCode == http.StatusOK {
			_ = os.Remove(downloadDest)
			cur = 0
			m.mu.Lock()
			local.downloaded = 0
			m.mu.Unlock()
		}

		total := resp.ContentLength
		if m.opts.Resume && total > 0 && cur > 0 {
			if cr := resp.Header.Get("Content-Range"); cr != "" {
				if idx := strings.LastIndex(cr, "/"); idx != -1 {
					if all := cr[idx+1:]; all != "*" {
						if v, e := parseInt64(all); e == nil {
							total = v
						}
					}
				}
			} else {
				total = cur + total
			}
		}
		m.mu.Lock()
		local.total = total
		m.mu.Unlock()

		flags := os.O_CREATE | os.O_WRONLY
		if cur == 0 {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(downloadDest, flags, 0o644)
		if err != nil {
			resp.Body.Close()
			m.emitError(err.Error(), local.dest)
			m.finishRunning(local)
			return
		}
		if m.opts.Resume && cur > 0 {
			if _, err = f.Seek(cur, io.SeekStart); err != nil {
				_ = f.Close()
				resp.Body.Close()
				m.emitError(err.Error(), local.dest)
				m.finishRunning(local)
				return
			}
		}
		m.emitProgress(m.progress(local))
		buf := make([]byte, 128*1024)
		lastEmit := time.Now()

		var loopErr error
		for {
			cancelled, paused, current := m.taskState(local)
			if !current || cancelled || paused {
				_ = f.Close()
				resp.Body.Close()
				cancel()
				if cancelled && m.opts.RemoveOnCancel && downloadDest != "" {
					_ = os.Remove(downloadDest)
				}
				m.finishRunning(local)
				if cancelled {
					m.emitStatus("cancelled", local.dest)
				}
				return
			}
			n, er := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					loopErr = werr
					break
				}
				progress := m.addDownloaded(local, int64(n))
				if time.Since(lastEmit) >= m.opts.Throttle {
					m.emitProgress(progress)
					lastEmit = time.Now()
				}
			}
			if er != nil {
				if er == io.EOF {
					loopErr = nil
				} else {
					loopErr = er
				}
				break
			}
		}
		if closeErr := f.Close(); loopErr == nil {
			loopErr = closeErr
		}
		resp.Body.Close()
		contextWasCancelled := ctx.Err() == context.Canceled
		cancel()
		m.mu.Lock()
		local.cancelFn = nil
		m.mu.Unlock()

		if loopErr != nil {
			cancelled, paused, _ := m.taskState(local)
			if !paused && (contextWasCancelled || cancelled) {
				if m.opts.RemoveOnCancel && downloadDest != "" {
					_ = os.Remove(downloadDest)
				}
				m.emitStatus("cancelled", local.dest)
			} else if !paused {
				m.emitError(loopErr.Error(), local.dest)
			}
			m.finishRunning(local)
			return
		}

		if local.expectedSize > 0 {
			if fi, err := os.Stat(downloadDest); err != nil || fi.Size() < local.expectedSize {
				m.emitError("incomplete download", local.dest)
				m.finishRunning(local)
				return
			}
		}
		m.mu.Lock()
		local.transferComplete = true
		m.mu.Unlock()
		if m.verifyAndPublish(local, downloadDest) {
			continue
		}
		return
	}
}

// A pause during verification retains the complete transfer. Resuming runs all
// integrity checks again without an invalid HTTP Range request beyond EOF.
// A true result requests a fresh transfer after the existing MD5 retry policy.
func (m *Manager) verifyAndPublish(local *state, downloadDest string) bool {
	if m.finishIfInterrupted(local, downloadDest) {
		return false
	}
	if local.expectedMD5 != "" {
		m.emitStatus("verifying", local.dest)
		digest, err := calculateMD5(downloadDest)
		if m.finishIfInterrupted(local, downloadDest) {
			return false
		}
		if err != nil {
			m.emitError(fmt.Sprintf("MD5 calculation failed: %v", err), local.dest)
			m.finishRunning(local)
			return false
		}
		if !strings.EqualFold(digest, local.expectedMD5) {
			_ = os.Remove(downloadDest)
			m.mu.Lock()
			local.transferComplete = false
			m.mu.Unlock()
			retryCount := m.incrementRetryCount(local)
			if retryCount < 3 {
				m.emitError(fmt.Sprintf("MD5 mismatch (attempt %d/3), retrying...", retryCount), local.dest)
				m.emitStatus("started", local.dest)
				time.Sleep(time.Second)
				return true
			}
			m.emitError("ERR_MD5_MISMATCH", local.dest)
			m.finishRunning(local)
			return false
		}
	}
	if local.verify != nil {
		m.emitStatus("verifying", local.dest)
		err := local.verify(downloadDest)
		if m.finishIfInterrupted(local, downloadDest) {
			return false
		}
		if err != nil {
			_ = os.Remove(downloadDest)
			m.emitError(err.Error(), local.dest)
			m.finishRunning(local)
			return false
		}
	}
	// Serialize the commit with Pause/Cancel. Once the rename wins, detach the
	// task before emitting completion so a late cancellation cannot contradict it.
	m.mu.Lock()
	if m.tasks[local.dest] != local || local.cancelled || local.paused || local.ctx.Err() != nil {
		m.mu.Unlock()
		m.finishIfInterrupted(local, downloadDest)
		return false
	}
	err := os.Rename(downloadDest, local.dest)
	progress := DownloadProgress{Downloaded: local.downloaded, Total: local.total, Dest: local.dest}
	local.running = false
	m.dropTask(local)
	m.mu.Unlock()
	if err != nil {
		m.emitError(err.Error(), local.dest)
	} else {
		m.emitProgress(progress)
		m.emitDone(local.dest)
	}
	return false
}

func (m *Manager) finishIfInterrupted(local *state, downloadDest string) bool {
	m.mu.Lock()
	parentCancelled := local.ctx.Err() != nil
	if parentCancelled {
		local.cancelled = true
	}
	cancelled, paused, current := local.cancelled, local.paused, m.tasks[local.dest] == local
	m.mu.Unlock()
	if current && !cancelled && !paused {
		return false
	}
	if current && cancelled && m.opts.RemoveOnCancel {
		_ = os.Remove(downloadDest)
	}
	if parentCancelled {
		m.emitStatus("cancelled", local.dest)
	}
	m.finishRunning(local)
	return true
}

func calculateMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (m *Manager) finishRunning(s *state) {
	m.mu.Lock()
	s.running = false
	cancel := s.cancelFn
	s.cancelFn = nil
	if s.cancelled || !s.paused {
		m.dropTask(s)
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *Manager) taskState(s *state) (cancelled bool, paused bool, current bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return s.cancelled, s.paused, m.tasks[s.dest] == s
}

func (m *Manager) progress(s *state) DownloadProgress {
	m.mu.Lock()
	defer m.mu.Unlock()
	return DownloadProgress{
		Downloaded: s.downloaded,
		Total:      s.total,
		Dest:       s.dest,
	}
}

func (m *Manager) addDownloaded(s *state, count int64) DownloadProgress {
	m.mu.Lock()
	s.downloaded += count
	progress := DownloadProgress{
		Downloaded: s.downloaded,
		Total:      s.total,
		Dest:       s.dest,
	}
	m.mu.Unlock()
	return progress
}

func (m *Manager) incrementRetryCount(s *state) int {
	m.mu.Lock()
	s.retryCount++
	retryCount := s.retryCount
	m.mu.Unlock()
	return retryCount
}

func (m *Manager) emitProgress(progress DownloadProgress) {
	if m.events.Progress == "" {
		return
	}
	payload := any(progress)
	if m.events.ProgressFactory != nil {
		payload = m.events.ProgressFactory(progress)
	}
	m.emit(m.events.Progress, payload)
}

func (m *Manager) emitStatus(status string, dest string) {
	if m.events.Status == "" {
		return
	}
	payload := any(status)
	if m.events.StatusFactory != nil {
		payload = m.events.StatusFactory(status, dest)
	}
	m.emit(m.events.Status, payload)
}

func (m *Manager) emitDone(dest string) {
	if m.events.Done == "" {
		return
	}
	payload := any(dest)
	if m.events.DoneFactory != nil {
		payload = m.events.DoneFactory(dest)
	}
	m.emit(m.events.Done, payload)
}

func (m *Manager) emitError(err string, dest string) {
	if m.events.Error == "" {
		return
	}
	payload := any(err)
	if m.events.ErrorFactory != nil {
		payload = m.events.ErrorFactory(err, dest)
	}
	m.emit(m.events.Error, payload)
}

func (m *Manager) emit(name string, data ...any) {
	if m.emitEvent != nil {
		m.emitEvent(name, data...)
	}
}

func parseInt64(s string) (int64, error) {
	var v int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not int")
		}
		v = v*10 + int64(c-'0')
	}
	return v, nil
}
