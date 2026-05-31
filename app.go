package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/oauth2"

	"PinterestDL/internal/config"
	"PinterestDL/internal/downloader"
	"PinterestDL/internal/pinterest"
	"PinterestDL/internal/storage"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound application. Every exported method is callable from the
// Svelte frontend.
type App struct {
	ctx context.Context

	mu     sync.Mutex
	cfg    config.Config
	client *pinterest.Client
	engine *downloader.Engine

	api   *pinterest.APIClient
	token *oauth2.Token
}

// NewApp creates a new App.
func NewApp() *App {
	return &App{}
}

// startup loads config, restores any saved OAuth token, and builds the engine.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	cfg, err := config.Load()
	if err != nil {
		wruntime.LogErrorf(ctx, "load config: %v", err)
	}
	a.cfg = cfg
	a.token, _ = loadToken()
	a.rebuild()

	// Resume jobs that were still in flight when the app last closed.
	for _, in := range a.engine.InterruptedInputs() {
		if _, err := a.engine.StartJob(in); err != nil {
			wruntime.LogErrorf(ctx, "resume %q: %v", in, err)
		}
	}
}

// rebuild reconstructs the HTTP client, store, and engine from current config.
// Callers must hold a.mu (except startup, which runs before any binding call).
func (a *App) rebuild() {
	client := pinterest.NewClient()
	if a.cfg.AuthMode == config.ModeCookie && a.cfg.SessionCookie != "" {
		client.SetSessionCookie(a.cfg.SessionCookie)
	}
	store := storage.New(a.cfg.OutputDir, a.cfg.OrganizeByBoard, a.cfg.WriteSidecar)
	emit := func(event string, data any) {
		if a.ctx != nil {
			wruntime.EventsEmit(a.ctx, event, data)
		}
	}
	a.client = client
	a.engine = downloader.New(client, store, a.cfg, emit)
	if p, err := historyPath(); err == nil {
		a.engine.EnableHistory(p)
	}

	if a.cfg.AuthMode == config.ModeOAuth && a.token != nil && a.cfg.OAuthClientID != "" {
		a.api = pinterest.NewAPIClient(a.ctx, a.cfg.OAuthClientID, a.cfg.OAuthClientSecret, a.token)
	}
}

// --- Config -----------------------------------------------------------------

// GetConfig returns the current settings.
func (a *App) GetConfig() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SaveConfig persists settings and rebuilds the engine.
func (a *App) SaveConfig(cfg config.Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := config.Save(cfg); err != nil {
		return err
	}
	a.cfg = cfg
	a.rebuild()
	return nil
}

// --- Targets & jobs ---------------------------------------------------------

// DetectTarget parses input and returns the recognized target (for UI preview).
func (a *App) DetectTarget(input string) (pinterest.Target, error) {
	return pinterest.ParseTarget(input)
}

// StartJob begins downloading the given URL or search phrase, returning a job id.
func (a *App) StartJob(input string) (string, error) {
	a.mu.Lock()
	engine := a.engine
	a.mu.Unlock()
	if engine == nil {
		return "", fmt.Errorf("engine not ready")
	}
	return engine.StartJob(input)
}

// CancelJob stops a running job.
func (a *App) CancelJob(id string) {
	a.mu.Lock()
	engine := a.engine
	a.mu.Unlock()
	if engine != nil {
		engine.CancelJob(id)
	}
}

// Jobs returns snapshots of all jobs this session.
func (a *App) Jobs() []downloader.JobSnapshot {
	a.mu.Lock()
	engine := a.engine
	a.mu.Unlock()
	if engine == nil {
		return nil
	}
	return engine.Snapshots()
}

// --- Cookie auth ------------------------------------------------------------

// SaveCookie stores the session cookie, switches to cookie mode, and rebuilds.
func (a *App) SaveCookie(value string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.SessionCookie = value
	a.cfg.AuthMode = config.ModeCookie
	if err := config.Save(a.cfg); err != nil {
		return err
	}
	a.rebuild()
	return nil
}

// --- Official OAuth API -----------------------------------------------------

// OAuthLogin runs the browser OAuth flow and persists the token.
func (a *App) OAuthLogin() error {
	a.mu.Lock()
	id, secret := a.cfg.OAuthClientID, a.cfg.OAuthClientSecret
	a.mu.Unlock()

	tok, err := pinterest.OAuthLogin(a.ctx, id, secret)
	if err != nil {
		return err
	}
	if err := saveToken(tok); err != nil {
		wruntime.LogErrorf(a.ctx, "save token: %v", err)
	}
	a.mu.Lock()
	a.token = tok
	a.cfg.AuthMode = config.ModeOAuth
	_ = config.Save(a.cfg)
	a.rebuild()
	a.mu.Unlock()
	return nil
}

// OAuthConnected reports whether a usable token exists.
func (a *App) OAuthConnected() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.token != nil && a.api != nil
}

// ListMyBoards lists the logged-in user's own boards (OAuth mode).
func (a *App) ListMyBoards() ([]pinterest.Board, error) {
	a.mu.Lock()
	api := a.api
	a.mu.Unlock()
	if api == nil {
		return nil, fmt.Errorf("not connected — log in with Pinterest first")
	}
	return api.MyBoards(a.ctx)
}

// DownloadMyBoard downloads one of the user's own boards via the official API.
func (a *App) DownloadMyBoard(boardID, name string) (string, error) {
	a.mu.Lock()
	engine, api := a.engine, a.api
	a.mu.Unlock()
	if engine == nil || api == nil {
		return "", fmt.Errorf("not connected")
	}
	label := name
	if label == "" {
		label = "board " + boardID
	}
	return engine.StartAPIBoardJob(api, boardID, label), nil
}

// --- Filesystem helpers -----------------------------------------------------

// PickFolder opens a native directory picker and returns the chosen path.
func (a *App) PickFolder() (string, error) {
	return wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:            "Choose download folder",
		DefaultDirectory: a.cfg.OutputDir,
	})
}

// OpenFolder reveals a path in the system file manager.
func (a *App) OpenFolder(path string) error {
	if path == "" {
		path = a.cfg.OutputDir
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("explorer", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// --- token persistence ------------------------------------------------------

func tokenPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "PinterestDL", "token.json"), nil
}

func historyPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "PinterestDL", "history.json"), nil
}

func saveToken(tok *oauth2.Token) error {
	p, err := tokenPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func loadToken() (*oauth2.Token, error) {
	p, err := tokenPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, err
	}
	return &tok, nil
}
