package downloader

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// JobStatus is the lifecycle state of a download job.
type JobStatus string

const (
	StatusQueued   JobStatus = "queued"
	StatusRunning  JobStatus = "running"
	StatusDone     JobStatus = "done"
	StatusError    JobStatus = "error"
	StatusCanceled JobStatus = "canceled"
)

// Job tracks one user request (a board, profile, pin, or search) end to end.
// Counters are updated concurrently by download workers, so they are atomic.
type Job struct {
	ID    string
	Label string
	Input string // original user input, for resume across restarts

	total     int64
	completed int64
	skipped   int64
	failed    int64
	bytes     int64

	mu        sync.Mutex
	status    JobStatus
	errMsg    string
	startedAt time.Time
	cancel    context.CancelFunc
}

// JobSnapshot is an immutable view of a Job, safe to send to the frontend.
type JobSnapshot struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Input     string  `json:"input"`
	Status    string  `json:"status"`
	Total     int64   `json:"total"`
	Completed int64   `json:"completed"`
	Skipped   int64   `json:"skipped"`
	Failed    int64   `json:"failed"`
	Bytes     int64   `json:"bytes"`
	Error     string  `json:"error"`
	SpeedBps  float64 `json:"speedBps"`
	ElapsedMs int64   `json:"elapsedMs"`
}

// ItemEvent is emitted for each media item as it is downloaded or skipped, so
// the gallery can render thumbnails live.
type ItemEvent struct {
	JobID   string `json:"jobId"`
	PinID   string `json:"pinId"`
	Thumb   string `json:"thumb"`
	File    string `json:"file"`
	Type    string `json:"type"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Skipped bool   `json:"skipped"`
	Error   string `json:"error"`
}

func (j *Job) addTotal(n int64)   { atomic.AddInt64(&j.total, n) }
func (j *Job) incCompleted()      { atomic.AddInt64(&j.completed, 1) }
func (j *Job) incSkipped()        { atomic.AddInt64(&j.skipped, 1) }
func (j *Job) incFailed()         { atomic.AddInt64(&j.failed, 1) }
func (j *Job) addBytes(n int64)   { atomic.AddInt64(&j.bytes, n) }

func (j *Job) setStatus(s JobStatus) {
	j.mu.Lock()
	j.status = s
	j.mu.Unlock()
}

func (j *Job) setError(msg string) {
	j.mu.Lock()
	j.errMsg = msg
	j.mu.Unlock()
}

func (j *Job) snapshot() JobSnapshot {
	j.mu.Lock()
	status, errMsg, started := j.status, j.errMsg, j.startedAt
	j.mu.Unlock()

	elapsed := time.Since(started)
	bytes := atomic.LoadInt64(&j.bytes)
	var speed float64
	if elapsed > 0 {
		speed = float64(bytes) / elapsed.Seconds()
	}
	return JobSnapshot{
		ID:        j.ID,
		Label:     j.Label,
		Input:     j.Input,
		Status:    string(status),
		Total:     atomic.LoadInt64(&j.total),
		Completed: atomic.LoadInt64(&j.completed),
		Skipped:   atomic.LoadInt64(&j.skipped),
		Failed:    atomic.LoadInt64(&j.failed),
		Bytes:     bytes,
		Error:     errMsg,
		SpeedBps:  speed,
		ElapsedMs: elapsed.Milliseconds(),
	}
}
