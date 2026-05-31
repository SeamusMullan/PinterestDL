// Package downloader runs download jobs: it enumerates pins for a target and
// fetches their media in parallel, with rate limiting, retries, resume/dedup,
// and live progress events.
package downloader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"PinterestDL/internal/config"
	"PinterestDL/internal/pinterest"
	"PinterestDL/internal/storage"
)

// Emitter sends an event with a payload to the frontend.
type Emitter func(event string, data any)

// Engine owns the shared HTTP client and runs jobs.
type Engine struct {
	client *pinterest.Client
	store  *storage.Store
	cfg    config.Config
	emit   Emitter

	mu         sync.Mutex
	jobs       map[string]*Job
	seq        int
	ffmpegPath string // "" if ffmpeg is not installed
}

type task struct {
	pin   pinterest.Pin
	media pinterest.Media
	idx   int
}

// errNoFFmpeg marks a non-retryable HLS download failure (ffmpeg absent).
var errNoFFmpeg = errors.New("HLS video requires ffmpeg (not found in PATH)")

// New constructs an Engine and configures the client's rate limiters.
func New(client *pinterest.Client, store *storage.Store, cfg config.Config, emit Emitter) *Engine {
	client.SetLimiters(newLimiter(cfg.ScrapeRPS), newLimiter(cfg.DownloadRPS))
	ffmpegPath, _ := exec.LookPath("ffmpeg")
	return &Engine{
		client:     client,
		store:      store,
		cfg:        cfg,
		emit:       emit,
		jobs:       make(map[string]*Job),
		ffmpegPath: ffmpegPath,
	}
}

// StartJob parses input, creates a Job, and runs it in the background. It
// returns the new job id.
func (e *Engine) StartJob(input string) (string, error) {
	target, err := pinterest.ParseTarget(input)
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	e.seq++
	id := strconv.Itoa(e.seq) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	job := &Job{ID: id, Label: target.Label, status: StatusQueued, startedAt: time.Now()}
	e.jobs[id] = job
	e.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	go e.run(ctx, job, func(c context.Context, h pinterest.PinHandler) error {
		return e.enumerate(c, job, target, h)
	})
	return id, nil
}

// StartAPIBoardJob downloads one of the user's own boards via the official v5
// API. Media is still fetched from the public CDN by the shared client.
func (e *Engine) StartAPIBoardJob(api *pinterest.APIClient, boardID, label string) string {
	e.mu.Lock()
	e.seq++
	id := strconv.Itoa(e.seq) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	job := &Job{ID: id, Label: label, status: StatusQueued, startedAt: time.Now()}
	e.jobs[id] = job
	e.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	go e.run(ctx, job, func(c context.Context, h pinterest.PinHandler) error {
		return api.BoardPins(c, boardID, h)
	})
	return id
}

// CancelJob stops a running job.
func (e *Engine) CancelJob(id string) {
	e.mu.Lock()
	job := e.jobs[id]
	e.mu.Unlock()
	if job != nil && job.cancel != nil {
		job.cancel()
	}
}

func (e *Engine) run(ctx context.Context, job *Job, enumFn func(context.Context, pinterest.PinHandler) error) {
	job.setStatus(StatusRunning)
	e.emitJob(job)

	// Periodic progress ticks for smooth speed/elapsed updates.
	stopTick := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stopTick:
				return
			case <-t.C:
				e.emitJob(job)
			}
		}
	}()
	defer close(stopTick)

	tasks := make(chan task, 512)
	var wg sync.WaitGroup
	for i := 0; i < e.cfg.Concurrency; i++ {
		wg.Add(1)
		go e.worker(ctx, job, tasks, &wg)
	}

	handle := func(pins []pinterest.Pin) {
		for _, p := range pins {
			for idx, m := range p.Media {
				if m.Type == pinterest.MediaVideo && !e.cfg.DownloadVideos {
					continue
				}
				job.addTotal(1)
				select {
				case tasks <- task{pin: p, media: m, idx: idx}:
				case <-ctx.Done():
					return
				}
			}
		}
		e.emitJob(job)
	}

	enumErr := enumFn(ctx, handle)
	close(tasks)
	wg.Wait()

	switch {
	case ctx.Err() != nil:
		job.setStatus(StatusCanceled)
	case enumErr != nil && job.snapshot().Completed == 0 && job.snapshot().Skipped == 0:
		job.setError(enumErr.Error())
		job.setStatus(StatusError)
	default:
		if enumErr != nil {
			job.setError("partial: " + enumErr.Error())
		}
		job.setStatus(StatusDone)
	}
	e.emitJob(job)
}

// enumerate dispatches to the right scraper based on the target kind, resolving
// shortlinks first.
func (e *Engine) enumerate(ctx context.Context, job *Job, target pinterest.Target, handle pinterest.PinHandler) error {
	if target.Kind == pinterest.TargetPin && target.PinID == "" {
		resolved, err := e.client.ResolveShortlink(ctx, target.Raw)
		if err != nil {
			return fmt.Errorf("resolve shortlink: %w", err)
		}
		t, err := pinterest.ParseTarget(resolved)
		if err != nil {
			return err
		}
		target = t
		e.log(job, "resolved shortlink -> "+target.Label)
	}

	switch target.Kind {
	case pinterest.TargetBoard:
		return e.client.ScrapeBoard(ctx, target.Username, target.BoardSlug, 0, handle)
	case pinterest.TargetProfile:
		return e.client.ScrapeProfile(ctx, target.Username, 0, handle, func(b string) { e.log(job, "board: "+b) })
	case pinterest.TargetPin:
		return e.client.ScrapePin(ctx, target.PinID, handle)
	case pinterest.TargetSearch:
		return e.client.ScrapeSearch(ctx, target.Query, 1000, handle)
	default:
		return fmt.Errorf("unsupported target kind %q", target.Kind)
	}
}

func (e *Engine) worker(ctx context.Context, job *Job, tasks <-chan task, wg *sync.WaitGroup) {
	defer wg.Done()
	for t := range tasks {
		if ctx.Err() != nil {
			return
		}
		e.downloadOne(ctx, job, t)
	}
}

func (e *Engine) downloadOne(ctx context.Context, job *Job, t task) {
	dest := e.store.PathFor(t.pin, t.media, t.idx)

	if e.store.Exists(dest) {
		job.incSkipped()
		_ = e.store.WriteSidecar(dest, t.pin)
		e.emitItem(job, t, dest, true, "")
		return
	}

	n, err := e.downloadWithRetry(ctx, t.media.URL, dest)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		job.incFailed()
		e.emitItem(job, t, "", false, err.Error())
		return
	}
	job.addBytes(n)
	job.incCompleted()
	_ = e.store.WriteSidecar(dest, t.pin)
	e.emitItem(job, t, dest, false, "")
}

func (e *Engine) downloadWithRetry(ctx context.Context, url, dest string) (int64, error) {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			delay := backoff(attempt)
			var rle *pinterest.RateLimitError
			if errors.As(lastErr, &rle) && rle.RetryAfter > 0 {
				delay = rle.RetryAfter
			}
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
		n, err := e.streamToFile(ctx, url, dest)
		if err == nil {
			return n, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, errNoFFmpeg) {
			return 0, err
		}
		lastErr = err
	}
	return 0, lastErr
}

// streamToFile downloads url to a temp file then atomically renames it into
// place, so interrupted downloads never leave a half-written final file.
func (e *Engine) streamToFile(ctx context.Context, url, dest string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	if strings.Contains(url, ".m3u8") {
		return e.downloadHLS(ctx, url, dest)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	n, err := e.client.Download(ctx, url, f)
	closeErr := f.Close()
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	if closeErr != nil {
		os.Remove(tmp)
		return 0, closeErr
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return n, nil
}

// downloadHLS assembles an HLS (.m3u8) stream into an MP4 with ffmpeg. It
// bypasses the CDN rate limiter (HLS pins are rare) but honors cancellation.
func (e *Engine) downloadHLS(ctx context.Context, url, dest string) (int64, error) {
	if e.ffmpegPath == "" {
		return 0, errNoFFmpeg
	}
	tmp := dest + ".part"
	cmd := exec.CommandContext(ctx, e.ffmpegPath,
		"-y", "-loglevel", "error",
		"-user_agent", pinterest.UserAgent(),
		"-i", url,
		"-c", "copy", "-bsf:a", "aac_adtstoasc",
		"-f", "mp4", tmp,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		os.Remove(tmp)
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		msg := strings.TrimSpace(string(out))
		if len(msg) > 200 {
			msg = msg[len(msg)-200:]
		}
		return 0, fmt.Errorf("ffmpeg: %v: %s", err, msg)
	}
	fi, err := os.Stat(tmp)
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return fi.Size(), nil
}

// Snapshots returns the current state of all jobs (newest activity first is the
// caller's concern; map order is not guaranteed).
func (e *Engine) Snapshots() []JobSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]JobSnapshot, 0, len(e.jobs))
	for _, j := range e.jobs {
		out = append(out, j.snapshot())
	}
	return out
}

func (e *Engine) emitJob(job *Job) {
	if e.emit != nil {
		e.emit("job:progress", job.snapshot())
	}
}

func (e *Engine) emitItem(job *Job, t task, file string, skipped bool, errMsg string) {
	if e.emit == nil {
		return
	}
	e.emit("job:item", ItemEvent{
		JobID:   job.ID,
		PinID:   t.pin.ID,
		Thumb:   t.pin.Thumb,
		File:    file,
		Type:    string(t.media.Type),
		Width:   t.media.Width,
		Height:  t.media.Height,
		Skipped: skipped,
		Error:   errMsg,
	})
	e.emitJob(job)
}

func (e *Engine) log(job *Job, msg string) {
	if e.emit != nil {
		e.emit("log", map[string]string{"jobId": job.ID, "msg": msg})
	}
}

func backoff(attempt int) time.Duration {
	d := time.Duration(1<<uint(attempt)) * 500 * time.Millisecond
	if d > 15*time.Second {
		d = 15 * time.Second
	}
	return d
}
