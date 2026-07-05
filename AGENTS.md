# Repository Guidelines

## Project Overview

**NetProbe Pi** is a plug-and-play ONT/NBN network-test kiosk for a **Raspberry Pi 4B** with a Waveshare 7.9" capacitive touchscreen (native 400×1280 portrait, mounted landscape → **160 cols × 25 rows** console). It boots straight to a terminal-UI dashboard (no desktop, no X11), auto-runs an Ookla speedtest every 60 s against a fixed-line connection (calibrated for Aussie Broadband 1000/40 FTTP), stores results in SQLite, colour-codes them against thresholds, and emails a per-session CSV on demand.

> **Status: planning stage. No code exists yet.** The only substantive artifact on disk is [`docs/plan/netprobe-pi-project-plan-v3.0.md`](docs/plan/netprobe-pi-project-plan-v3.0.md) (~994 lines) — it is the **authoritative contract**. Everything in this guide (layout, commands, packages) is the *target* to build toward, not something already present. When asked to implement, scaffold per §4 (layout) and §13 (18-session order) of the plan and cite it. Distinguish "proposed by plan" from "on disk" in your reasoning.

It is also deliberately a **Go learning project**: favour the standard library and heavily-used community packages over convenience layers (the "every package heavily used" standing rule). Write idiomatic Go, not Laravel-shaped Go.

## Architecture & Data Flow

- **Language/target:** Go 1.26 (dev machine only) → **one static ARM64 binary** (`CGO_ENABLED=0`, all deps pure-Go). The Pi carries no compiler/runtime/package manager — only the Ookla Speedtest CLI (plus `cage`/`foot` if the touch spike picks Path B).
- **TUI = Elm architecture (Bubble Tea v2).** The `Model` *is* the app state; `Update(msg) (Model, Cmd)` *is* the state machine (a **pure function**: message in → model out); `View() tea.View` renders. There is **no** separate display-state service.
- **Concurrency rule (memorise this):** **slow work is a `tea.Cmd`** (runs in its own goroutine, result returns as a message); **external events are `Program.Send`-ed**; **`Update` stays pure.** Raw goroutines/channels appear only at the edges (evdev touch reader, once-per-second link monitor), bridged to messages.
- **Boundaries are one/two-method interfaces with hand-written fakes** — `Runner` (exec), `Dialer` (WAN probe), `Sender` (email), `touch.Provider`. Pure logic is split from I/O (e.g. `speedtest.ParseResult` pure + table-tested vs. `Service.Run` thin exec wrapper). Effectively ports-and-adapters without the name.
- **Errors are values** — `(T, error)`, wrapped with `fmt.Errorf("...: %w", err)`, matched with `errors.As`. No exceptions/panics for control flow.

Runtime data flow:

```mermaid
flowchart LR
  boot["tui/boot<br/>link→DHCP→WAN"] --> dash["tui/dashboard"]
  dash -->|"tea.Cmd (goroutine)"| st["speedtest.Service"]
  st -->|"testCompletedMsg / *SpeedtestError"| dash
  dash --> store["store (SQLite/WAL)"]
  touch["touch.Provider"] -->|"tapMsg via Program.Send"| dash
  linkmon["link monitor"] -->|"linkUp/DownMsg"| session["session lifecycle"]
  dash -->|"on demand"| email["email (CSV + SMTP)"]
```

Failed speedtests are **persisted, not swallowed**: a `failed` row with `failure_reason` and null metrics. Averages/threshold colouring use `completed` rows only; failed rows render red in history.

## Key Directories

Standard Go layout — module `github.com/<you>/netprobe` (placeholder owner):

| Path | Purpose |
|------|---------|
| `cmd/netprobe/` | cobra entrypoints; **all constructor wiring lives in `main.go`** (`run.go`, `diagnostics.go`, `migrate.go`) |
| `internal/config/` | `Config` struct; `.env` load + struct-tag parsing + defaults |
| `internal/netinfo/` | `ip -j` JSON parsing, resolv.conf, `WaitForInterface` |
| `internal/wancheck/` | TCP probe to `8.8.8.8:53` behind a `Dialer` interface |
| `internal/speedtest/` | `ParseResult` (pure) + `Service` over a `Runner` interface (ctx timeout) |
| `internal/staticip/` | `.network` file generation + `networkctl` runner (static-IP fallback) |
| `internal/store/` | `Open()` w/ pragmas, embedded goose migrations, hand-written repositories |
| `internal/email/` | CSV builder + go-mail sender behind a `Sender` interface |
| `internal/clock/`, `internal/session/` | NTP-sync status; session open/grace/close/reopen/orphan state machine |
| `internal/touch/` | `Provider` interface, `TapEvent`, `EvdevProvider` / `TerminalProvider` (no TUI imports) |
| `internal/tui/{boot,dashboard,staticip,style}/` | per-screen Bubble Tea models + shared lipgloss styles |
| `migrations/` | numbered SQL, embedded via `embed.FS` (`0001_create_sessions.sql`, …) |
| `testdata/` | fixtures (captured `ip -j` JSON, Ookla JSON, recorded `touch_events.bin`, `*.golden`) |
| `scripts/` | `install.sh`, `netprobe.service`, `build-image.sh` (pi-gen) |
| `spike/` | Session-2 throwaway PoCs (touch-evdev, touch-cage) |

## Development Commands

All defined in the plan's Makefile (§10) — targets `test lint build build-pi deploy`:

```bash
# One-time module init (Session 1)
go mod init github.com/<you>/netprobe && go mod edit -go=1.26

make test    # go test -race ./...            — race detector ALWAYS on
make lint    # golangci-lint run
make build   # go build -o bin/netprobe ./cmd/netprobe   (native dev build)

# Static ARM64 Pi binary (pure-Go, no toolchain on the Pi ever):
make build-pi
#   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
#     -ldflags="-s -w -X main.version=$(VERSION)" -o bin/netprobe-arm64 ./cmd/netprobe

make deploy  # build-pi, then: scp bin/netprobe-arm64 pi@netprobe.local:/tmp/netprobe
             # ssh ... 'sudo install -m 755 /tmp/netprobe /opt/netprobe/netprobe && sudo systemctl restart netprobe'
```

Runtime CLI (cobra): `netprobe run` (kiosk TUI), `netprobe diagnostics` (one-shot, table output), `netprobe migrate` (goose up; also auto-runs at startup), `netprobe version`. Launched on the Pi by the `netprobe.service` systemd unit (root, owns tty1). Logs: `journalctl -u netprobe`. Field update = replace one file + restart one service.

## Code Conventions & Common Patterns

- **Formatting:** `gofmt` is law (no style debates); `golangci-lint run` must be clean every session. `go fix ./...` modernises. No explicit line length — defer to gofmt.
- **Naming:** exported = Capitalised; packages small lowercase single nouns (`netinfo`, `store`, `touch`); types PascalCase; error types suffixed `Error` (`*SpeedtestError`); interfaces named by role, **consumer-defined where used** (`Runner`, `Dialer`, `Sender`, `Provider`); Bubble Tea messages `lowerCamel`+`Msg` (`testFailedMsg`, `tapMsg`, `linkDownMsg`); constructors `New`; DB columns `snake_case`; env keys `UPPER_SNAKE`; migrations `NNNN_snake_case.sql`; `_test.go` beside code.
- **Error handling:** errors-as-values + `%w` wrapping + `errors.As`; validate **before** side effects (`staticip`); nullable DB columns → `sql.NullFloat64`/`sql.NullString` at the scan boundary → plain Go + a status field in the domain struct; no automatic retries (user taps `[R] Retry DHCP`).
- **Async:** `tea.Cmd` for slow work; `tea.Tick` for clock/countdown; `exec.CommandContext` + `context.WithTimeout` (90 s speedtest); goroutine→`Program.Send` bridge at edges only. Session decision logic is a **pure state machine** (unit-tested without goroutines; race detector covers plumbing).
- **DI / config / state:** **no DI container** — manual constructor injection wired visibly in `cmd/netprobe/main.go` (this is a feature). Config in `internal/config` via `godotenv` + `caarlos0/env` struct tags with `envDefault`; **SMTP/credentials only ever in `.env`**, never committed. Persistent state in SQLite via hand-written repositories.
- **Logging/observability:** stdlib `log/slog` → stderr → journal. No metrics/tracing; in-UI signals only (`⏱?` until NTP sync, WAN glyph, red failed rows). No documented log-level/key policy — keep it minimal.
- **Module organization:** `internal/` hides packages from external import; `internal/*` service layers are built and hardware-proven **before** the TUI; keep pure logic separable and golden/table-testable.

## Important Files

- `docs/plan/netprobe-pi-project-plan-v3.0.md` — **the spec.** §3 stack, §4 layout, §5 schema (`sessions`, `test_results`), §6 feature deep-dives, §8 testing, §9 config keys, §10 Makefile, §11 `install.sh`, §12 systemd unit, §13 session order, §15 decision log (21 entries).
- Planned entrypoint: `cmd/netprobe/main.go` (cobra root + all wiring).
- Planned config surface (`.env` → `internal/config.Config`): `TEST_INTERVAL=60`, `LINK_TIMEOUT=30`, `LINK_LOSS_GRACE=10`, `WAN_PROBE_HOST=8.8.8.8`, `WAN_PROBE_PORT=53`, `WAN_PROBE_TIMEOUT=5.0`, `NETWORK_INTERFACE=eth0`, `APP_TIMEZONE=Australia/Brisbane`, `HISTORY_DISPLAY=12`, `SPEEDTEST_BINARY=/usr/bin/speedtest`, `SPEEDTEST_TIMEOUT=90`, `TOUCH_PROVIDER=evdev`, `TOUCH_DEVICE=auto`, `TOUCH_ROTATION=90`.
- `.idea/` is JetBrains (GoLand) metadata — not source.

## Runtime / Tooling Preferences

- **Go 1.26** toolchain on the dev machine only; nothing in the plan requires 1.26-only language features (`go mod edit -go=1.26` is optional).
- **`CGO_ENABLED=0` always** — the SQLite driver is pure-Go (`modernc.org/sqlite`) specifically so cross-compilation stays a single command. Do not introduce cgo dependencies.
- Key packages (all "heavily used" per the standing rule): `charm.land/bubbletea/v2` + `bubbles/v2` + `lipgloss/v2` (TUI), `github.com/spf13/cobra` (CLI), `modernc.org/sqlite` + stdlib `database/sql` (DB), `github.com/pressly/goose/v3` (migrations via `embed.FS`), `github.com/wneessen/go-mail` (SMTP), `github.com/holoplot/go-evdev` (touch), `github.com/joho/godotenv` + `github.com/caarlos0/env/v11` (config), stdlib `log/slog` (logging). Prefer stdlib (`encoding/csv`, `net/netip`, `exec`) elsewhere.
- Target device OS: Raspberry Pi OS Lite 64-bit (Bookworm); network via **systemd-networkd + systemd-resolved** (NetworkManager disabled). Deployment on disk = 3 files: binary, `.env`, `netprobe.sqlite`.

## Testing & QA

- **Framework:** stdlib `testing` + `github.com/stretchr/testify` (`require`/`assert`). **Strict TDD**: write failing tests first, watch them fail for the right reason, implement to green, refactor, commit — every session.
- **Command:** `go test -race ./...` — **the race detector is always on.**
- **Patterns:** table-driven tests with `t.Run`; **hand-written fake structs in `_test.go`** (no mocking library); **golden files** for `View()` output compared at exactly **160×25**, refreshed with an `-update` flag. Nothing in the suite touches real interfaces, sockets, input devices, networkd, SMTP, or the speedtest binary — all sit behind interfaces with fakes; parsing is pure functions fed from `testdata/`.
- **Per-package coverage** is mapped in §8 (e.g. `store` uses temp-file SQLite through real migrations; `touch` decodes `testdata/touch_events.bin`; root wiring runs a headless end-to-end cycle with all fakes bound). No numeric coverage threshold is specified.
- **QA gates:** no CI service is defined — quality is per-session (green race suite + clean `golangci-lint run` + commit). Final gate is Phase 9 / Session 18: edge-case matrix (instant/slow/failed DHCP, WAN offline mid-cycle, missing speedtest binary, malformed JSON, cable-pull grace close, power-pull WAL integrity, unsynced clock), 5× cold-boot consistency, then tag `v1.0.0`. Sessions 1, 2, 10, 17, 18 (🔧) require the physical Pi.
