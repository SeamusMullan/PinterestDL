//go:build live

// Live smoke tests against real Pinterest endpoints. Run explicitly:
//
//	go test -tags live -run TestLive -v ./internal/pinterest
//
// These make network requests and may be flaky or blocked depending on IP and
// Pinterest's anti-bot posture; they are excluded from the normal test run.
package pinterest

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveSearch(t *testing.T) {
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var pins []Pin
	err := c.ScrapeSearch(ctx, "golden retriever puppy", 12, func(batch []Pin) {
		pins = append(pins, batch...)
	})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	t.Logf("search returned %d pins", len(pins))
	if len(pins) == 0 {
		t.Fatal("expected at least one pin from search")
	}
	if len(pins[0].Media) == 0 || !strings.Contains(pins[0].Media[0].URL, "pinimg.com") {
		t.Fatalf("first pin has no pinimg media: %+v", pins[0])
	}
	t.Logf("sample media: %s (%dx%d)", pins[0].Media[0].URL, pins[0].Media[0].Width, pins[0].Media[0].Height)
}

func TestLiveDownloadAndPin(t *testing.T) {
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Grab one pin via search.
	var pins []Pin
	if err := c.ScrapeSearch(ctx, "mountain landscape", 4, func(b []Pin) { pins = append(pins, b...) }); err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(pins) == 0 {
		t.Fatal("no pins")
	}
	pin := pins[0]

	// Download its media to disk.
	f, err := os.CreateTemp(t.TempDir(), "pdl-*"+pin.Media[0].Ext)
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.Download(ctx, pin.Media[0].URL, f)
	f.Close()
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	t.Logf("downloaded %d bytes to %s", n, f.Name())
	if n < 1000 {
		t.Fatalf("file suspiciously small: %d bytes", n)
	}

	// Re-fetch the same pin by id via the single-pin path.
	var single []Pin
	if err := c.ScrapePin(ctx, pin.ID, func(b []Pin) { single = append(single, b...) }); err != nil {
		t.Fatalf("ScrapePin(%s): %v", pin.ID, err)
	}
	if len(single) == 0 || len(single[0].Media) == 0 {
		t.Fatalf("ScrapePin returned no media for %s", pin.ID)
	}
	t.Logf("ScrapePin %s -> %d media, url=%s", pin.ID, len(single[0].Media), single[0].Media[0].URL)
}

func TestLiveProfileBoard(t *testing.T) {
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	boards, err := c.UserBoards(ctx, "pinterest")
	if err != nil {
		t.Fatalf("UserBoards failed: %v", err)
	}
	t.Logf("user 'pinterest' has %d boards", len(boards))
	if len(boards) == 0 {
		t.Skip("no boards returned (may require auth)")
	}
	if len(boards) <= 50 {
		t.Errorf("expected pagination beyond one 50-board page, got %d", len(boards))
	}

	b := boards[0]
	t.Logf("feeding board %q (id=%s, %d pins)", b.Name, b.ID, b.PinCount)
	var pins []Pin
	err = c.feed(ctx, "BoardFeedResource", b.URL, map[string]any{"board_id": b.ID, "page_size": 25}, 30, func(batch []Pin) {
		pins = append(pins, batch...)
	})
	if err != nil {
		t.Fatalf("board feed failed: %v", err)
	}
	t.Logf("board returned %d pins", len(pins))
	if len(pins) == 0 {
		t.Fatal("expected at least one pin from board feed")
	}
}
