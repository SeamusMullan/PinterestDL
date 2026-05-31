// Package config loads and persists user settings as JSON in the OS config dir.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// AuthMode selects how the app authenticates to Pinterest.
type AuthMode string

const (
	ModePublic AuthMode = "public" // scrape public content, no login
	ModeCookie AuthMode = "cookie" // reuse a browser session for own private boards
	ModeOAuth  AuthMode = "oauth"  // official v5 API, own boards only
)

// Config holds all persisted user settings.
type Config struct {
	OutputDir       string   `json:"outputDir"`
	Concurrency     int      `json:"concurrency"`  // parallel download workers
	ScrapeRPS       float64  `json:"scrapeRps"`    // requests/sec to pinterest.com
	DownloadRPS     float64  `json:"downloadRps"`  // requests/sec to the CDN
	AuthMode        AuthMode `json:"authMode"`
	SessionCookie   string   `json:"sessionCookie"`
	WriteSidecar    bool     `json:"writeSidecar"`
	DownloadVideos  bool     `json:"downloadVideos"`
	OrganizeByBoard bool     `json:"organizeByBoard"`
	SearchLimit     int      `json:"searchLimit"` // max pins per search job; 0 = unlimited

	// Official API (ModeOAuth). Created at https://developers.pinterest.com.
	OAuthClientID     string `json:"oauthClientId"`
	OAuthClientSecret string `json:"oauthClientSecret"`
}

// Default returns sensible defaults.
func Default() Config {
	home, _ := os.UserHomeDir()
	return Config{
		OutputDir:       filepath.Join(home, "Downloads", "PinterestDL"),
		Concurrency:     8,
		ScrapeRPS:       4,
		DownloadRPS:     16,
		AuthMode:        ModePublic,
		WriteSidecar:    false,
		DownloadVideos:  true,
		OrganizeByBoard: true,
		SearchLimit:     1000,
	}
}

// Path returns the config file location, e.g. ~/.config/PinterestDL/config.json.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "PinterestDL", "config.json"), nil
}

// Load reads the config file, falling back to defaults for any missing fields.
func Load() (Config, error) {
	cfg := Default()
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Default(), err
	}
	cfg.normalize()
	return cfg, nil
}

// Save writes the config file, creating the directory if needed.
func Save(cfg Config) error {
	cfg.normalize()
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func (c *Config) normalize() {
	if c.Concurrency < 1 {
		c.Concurrency = 1
	}
	if c.Concurrency > 64 {
		c.Concurrency = 64
	}
	if c.ScrapeRPS <= 0 {
		c.ScrapeRPS = 4
	}
	if c.DownloadRPS <= 0 {
		c.DownloadRPS = 16
	}
	if c.AuthMode == "" {
		c.AuthMode = ModePublic
	}
	if c.SearchLimit < 0 {
		c.SearchLimit = 0
	}
	if c.OutputDir == "" {
		c.OutputDir = Default().OutputDir
	}
}
