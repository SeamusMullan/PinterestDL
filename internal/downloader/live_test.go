//go:build live

// Live end-to-end test of the full engine pipeline. Run:
//
//	go test -tags live -run TestLiveEngine -v ./internal/downloader
package downloader

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"PinterestDL/internal/config"
	"PinterestDL/internal/pinterest"
	"PinterestDL/internal/storage"
)

func TestLiveEngine(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.OutputDir = tmp
	cfg.Concurrency = 4

	client := pinterest.NewClient()
	store := storage.New(tmp, true, true)
	eng := New(client, store, cfg, func(event string, data any) {})

	// A single pin: small, fast, deterministic.
	id, err := eng.StartJob("https://www.pinterest.com/pin/24769866696875134/")
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}

	deadline := time.Now().Add(40 * time.Second)
	var snap JobSnapshot
	for time.Now().Before(deadline) {
		for _, s := range eng.Snapshots() {
			if s.ID == id {
				snap = s
			}
		}
		if snap.Status == "done" || snap.Status == "error" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Logf("job: status=%s completed=%d skipped=%d failed=%d bytes=%d err=%q",
		snap.Status, snap.Completed, snap.Skipped, snap.Failed, snap.Bytes, snap.Error)

	if snap.Status != "done" {
		t.Fatalf("job did not finish cleanly: %s (%s)", snap.Status, snap.Error)
	}
	if snap.Completed == 0 {
		t.Fatal("no media downloaded")
	}

	var files, sidecars int
	var bytes int64
	filepath.WalkDir(tmp, func(p string, d fs.DirEntry, _ error) error {
		if d == nil || d.IsDir() {
			return nil
		}
		fi, _ := os.Stat(p)
		if strings.HasSuffix(p, ".json") {
			sidecars++
		} else {
			files++
			if fi != nil {
				bytes += fi.Size()
			}
		}
		return nil
	})
	t.Logf("on disk: %d media files (%d bytes), %d sidecars", files, bytes, sidecars)
	if files == 0 || bytes == 0 {
		t.Fatal("expected media files on disk")
	}
	if sidecars == 0 {
		t.Fatal("expected metadata sidecars")
	}
}
