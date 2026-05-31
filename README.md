# PinterestDL

A fast desktop app for downloading media from Pinterest boards, profiles, pins,
and searches. Go backend (parallel downloads, rate limiting, resume) with a
Wails + Svelte GUI.

> ⚠️ **Personal use only.** The default modes use Pinterest's internal web
> endpoints, which is against Pinterest's Terms of Service. Use this only for
> your own content, keep request rates polite, and never access other people's
> private boards. An official-API mode is included for ToS-friendly access to
> your own account.

## Features

- **Targets:** a board URL, a whole profile (all boards), individual pins
  (incl. `pin.it` shortlinks), or a search phrase.
- **Full resolution:** grabs original images and direct-MP4 videos; handles
  carousels and story pins.
- **Fast & polite:** worker pool with configurable concurrency, two token-bucket
  rate limiters (Pinterest API vs. CDN), exponential backoff, and `429` handling.
- **Resume / dedup:** skips files already downloaded; atomic writes (no partial
  files).
- **Three auth modes:**
  1. **Public** — scrape public boards/pins, no login.
  2. **Cookie session** — paste your browser `_pinterest_sess` cookie to reach
     your own private/secret boards.
  3. **Official API (OAuth)** — register a Pinterest app for ToS-friendly access
     to your own boards. Pinterest requires an **HTTPS** redirect URI: add
     `https://localhost:8973/callback` to your app's redirect URIs. The app
     serves this loopback callback over TLS with a self-signed cert, so your
     browser shows a one-time "not private" warning to accept during login.
- **Live GUI:** thumbnail gallery, per-job progress, speed, cancel, open-folder.

## Requirements

- Go 1.23+
- Node.js 18+ and npm
- [Wails v2](https://wails.io) CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- **macOS:** Xcode Command Line Tools.
- **Linux:** `gcc`, `libgtk-3-dev`, `libwebkit2gtk-4.0-dev` (or `4.1`).
- **Windows:** no extra toolchain — cross-compiles from macOS/Linux (Wails v2
  uses a pure-Go WebView2 loader). WebView2 runtime is auto-bundled. Runtime not
  yet tested on Windows hardware.
- **ffmpeg** (optional): only needed to save HLS-only videos. Without it, such
  pins are skipped; direct-MP4 videos and all images work regardless.

Run `wails doctor` to check your toolchain.

## Develop & build

```bash
wails dev                              # hot-reload dev mode
wails build                            # native build -> build/bin/ (.app on macOS, binary on Linux)
wails build -platform windows/amd64    # cross-compile a Windows .exe from macOS/Linux
```

## Usage

1. Open the app, go to **Settings**, and pick a download folder + concurrency.
2. (Optional) In **Account**, paste a session cookie or connect via OAuth for
   private boards.
3. In **Download**, paste a Pinterest URL (or a search phrase) and hit
   **Download**. Watch progress and thumbnails fill in live.

Files are saved as `<outdir>/<owner>/<board>/<pinid>.<ext>` (folder layout and an
optional `.json` metadata sidecar are configurable).

Config and OAuth token live in the OS config dir, e.g.
`~/.config/PinterestDL/` (Linux) or `~/Library/Application Support/PinterestDL/`
(macOS).

## How it works

Pinterest's website is driven by an internal "resource" API
(`/resource/<Name>/get/`) that returns JSON. The app loads a page once to obtain
session cookies, then calls those resource endpoints with the headers Pinterest's
WAF requires (notably `X-Pinterest-PWS-Handler`). Media itself is streamed from
the public `i.pinimg.com` / `v.pinimg.com` CDN. The official mode instead uses
the documented [v5 REST API](https://developers.pinterest.com/docs/api/v5/).

## Tests

```bash
go test ./...                                   # unit tests (parser, target parsing)
go test -tags live -run TestLive -v ./...       # live network smoke tests (may be flaky)
```

## Project layout

```
main.go, app.go            Wails bootstrap + frontend-bound methods
internal/pinterest/        HTTP client, scraper, v5 API client, parsing, OAuth
internal/downloader/       worker-pool engine, rate limiting, jobs
internal/config/           settings persistence
internal/storage/          output paths, dedup, sidecars
frontend/                  Svelte + TypeScript UI
```

## Roadmap

- Runtime testing on Windows (the `.exe` cross-compiles today).
- Mid-file resume (currently resume re-runs interrupted jobs and skips
  already-downloaded files).
