// Package storage decides output paths, skips already-downloaded files, and
// optionally writes metadata sidecars.
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"PinterestDL/internal/pinterest"
)

// Store maps pins to files on disk under a root directory.
type Store struct {
	root            string
	organizeByBoard bool
	sidecar         bool
}

// New creates a Store.
func New(root string, organizeByBoard, sidecar bool) *Store {
	return &Store{root: root, organizeByBoard: organizeByBoard, sidecar: sidecar}
}

// PathFor returns the destination file path for one media item of a pin. idx
// distinguishes items of a carousel pin.
func (s *Store) PathFor(p pinterest.Pin, m pinterest.Media, idx int) string {
	dir := s.root
	if s.organizeByBoard {
		if owner := sanitize(p.Owner); owner != "" {
			dir = filepath.Join(dir, owner)
		}
		if board := sanitize(p.BoardName); board != "" {
			dir = filepath.Join(dir, board)
		}
	}
	ext := m.Ext
	if ext == "" {
		ext = ".jpg"
	}
	name := p.ID
	if idx > 0 {
		name = fmt.Sprintf("%s_%d", p.ID, idx)
	}
	return filepath.Join(dir, name+ext)
}

// Exists reports whether a non-empty file already lives at path.
func (s *Store) Exists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Size() > 0
}

// WriteSidecar writes a <name>.json metadata file next to a media file. It is a
// no-op unless sidecars are enabled.
func (s *Store) WriteSidecar(mediaPath string, p pinterest.Pin) error {
	if !s.sidecar {
		return nil
	}
	meta := map[string]any{
		"id":            p.ID,
		"title":         p.Title,
		"description":   p.Description,
		"link":          p.Link,
		"board":         p.BoardName,
		"owner":         p.Owner,
		"dominantColor": p.DominantColor,
		"sourceUrl":     "https://www.pinterest.com/pin/" + p.ID + "/",
		"media":         p.Media,
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	ext := filepath.Ext(mediaPath)
	jsonPath := strings.TrimSuffix(mediaPath, ext) + ".json"
	return os.WriteFile(jsonPath, b, 0o644)
}

// sanitize makes a string safe to use as a single path component.
func sanitize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"/", "-", "\\", "-", ":", "-", "*", "-", "?", "-",
		"\"", "-", "<", "-", ">", "-", "|", "-", "\n", " ", "\t", " ",
	)
	s = replacer.Replace(s)
	s = strings.Trim(s, ". ")
	if len(s) > 80 {
		s = s[:80]
	}
	if s == "" {
		return "untitled"
	}
	return s
}
