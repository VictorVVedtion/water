# Water CLI

CDP-powered CLI that turns any webpage into structured commands with JSON output.

## Architecture

- `cmd/water/main.go` — Entry point
- `browser/` — Chrome launcher, session persistence, raw CDP WebSocket client
- `commands/` — Cobra CLI commands (one file per command group)
- `output/` — NDJSON/table/CSV formatters

## Key Design Decisions

- **Raw CDP over WebSocket** instead of chromedp for commands — chromedp closes targets when its context is cancelled, breaking cross-command session persistence
- **Chrome HTTP API** (`PUT /json/new`) for creating persistent page targets
- **Session file** (`~/.water/session.json`) stores Chrome PID, debug URL, and target ID
- **NDJSON output** by default for Agent consumption

## Build & Test

```bash
go build ./cmd/water/
./water open https://example.com
./water eval "document.title"
./water close
```

## Dependencies

- `github.com/chromedp/chromedp` — Chrome launcher utilities (not used for CDP communication)
- `github.com/chromedp/cdproto` — CDP protocol type definitions
- `github.com/gobwas/ws` — Raw WebSocket client for CDP communication
- `github.com/spf13/cobra` — CLI framework
