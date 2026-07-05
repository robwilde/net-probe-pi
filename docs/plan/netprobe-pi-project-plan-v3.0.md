# NetProbe Pi — Project Plan v3.0

**ONT Network Testing Kiosk · Raspberry Pi 4B · Waveshare 7.9" Touchscreen**
**Stack: Go 1.26 · Bubble Tea v2 · SQLite (modernc, pure Go) · testify**

---

## Changelog: v2.1 → v3.0

**The headline change: the implementation language is now Go.** Rationale, briefly: the dominant TUI ecosystem (Bubble
Tea — stable v2 as of Feb 2026), a mature evdev library with ioctl support, goroutines for the async work, and —
decisive for the end goal — a **single static ARM64 binary** cross-compiled from the dev machine, which makes the
distributable `.img` trivially simple. The Pi never gets a compiler, a runtime, or a package manager dependency beyond
the Speedtest CLI.

**Everything domain-level survives from v2.1 unchanged:** the schema (status/failure_reason, nullable metrics), ABB
thresholds, the WAN probe, the ÷125,000 conversion, systemd-networkd + resolved, the KMS/EDID display approach,
tty-ownership service model, session lifecycle, clock-sync handling, the touch spike, the 9-phase / 18-session shape,
and all fifteen logged decisions.

**What the language switch simplifies (components deleted, not translated):**

1. **`DisplayStateService` → gone.** Bubble Tea is the Elm architecture — the Model *is* the display state, `Update()`
   *is* the state machine, and its tests are pure functions (message in → model out).
2. **Raw-ANSI boot phase → gone.** The binary and the TUI start in milliseconds, so `BootScreen` is simply the program's
   first model. One rendering system instead of two.
3. **`ProcessFactory` → gone.** `exec.CommandContext` + `context.WithTimeout` is the stdlib answer; testability comes
   from a two-method `Runner` interface with a hand-written fake.
4. **Exceptions → error values.** `SpeedtestFailedException` becomes a `SpeedtestError` type checked with `errors.As`;
   the failed-row write path is identical.
5. **Manual evdev calibration → gone.** `holoplot/go-evdev` reads the touch controller's absolute-axis min/max via
   ioctl (`AbsInfos()`), so the v2.1 corner-calibration procedure is deleted. Only the 90° rotation transform remains (
   and it's a pure, table-testable function).
6. **The start/poll pattern → `tea.Cmd`.** A command runs in its own goroutine and returns a message when done; the
   render loop never knows the speedtest exists until the result arrives.

**New in this revision:** §3.1 "Go for the PHP developer" (idiom mapping), §10 Makefile & deployment workflow, `--once`
flag dropped (orchestration is covered by model tests; `diagnostics` covers one-shot hardware runs), and five stack
defaults added to the decision log.

---

## Context & Scope

This document is the authoritative project plan for **NetProbe Pi** — a plug-and-play ONT/NBN tester built on the
Raspberry Pi 4B with a Waveshare 7.9" capacitive touchscreen. The original reference implementation is a Python/tkinter
GUI app (SpeedCheck); v2.x planned a PHP/Laravel Zero re-implementation; **v3.0 re-targets Go** as a TUI so the device
runs without a desktop environment, boots fast, uses minimal RAM, deploys as one binary, and produces a simple
distributable image.

The device is designed for testing Aussie Broadband 1000/40 FTTP connections, though the thresholds are configurable.

**The lesson the reference implementation hid from us still applies:** tkinter ran under X11, which silently translated
touchscreen input into pointer events. On a bare console there is no such layer — Bubble Tea uses the same xterm mouse
protocol php-tui did, so the tty1 limitation is identical and the Session 2 spike stands (§6.8).

**A secondary goal of this build:** it is a Go learning project. Stack choices deliberately favour the standard library
and the most heavily used community packages over convenience layers, so the codebase teaches idiomatic Go rather than
Laravel-shaped Go.

---

## 1. Hardware Configuration

### Display: Waveshare 7.9" Capacitive Touch LCD

The panel is **natively 400×1280 portrait**, mounted landscape for an effective 1280×400 canvas. HDMI (video) + USB (
touch/HID).

**Bookworm uses the KMS graphics driver** (`dtoverlay=vc4-kms-v3d`, default), which ignores the legacy `hdmi_group`/
`hdmi_mode`/`hdmi_cvt`/`hdmi_timings`/`display_rotate` firmware settings — KMS reads the panel's EDID. Approach, in
order of preference:

**Step 1 — EDID auto-detect (try first, likely sufficient):** the panel reports 400×1280 via EDID; only console rotation
is needed. Append to the single line in `/boot/firmware/cmdline.txt`:

```
fbcon=rotate:1 consoleblank=0
```

`fbcon=rotate:1` = 90° clockwise (portrait panel → landscape console); use `rotate:3` for the opposite mount.
`consoleblank=0` disables kernel console blanking.

**Step 2 — Force the mode (if EDID fails):** also append `video=HDMI-A-1:400x1280M@60`.

**Step 3 — Legacy firmware path (last resort, requires disabling KMS — avoid):** Waveshare's documented timings, only if
`dtoverlay=vc4-kms-v3d` is commented out:

```ini
hdmi_group=2
hdmi_mode=87
hdmi_timings=400 0 220 32 110 1280 0 10 10 10 0 0 0 60 0 59400000 3
```

Phase 1 (§7) verifies which step this panel needs and records it in `SETUP.md`. Optional clean-boot cosmetics for
`cmdline.txt`: `quiet loglevel=0 vt.global_cursor_default=0 logo.nologo`.

### Console Font

1280×400 with an 8×16 font = **160 columns × 25 rows**. `/etc/default/console-setup`:

```ini
CHARMAP="UTF-8"
CODESET="guess"
FONTFACE="Terminus"
FONTSIZE="8x16"
```

Run `sudo update-initramfs -u` after changing.

### Touch Input — the console problem (unchanged by the language switch)

Bubble Tea receives mouse input via the **xterm mouse protocol** (enabled declaratively through the v2 `tea.View`'s
`MouseMode`). tty1 — the raw Linux virtual console — does not implement that protocol; console mouse support is
gpm-based and serves libgpm clients only. So, exactly as with php-tui, no tap reaches the framework on a bare console.
Two candidate solutions, both prototyped in Session 2:

|                          | **A: Direct evdev reader**                                                                                                           | **B: Wayland kiosk (cage + foot)**                                                          |
|--------------------------|--------------------------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------|
| Mechanism                | goroutine reads `/dev/input/event*` via `holoplot/go-evdev`, maps touch coords → terminal cells, delivers `TapEvent`s over a channel | `cage` compositor runs `foot` running the app; Bubble Tea mouse messages work as documented |
| Extra packages on the Pi | none                                                                                                                                 | cage, foot, seatd + Wayland deps                                                            |
| Boot time impact         | none                                                                                                                                 | +1–3s (measure in spike)                                                                    |
| Calibration              | **none — axis ranges read via ioctl (`AbsInfos()`)**; only the rotation transform, a pure function                                   | handled by compositor                                                                       |
| Code we own              | ~150 lines, fully unit-testable                                                                                                      | ~0, plus rotation/config glue (`wlr-randr --transform 90`)                                  |
| Works during boot screen | yes                                                                                                                                  | yes (boot screen is now inside the TUI anyway)                                              |
| Risk                     | low — mature library does the hard part                                                                                              | compositor quirks, extra moving parts                                                       |

The v2.1 lean toward evdev **strengthens** in Go: the library handles device enumeration and axis metadata, leaving us
only the decode loop and the rotation math. Both paths sit behind the `touch.Provider` interface (§6.8), so the losing
prototype costs nothing.

### Physical Notes (from reference doc)

- Use a **right-angle RJ45 adapter** to keep the footprint slim in a 3D-printed case
- **PiSugar 3 Pro** or **Waveshare UPS HAT** for battery operation — clean USB-C charging integration
- For an inverted mount: `fbcon=rotate:3` + flip `TOUCH_ROTATION` in `.env`

---

## 2. Operating System

**Base:** Raspberry Pi OS Lite 64-bit (Bookworm) — no desktop, no X11. Target boot-to-dashboard: **under 20 seconds**
cold; a Go binary launching in milliseconds makes this comfortable (re-measure with +1–3s tolerance if the spike selects
cage).

**The Pi carries no language runtime.** Deployment is one static binary + `.env` + the SQLite file. The only third-party
package installed on the device is the Ookla Speedtest CLI (plus cage/foot if Path B wins).

### Network stack: systemd-networkd (replaces NetworkManager)

Unchanged from v2.1. Bookworm ships NetworkManager, which manages `/etc/resolv.conf` and fights external address
configuration — incompatible with the static IP fallback. `install.sh` switches to **systemd-networkd + systemd-resolved
**:

1. Write `/etc/systemd/network/10-netprobe.network` (DHCP variant, §6.6)
2. `apt install systemd-resolved` (auto-symlinks `/etc/resolv.conf` on Debian)
3. `systemctl enable systemd-networkd systemd-resolved`
4. `systemctl disable NetworkManager` — **without** `--now`, so the installing SSH session survives; the stack switches
   at the final reboot

Wi-Fi and Bluetooth permanently disabled (`dtoverlay=disable-wifi`, `dtoverlay=disable-bt`); networkd only matches
`eth0`.

### Console ownership

Unchanged: **no autologin anywhere.** `netprobe.service` owns tty1 outright via `Conflicts=getty@tty1.service` and runs
as **root**, cleanly covering `networkctl`, `/dev/input/event*` reads, and `timedatectl` (§12). Blanking disabled by
`consoleblank=0` + `setterm` in the unit.

---

## 3. Software Architecture

### Language & toolchain: Go 1.26

Go 1.26 (Feb 2026) on the **dev machine only**. Cross-compilation to the Pi is toolchain-free because every dependency
below is pure Go:

```
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/netprobe ./cmd/netprobe
```

Session 1 footnote: Go 1.26's `go mod init` writes `go 1.25.0` into new modules by default (a deliberate compatibility
nudge) — run `go mod edit -go=1.26` if we want 1.26 language features; nothing in this plan requires them.

### TUI: Bubble Tea v2 (+ Bubbles, Lip Gloss)

Bubble Tea is the industry-standard Go TUI framework, built on the **Elm architecture**: a `Model` (application state),
`Init() tea.Cmd`, `Update(tea.Msg) (Model, tea.Cmd)`, and `View() tea.View`. v2 went **stable in February 2026** (
current v2.0.6) with a new high-performance renderer and a declarative `tea.View` carrying `AltScreen`, `MouseMode`, and
cursor settings. Module paths moved to `charm.land`:

- `charm.land/bubbletea/v2` — framework
- `charm.land/lipgloss/v2` — styling and layout composition (borders, joins, fixed-width blocks)
- `charm.land/bubbles/v2` — stock components (progress bar for the countdown, table for history)

**How our async design maps onto it:** anything slow runs as a `tea.Cmd` — a function Bubble Tea executes in its own
goroutine, whose return value arrives in `Update` as a message. The render loop never blocks:

```go
func runSpeedtest(svc *speedtest.Service) tea.Cmd {
return func () tea.Msg {
res, err := svc.Run(context.Background()) // 15–30s, in its own goroutine
if err != nil {
return testFailedMsg{reason: err.Error()}
}
return testCompletedMsg{result: res}
}
}
```

Clock and countdown use `tea.Tick(time.Second, …)`. Touch taps and link-state changes enter from long-running goroutines
bridged to `Program.Send` (§6.8, §6.9). The v2.1 "non-blocking design principle" section is therefore replaced by: *
*slow work is a Cmd; external events are Sent; Update stays pure.**

### The stack (every package heavily used — per the standing project rule)

| Concern         | Choice                                                     | Why                                                                                               |
|-----------------|------------------------------------------------------------|---------------------------------------------------------------------------------------------------|
| TUI             | `charm.land/bubbletea/v2` + bubbles + lipgloss             | The dominant Go TUI ecosystem; stable v2                                                          |
| CLI subcommands | `github.com/spf13/cobra`                                   | The standard (`netprobe run\|diagnostics\|migrate\|version`)                                      |
| SQLite driver   | `modernc.org/sqlite`                                       | **Pure Go** — no cgo, so cross-compilation stays one command; performance irrelevant at our scale |
| DB access       | stdlib `database/sql` + hand-written repositories          | Learning-first choice: teaches the real stdlib, zero magic                                        |
| Migrations      | `github.com/pressly/goose/v3`                              | Embedded SQL migrations via `embed.FS`; runs inside the binary                                    |
| Email           | `github.com/wneessen/go-mail`                              | Modern, maintained SMTP client; STARTTLS + attachments (Gmail App Passwords)                      |
| CSV             | stdlib `encoding/csv`                                      | —                                                                                                 |
| Evdev           | `github.com/holoplot/go-evdev`                             | Maintained; ioctl axis metadata kills manual calibration                                          |
| Config          | `github.com/joho/godotenv` + `github.com/caarlos0/env/v11` | `.env` loading + struct-tag env parsing with defaults                                             |
| Testing         | stdlib `testing` + `github.com/stretchr/testify`           | require/assert; table-driven tests; hand-written fakes                                            |
| Logging         | stdlib `log/slog` → stderr → journal                       | Structured logs in `journalctl -u netprobe`                                                       |
| Lint/format     | `gofmt` + `golangci-lint`                                  | Non-negotiable formatting + the standard meta-linter                                              |

**Flagged default — DB layer:** `database/sql` + repositories was chosen over GORM deliberately (GORM is the
Eloquent-shaped comfort option and a perfectly valid swap if hand-written SQL grates; it changes Session 7 only). Logged
as decision 18.

### 3.1 Go for the PHP developer — idioms you'll hit in week one

- **Errors are values, not exceptions.** Functions return `(result, error)`; you check `if err != nil` and wrap context
  with `fmt.Errorf("running speedtest: %w", err)`. Catch-by-type becomes `errors.As(err, &speedtestErr)` — our exception
  hierarchy maps to error types and sentinel values.
- **Interfaces are implicit and consumer-defined.** You declare the two-method interface *where you use it*; anything
  with matching methods satisfies it automatically. This is why tiny hand-written fakes beat mocking libraries in Go —
  testify's `assert`/`require` do the assertions, structs you write in `_test.go` files do the faking.
- **Table-driven tests are your PEST datasets.** A slice of named cases looped with `t.Run(name, …)` — same idea,
  stdlib-native (§8 examples).
- **There is no DI container.** Constructor injection by hand; all wiring lives visibly in `cmd/netprobe/main.go`, and
  that's considered a feature.
- **Goroutines and channels are the concurrency story**, but inside Bubble Tea prefer Cmds and Msgs; raw channels appear
  only at the edges (the evdev reader, the link monitor).
- **`go test -race ./...` is your safety net** — the race detector catches concurrent-access bugs mechanically, which
  matters now that we actually have concurrency.
- **`gofmt` is law** (no style debates exist), and `golangci-lint` plays the role Pint + PHPStan play in your PHP
  projects.
- **`embed.FS` compiles assets into the binary** — the SQL migrations and the ASCII banner ship inside the executable.
- **Zero values are useful.** `var buf bytes.Buffer` works immediately; many structs need no constructor.
- **Exported = Capitalised**, and small, noun-named packages (`netinfo`, `store`, `touch`) are the namespacing
  mechanism.

Recommended alongside Sessions 1–5: *A Tour of Go* (interactive), *Effective Go*, and *Go by Example* — all free and
canonical. `go doc <pkg>` gives offline docs for everything, and Go 1.26's revamped `go fix ./...` auto-modernises
idioms as the language evolves.

---

## 4. Application Structure (standard Go layout)

```
netprobe/                               # module github.com/<you>/netprobe
├── cmd/
│   └── netprobe/
│       ├── main.go                     # cobra root; all constructor wiring lives here
│       ├── run.go                      # `netprobe run` — the kiosk program
│       ├── diagnostics.go              # `netprobe diagnostics` — one-shot, table output
│       └── migrate.go                  # `netprobe migrate` — explicit goose up (also runs at start)
│
├── internal/
│   ├── config/                         # Config struct, godotenv + env parsing, defaults
│   ├── netinfo/                        # `ip -j` JSON parsing, resolv.conf, WaitForInterface
│   ├── wancheck/                       # TCP probe to 8.8.8.8:53 behind a Dialer interface
│   ├── speedtest/                      # ParseResult (pure) + Service (Runner interface, ctx timeout)
│   ├── staticip/                       # Config VO, .network file generation, networkctl runner
│   ├── store/                          # Open() w/ pragmas, embedded goose migrations, repositories
│   ├── email/                          # CSV builder + go-mail sender behind a Sender interface
│   ├── clock/                          # NTP sync status via timedatectl (Runner interface)
│   ├── session/                        # Lifecycle manager: open/close, grace timer, orphan cleanup
│   ├── touch/                          # Provider interface, TapEvent, EvdevProvider, TerminalProvider
│   └── tui/
│       ├── boot/                       # Boot model: step machine, DHCP-failure tap targets
│       ├── dashboard/                  # Dashboard model + widgets (header/latest/history/status)
│       ├── staticip/                   # Keypad component + four-field entry model
│       └── style/                      # Shared lipgloss styles, threshold → colour mapping
│
├── migrations/                         # embedded via embed.FS
│   ├── 0001_create_sessions.sql
│   └── 0002_create_test_results.sql
│
├── testdata/                           # Go's fixture convention (per-package testdata/ also used)
│   ├── ip_addr_eth0.json               # captured `ip -j addr show eth0`
│   ├── ip_route_default.json           # captured `ip -j route show default`
│   ├── speedtest_result.json           # captured Ookla JSON
│   └── touch_events.bin                # recorded evdev stream (taps at known coords)
│
├── spike/                              # Session 2 throwaway prototypes (kept for reference)
│   ├── touch-evdev/main.go             # PoC A: device list, AbsInfo ranges, live tap→cell print
│   └── touch-cage.md                   # PoC B: setup notes + boot/RAM measurements
│
├── scripts/
│   ├── install.sh                      # One-command installer for the Pi
│   ├── netprobe.service                # systemd unit (§12)
│   └── build-image.sh                  # pi-gen wrapper (Stage B delivery)
│
├── Makefile                            # test / lint / build / build-pi / deploy (§10)
├── go.mod / go.sum
└── SETUP.md
```

Conventions applied: `internal/` prevents accidental external imports; `testdata/` directories are ignored by the
toolchain and hold fixtures; `_test.go` files live beside the code they test; wiring is explicit in `cmd/netprobe`.

---

## 5. Database Schema

Identical tables to v2.1, now created by **embedded goose migrations** (plain SQL files compiled into the binary via
`embed.FS`; `goose.SetBaseFS` + `goose.Up` run automatically at startup, and explicitly via `netprobe migrate`). Pragmas
ride the modernc DSN:

```go
db, err := sql.Open("sqlite",
"file:/opt/netprobe/netprobe.sqlite?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)")
```

WAL survives the Phase 9 power-pull test far better than the default rollback journal on an SD card.

### `sessions` table

One "plug-in event" — from an address acquired to link lost or graceful shutdown (§6.9).

| Column        | Type              | Notes                                                                   |
|---------------|-------------------|-------------------------------------------------------------------------|
| `id`          | integer PK        | auto-increment                                                          |
| `started_at`  | datetime          | when link/IP was acquired                                               |
| `ended_at`    | datetime nullable | set on link loss > grace, graceful stop, or orphan cleanup at next boot |
| `local_ip`    | text              | IPv4 address used                                                       |
| `subnet_mask` | text              | dotted form (converted from CIDR prefixlen)                             |
| `gateway`     | text              |                                                                         |
| `dns_servers` | text (JSON array) |                                                                         |
| `mac_address` | text              | eth0 MAC                                                                |
| `ip_mode`     | text              | `dhcp` or `static`                                                      |

### `test_results` table

One row per speedtest run — **completed or failed**.

| Column           | Type              | Notes                                 |
|------------------|-------------------|---------------------------------------|
| `id`             | integer PK        | auto-increment                        |
| `session_id`     | integer FK        | links to sessions                     |
| `tested_at`      | datetime          | when the run finished (either way)    |
| `status`         | text              | `completed` \| `failed` (indexed)     |
| `download_mbps`  | real **nullable** | bytes/sec ÷ 125,000; null when failed |
| `upload_mbps`    | real **nullable** |                                       |
| `ping_ms`        | real **nullable** |                                       |
| `jitter_ms`      | real **nullable** |                                       |
| `isp`            | text **nullable** | as reported by Ookla                  |
| `server_name`    | text **nullable** | e.g. "Brisbane, QLD"                  |
| `result_url`     | text **nullable** | shareable speedtest.net URL           |
| `failure_reason` | text **nullable** | e.g. "timeout after 90s"              |
| `raw_json`       | text nullable     | full CLI JSON (success only)          |

**Rules unchanged:** averages and threshold colouring use `completed` rows only; failed rows render red in history;
retention unlimited (a year of 24/7 minute-cycling is ~500k rows — trivial). Repositories expose: latest result, last-12
history (incl. failed), completed-only session averages, current-session export set, and orphan-session cleanup.
Nullable columns map to `sql.NullFloat64`/`sql.NullString` at the scan boundary and to plain Go types + a status field
in the domain struct.

---

## 6. Feature Deep-Dives

### 6.1 Boot Screen — now just the first Bubble Tea model

The separate raw-ANSI phase existed because php-tui's startup left a blank-screen gap during DHCP wait. A Go binary +
Bubble Tea initialises in milliseconds, so `tui/boot` is simply the program's opening model — same visuals, one
rendering system, and the step machine becomes ordinary `Update()` logic driven by messages from
`netinfo.WaitForInterface` running as a Cmd:

```
  ███╗   ██╗███████╗████████╗██████╗ ██████╗  ██████╗ ██████╗ ███████╗
  ████╗  ██║██╔════╝╚══██╔══╝██╔══██╗██╔══██╗██╔═══██╗██╔══██╗██╔════╝
  ██╔██╗ ██║█████╗     ██║   ██████╔╝██████╔╝██║   ██║██████╔╝█████╗
  ██║╚██╗██║██╔══╝     ██║   ██╔═══╝ ██╔══██╗██║   ██║██╔══██╗██╔══╝
  ██║ ╚████║███████╗   ██║   ██║     ██║  ██║╚██████╔╝██████╔╝███████╗
  ╚═╝  ╚═══╝╚══════╝   ╚═╝   ╚═╝     ╚═╝  ╚═╝ ╚═════╝ ╚═════╝ ╚══════╝
                         ONT Network Speed Tester  v1.0.0
                         Host: netprobe  |  eth0

  [ ✓ ] Waiting for ethernet link ............. OK (1.2s)
  [ ✓ ] Acquiring DHCP lease .................. 192.168.1.42 (2.1s)
  [ ✓ ] Confirming WAN access ................. OK (12ms RTT)
  [ … ] Starting dashboard ...
```

The banner ships via `//go:embed banner.txt`. On DHCP timeout the model shows `[ ✗ ] DHCP failed after 30s` with two
large tap targets — `[R] Retry DHCP` and `[S] Set Static IP` — consuming the same `TapEvent` messages as everything
else, since the touch provider starts before the program does.

### 6.2 WAN Check (`internal/wancheck`)

Unchanged semantics; the stdlib makes it tiny:

```go
start := time.Now()
conn, err := d.dialer.DialTimeout("tcp", "8.8.8.8:53", 5*time.Second)
rtt := time.Since(start)
if err == nil { conn.Close() }
// A successful handshake proves a route to the public internet — no DNS query involved.
```

The `dialer` is a one-method interface; the test fake returns success, refusal, or a synthetic delay to exercise
Online / Offline / Degraded and RTT reporting.

### 6.3 Speedtest (`internal/speedtest`)

Runs `speedtest --format=json --accept-license --accept-gdpr` via `exec.CommandContext` under
`context.WithTimeout(90s)` — the entire v2.1 ProcessFactory-and-poll machinery collapses into the `tea.Cmd` shown in §3,
because the goroutine *is* the async mechanism.

Two-layer design for TDD: **`ParseResult(data []byte) (Result, error)`** is a pure function carrying all the interesting
logic (the ÷125,000 conversion, field extraction, malformed-JSON errors) and is exhaustively table-tested against the
captured fixture; **`Service.Run(ctx)`** is a thin wrapper over a two-method `Runner` interface (real: exec; test: fake
returning canned output/errors/context-cancellation). Failures return a `*SpeedtestError{Reason string}`; the dashboard
model catches it via `errors.As` and writes a **failed** row with the reason.

Key JSON fields (unchanged): `download.bandwidth` and `upload.bandwidth` (bytes/sec → ÷125,000 → Mbps), `ping.latency`,
`ping.jitter`, `isp`, `server.name`, and `result.url` — **the most important field to display**.

**Data usage caveat (default interval kept at 60s):** ~1.5–2 GB per download phase at ~940 Mbps → ~100+ GB/hour
sustained, with eventual Ookla rate-limit risk. Fine for short diagnostic plug-ins; documented in `SETUP.md`;
`TEST_INTERVAL` is a one-line `.env` change.

### 6.4 Speed Thresholds (Calibrated for ABB 1000/40)

Unchanged:

| Metric   | 🟢 Green (good) | 🟡 Amber (warn) | 🔴 Red (poor) |
|----------|-----------------|-----------------|---------------|
| Download | ≥ 700 Mbps      | ≥ 400 Mbps      | < 400 Mbps    |
| Upload   | ≥ 35 Mbps       | ≥ 20 Mbps       | < 20 Mbps     |
| Ping     | ≤ 20ms          | ≤ 50ms          | > 50ms        |

Config-driven; the threshold→colour mapping lives in `tui/style` as a pure, table-tested function.

### 6.5 Dashboard TUI Layout

Same four rows on the 160×25 canvas, composed with lipgloss (fixed-width styled blocks joined with `JoinVertical`/
`JoinHorizontal`; the console never resizes, which simplifies everything). Header includes the **clock-sync indicator
** (`⏱?` until NTP confirms); history renders **failed rows** in red; averages exclude failures. The countdown uses the
stock `bubbles/progress` component; history uses `bubbles/table` or a hand-rolled render — decided by feel in Session
14.

```
┌── NETPROBE ─────────────────── 192.168.1.42  GW: 192.168.1.1  DNS: 1.1.1.1, 8.8.8.8 ─────── WAN: ● ONLINE 12ms ── 14:32:01 ──┐
│                                                                                                                                    │
├── LATEST RESULT ───────────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│   ↓ 942.3 Mbps  🟢       ↑ 38.7 Mbps  🟡       ◎ 8.2ms  🟢       ⁓ 0.9ms       ISP: Aussie Broadband    Server: Brisbane QLD   │
│   🔗  https://www.speedtest.net/result/c/a1b2c3d4-e5f6-7890-abcd-ef1234567890                                                     │
├── HISTORY ─────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│   14:32:01   🟢 942.3   🟡 38.7   🟢 8.2ms   https://www.speedtest.net/result/c/...a1b2                                           │
│   14:31:01   🔴 FAILED — timeout after 90s                                                                                        │
│   14:30:01   🟢 951.4   🟡 39.2   🟢 8.5ms   https://www.speedtest.net/result/c/...9c12                                           │
│   ...                                                                                                                              │
├── STATUS ──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│  Next test in: 47s  [████████████████░░░░░░░░]  Tests: 3  Avg ↓ 943.9  ↑ 38.6  ◎ 8.2ms  │  [ ▶ Run Now ]  │  [ ✉ Email Results ] │
└────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

Touch buttons stay ≥3 rows × 20 cols. The full-screen mode is declared on the v2 `tea.View` (`AltScreen = true`).

### 6.6 Static IP Fallback — systemd-networkd (unchanged design, Go implementation)

Keypad UX identical to v2.1:

```
┌── SET STATIC IP ─────────────────────────────────────────────────────────────────────┐
│  ┌─ Keypad ──────────┐  ┌─ Network Configuration ──────────────────────────────────┐ │
│  │   [ 7 ][ 8 ][ 9 ] │  │                                                          │ │
│  │   [ 4 ][ 5 ][ 6 ] │  │  IP Address   > 192.168.1._                              │ │
│  │   [ 1 ][ 2 ][ 3 ] │  │  Subnet Mask    255.255.255.0                            │ │
│  │   [ . ][ 0 ][ ⌫ ] │  │  Gateway        (not set)                               │ │
│  │      [ C ][ ✓ ]   │  │  DNS Server     1.1.1.1                                  │ │
│  └───────────────────┘  └──────────────────────────────────────────────────────────┘ │
│                                                          [ Cancel — retry DHCP ]      │
└──────────────────────────────────────────────────────────────────────────────────────┘
```

`staticip` package: validate into a `Config` struct (`net/netip` does the parsing heavy lifting; invalid input errors
before any side effect) → **generate** `/etc/systemd/network/10-netprobe.network` → `networkctl reload` →
`networkctl reconfigure eth0` → fresh WAN check. Cancel restores the DHCP variant. Session records `ip_mode = 'static'`.

```ini
# DHCP variant (default, written by install.sh)
[Match]
Name=eth0

[Network]
DHCP=ipv4
```

```ini
# Static variant (generated by staticip)
[Match]
Name=eth0

[Network]
Address=192.168.1.50/24
Gateway=192.168.1.1
DNS=1.1.1.1
```

The testing win carries over intact: file generation is a pure `func(Config) []byte` asserted byte-for-byte against
goldens; the `networkctl` sequence is asserted on a faked runner; mask↔CIDR conversion is table-tested.

### 6.7 Email (`internal/email`)

`wneessen/go-mail` over SMTP (STARTTLS, Gmail App Password). Same content as v2.1:

- **Subject:** `NetProbe Results — {date} — {local_ip}`
- **Body:** plain-text summary — completed tests, failed tests, session duration, averages
- **Attachment:** `netprobe_results_{YYYY-MM-DD}.csv` — **current session only**

```
Date/Time,Status,Download (Mbps),Upload (Mbps),Ping (ms),Jitter (ms),ISP,Server,Result URL,Failure Reason
2026-07-05 14:32:01,completed,942.3,38.7,8.2,0.9,Aussie Broadband,Brisbane QLD,https://www.speedtest.net/result/c/...,
2026-07-05 14:31:01,failed,,,,,,,,timeout after 90s
```

CSV built with `encoding/csv` (golden-tested incl. a failed row). Testability trick: the composed `*mail.Msg` is
asserted by writing it to a buffer via `WriteTo` — subject, body, and attachment verified without any network; actual
delivery sits behind a one-method `Sender` interface. The send runs as a `tea.Cmd` with `Sending…` / `Sent ✓` / error
states on the button. SMTP credentials live in `.env` (identical block to v2.1, prompted by `install.sh`).

### 6.8 Touch Input Layer

The consumer-side contract is channel-based, keeping `internal/touch` free of any TUI imports:

```go
type TapEvent struct {
Col, Row int
At       time.Time
}

type Provider interface {
// Run blocks, decoding input and delivering taps until ctx is cancelled.
Run(ctx context.Context, taps chan<- TapEvent) error
}
```

`cmd/netprobe/run.go` bridges the channel to the program — `go func() { for t := range taps { p.Send(tapMsg(t)) } }()` —
and models hit-test `tapMsg`s against widget regions exactly as they would mouse messages.

**Path A — `EvdevProvider`:** enumerate via `evdev.ListDevicePaths()` matching the touchscreen by name (override with
`TOUCH_DEVICE`); read the controller's absolute-axis min/max from `AbsInfos()` — **no manual calibration**; decode
`EV_ABS` X/Y (incl. multitouch variants) and fire on `EV_KEY BTN_TOUCH` release, frame-delimited by `SYN_REPORT`; map
through the rotation transform (portrait digitiser → landscape console — a pure function over `TOUCH_ROTATION`) then
scale to 160×25 cells. Tests feed `testdata/touch_events.bin` (recorded corner taps) through the decoder and assert
exact cells; the transform gets table-tests across all four rotations.

**Path B — `TerminalProvider`:** a thin adapter converting Bubble Tea v2 mouse messages (available under cage + foot,
enabled via the View's `MouseMode`) into `TapEvent`s. Near-zero code; the real cost is environmental — cage/foot/seatd
packages, `wlr-randr --transform 90`, and the unit's `ExecStart` wrapping the binary in `cage -- foot -e …`.

### 6.9 Session Lifecycle

Semantics unchanged from v2.1; the implementation becomes message-driven. A link-monitor goroutine polls `netinfo` once
per second and `Send`s `linkUpMsg`/`linkDownMsg`; the `session` manager reacts: link down beyond `LINK_LOSS_GRACE` (
default **10s**, timer via a Cmd) → stamp `ended_at`, return to the boot model's link-wait state; re-link → fresh DHCP,
**new** session row. On startup, any row with `ended_at IS NULL` (power was pulled) is closed using its latest test's
`tested_at`, falling back to `started_at`. Averages, countdowns, and the CSV always scope to the current session. The
manager's decision logic is a pure state machine — fully unit-tested without goroutines; the race detector covers the
plumbing.

### 6.10 Time & Clock

Unchanged: no RTC on the Pi 4; `fake-hwclock` restores, `systemd-timesyncd` corrects post-WAN. `internal/clock` shells
`timedatectl show -p NTPSynchronized --value` behind a faked runner, polled lazily (~10s) until true; the header shows
`⏱?` until then. Timezone from config (default **Australia/Brisbane**), applied via `time.LoadLocation` for all display
and storage formatting; `install.sh` also sets the OS zone. Pre-sync rows are not retro-corrected in v1.0 — the
indicator makes the situation visible.

---

## 7. Development Phases

Same 9-phase / ~22-day shape as v2.1, mapping 1:1 onto the 18 sessions in §13. Service layers are proven on hardware
before the TUI is built on them.

### Phase 1 — Scaffold, Hardware Verification & Touch Spike (Days 1–3)

Session 1: module init, cobra skeleton, Makefile, lint config, testify, **first cross-compiled binary on the panel** —
the Pi's entire "toolchain install" is `scp`. Display verification checklist unchanged from v2.1 (EDID →
`fbcon=rotate:1` → 160×25 via `stty size` → `video=` fallback only if needed; record in SETUP.md). Session 2: both touch
PoCs, decision gate with measurements.

### Phase 2 — Network & External Services (Days 4–6)

Sessions 3–6: `netinfo`, `wancheck`, `speedtest`, `staticip` — all fixture/fake-driven, nothing touches a real
interface.

### Phase 3 — Database Layer (Day 7)

Session 7: embedded migrations, pragma-laden `Open()`, repositories, temp-file SQLite tests.

### Phase 4 — Email & Clock/Session Services (Day 8)

Sessions 8–9: CSV + mail composition; clock sync; the session-lifecycle state machine.

### Phase 5 — Diagnostics on Hardware (Day 9)

Session 10: `netprobe diagnostics` **on the Pi** under systemd-networkd — first end-to-end proof: real IP info, real
speedtest, row persisted, URL printed.

### Phase 6 — Boot Screen (Days 10–11)

Session 11: the boot model — step machine, failure state, tap targets.

### Phase 7 — Touch Layer & Static IP Screen (Days 12–14)

Sessions 12–13: winning provider in full; keypad + four-field entry + `staticip` integration. **Deliverable:** boot with
no DHCP upstream → timeout → tap Static IP → enter config → applied via networkd → WAN check → dashboard.

### Phase 8 — Dashboard & Full Wiring (Days 15–18)

Sessions 14–16: dashboard model/view; tap wiring; root program — link monitor, session messages, test cycle, email
trigger, graceful shutdown. **Deliverable:** full dashboard on the Pi auto-testing every 60s.

### Phase 9 — Autostart, install.sh, QA & v1.0.0 (Days 19–22)

Sessions 17–18: unit + installer + 5× cold-boot consistency; edge-case matrix (instant/slow/failed DHCP, WAN offline
mid-cycle, speedtest binary missing, malformed JSON, cable pull → grace close, power pull → WAL integrity, unsynced
clock); `go test -race ./...` green; tag **v1.0.0**.

---

## 8. Testing Strategy (stdlib `testing` + testify)

Strict TDD per session: write the failing tests for the deliverable first, watch them fail for the right reason,
implement to green, refactor, commit. The suite runs as `go test -race ./...` — **the race detector is always on**,
which matters now the design genuinely uses goroutines. Nothing in the suite touches real interfaces, sockets, input
devices, networkd, SMTP, or the speedtest binary: externals sit behind one- or two-method interfaces with hand-written
fakes; parsing sits in pure functions fed from `testdata/`.

**PEST → Go translation guide:** datasets → table-driven tests with `t.Run`; `expect()->toBe()` → `require.Equal`;
Mockery → tiny fake structs in `_test.go`; snapshot tests → golden files (`View()` output compared to
`testdata/*.golden`, refreshed with an `-update` flag).

### The flagship example — `speedtest.ParseResult` (mirrors the v2.1 PEST example)

```go
package speedtest

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseResult(t *testing.T) {
	fixture, err := os.ReadFile("testdata/speedtest_result.json")
	require.NoError(t, err)

	tests := []struct {
		name    string
		input   []byte
		want    Result
		wantErr bool
	}{
		{
			name:  "standard result converts bandwidth via /125000",
			input: fixture, // download.bandwidth = 117787500, upload = 4837500
			want: Result{
				DownloadMbps: 942.3, // 117,787,500 / 125,000 — the Ookla-to-Mbps formula
				UploadMbps:   38.7,
				PingMs:       8.2,
				JitterMs:     0.9,
				ISP:          "Aussie Broadband",
				ServerName:   "Brisbane, QLD",
				ResultURL:    "https://www.speedtest.net/result/c/abc-123",
			},
		},
		{name: "malformed JSON errors", input: []byte(`{not json`), wantErr: true},
		{name: "missing result url errors", input: []byte(`{"type":"result"}`), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseResult(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
```

The `Service` layer gets its own short test with a fake `Runner` (canned output → Result; non-zero exit →
`*SpeedtestError` carrying stderr; cancelled context → timeout reason).

### The pattern that replaced DisplayStateService — model tests

```go
func TestDashboardRecordsFailedRun(t *testing.T) {
m := dashboard.New(testConfig(), fakeRepos())

updated, _ := m.Update(testFailedMsg{reason: "timeout after 90s"})
m = updated.(dashboard.Model)

require.Equal(t, "timeout after 90s", m.History()[0].FailureReason)
require.Equal(t, store.StatusFailed, m.History()[0].Status)
require.NotContains(t, m.AveragesLine(), "timeout") // failures excluded from averages
}
```

`Update` is a pure function — message in, model out — so the entire v2.1 state-transition test map ports directly.
`View()` strings are golden-tested at exactly 160×25 for the boot, static-IP, and dashboard screens.

### Coverage map (per package)

`netinfo` — captured `ip -j` fixtures; prefixlen→mask table; resolv.conf parsing; `WaitForInterface` with an injected
clock. `wancheck` — fake dialer for Online/Offline/Degraded + RTT. `speedtest` — above. `staticip` — validation table
via `net/netip`; byte-exact `.network` goldens; networkctl sequence on a fake runner; DHCP restore. `store` — temp-file
SQLite through real migrations; repository queries incl. completed-only averages, last-12 with failures, orphan cleanup.
`email` — CSV goldens incl. failed row; message asserted via `WriteTo` buffer. `clock` — faked timedatectl. `session` —
the grace/close/reopen state machine, exhaustively. `touch` — binary fixture decode + rotation transform tables.
`tui/*` — Update tests + View goldens. Root wiring — a headless program run with all fakes bound, asserting one full
cycle end-to-end.

---

## 9. Configuration (`internal/config`)

`.env` loaded by godotenv (if present), parsed into a struct by `caarlos0/env` — same keys as v2.1, same defaults:

```go
type Config struct {
TestInterval    int     `env:"TEST_INTERVAL"     envDefault:"60"` // ~1.5–2 GB per test at gigabit — see §6.3
LinkTimeout     int     `env:"LINK_TIMEOUT"      envDefault:"30"`
LinkLossGrace   int     `env:"LINK_LOSS_GRACE"   envDefault:"10"`
WanProbeHost    string  `env:"WAN_PROBE_HOST"    envDefault:"8.8.8.8"`
WanProbePort    int     `env:"WAN_PROBE_PORT"    envDefault:"53"`
WanProbeTimeout float64 `env:"WAN_PROBE_TIMEOUT" envDefault:"5.0"`

Interface string `env:"NETWORK_INTERFACE" envDefault:"eth0"`
Timezone  string `env:"APP_TIMEZONE"      envDefault:"Australia/Brisbane"`

HistoryDisplay int `env:"HISTORY_DISPLAY" envDefault:"12"` // all rows kept in SQLite; CSV = current session

SpeedtestBinary  string `env:"SPEEDTEST_BINARY"  envDefault:"/usr/bin/speedtest"`
SpeedtestTimeout int    `env:"SPEEDTEST_TIMEOUT" envDefault:"90"`

Touch struct {
Provider string `env:"TOUCH_PROVIDER" envDefault:"evdev"` // 'evdev' | 'terminal' — set after Session 2
Device   string `env:"TOUCH_DEVICE"   envDefault:"auto"`  // 'auto' or /dev/input/eventX
Rotation int    `env:"TOUCH_ROTATION" envDefault:"90"` // must match fbcon=rotate
// axis ranges auto-detected via ioctl; no calibration keys needed
}

Thresholds Thresholds // download 700/400, upload 35/20, ping 20/50 — ABB 1000/40
Mail       MailConfig // host/port/user/pass/from/to — credentials only ever in .env
}
```

---

## 10. Makefile & Deployment Workflow (new)

The dev loop the single-binary story buys us:

```makefile
BINARY  := netprobe
PI_HOST := pi@netprobe.local
VERSION := $(shell git describe --tags --always)

test:            ## Full suite with the race detector
	go test -race ./...

lint:
	golangci-lint run

build:           ## Native build for the dev machine
	go build -o bin/$(BINARY) ./cmd/netprobe

build-pi:        ## Static ARM64 binary — no toolchain needed on the Pi, ever
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
		-ldflags="-s -w -X main.version=$(VERSION)" \
		-o bin/$(BINARY)-arm64 ./cmd/netprobe

deploy: build-pi ## Push + restart in one step
	scp bin/$(BINARY)-arm64 $(PI_HOST):/tmp/$(BINARY)
	ssh $(PI_HOST) 'sudo install -m 755 /tmp/$(BINARY) /opt/netprobe/$(BINARY) && sudo systemctl restart netprobe'
```

Field updates on any deployed device are the same two operations: replace one file, restart one service.
`-X main.version` stamps the git tag into `netprobe version` and the boot banner.

---

## 11. Installer (`install.sh`) Outline

Dramatically shorter than v2.1 — no language runtime, no package-manager ecosystem, no Sury repo. Idempotent; ordered so
the installing SSH session survives until the final reboot.

```bash
#!/usr/bin/env bash
set -euo pipefail

echo "=== NetProbe Pi Installer ==="

# 1.  apt install sqlite3 curl                      # sqlite3 CLI is a debugging convenience only
# 2.  Add Ookla packagecloud repo; apt install speedtest; run once with --accept-license --accept-gdpr
# 3.  install -d /opt/netprobe && install -m 755 netprobe-arm64 /opt/netprobe/netprobe
# 4.  Prompt for email credentials → write /opt/netprobe/.env from .env.example
# 5.  timedatectl set-timezone Australia/Brisbane   # prompt to override
# 6.  /opt/netprobe/netprobe migrate                # goose runs from the embedded FS
# 7.  Write /etc/systemd/network/10-netprobe.network (DHCP variant)
# 8.  apt install systemd-resolved                  # auto-symlinks /etc/resolv.conf on Debian
# 9.  systemctl enable systemd-networkd systemd-resolved
# 10. systemctl disable NetworkManager              # NO --now: switch happens at reboot
# 11. Install netprobe.service; systemctl daemon-reload; systemctl enable netprobe
# 12. Append fbcon=rotate:1 consoleblank=0 to /boot/firmware/cmdline.txt (backup first)
#     + video=HDMI-A-1:400x1280M@60 only if Phase 1 recorded that EDID needs forcing
# 13. Configure console font (console-setup) + update-initramfs -u
# 14. If TOUCH_PROVIDER=terminal: apt install cage foot seatd; swap the unit ExecStart
# 15. Prompt to reboot ("network stack and dashboard take over on next boot")
```

---

## 12. systemd Unit

```ini
# /etc/systemd/system/netprobe.service
[Unit]
Description=NetProbe Pi dashboard
Wants=systemd-networkd.service
After=systemd-networkd.service
Conflicts=getty@tty1.service
After=getty@tty1.service

[Service]
Type=simple
User=root
WorkingDirectory=/opt/netprobe
ExecStartPre=/usr/bin/setterm --term linux --blank 0 --powerdown 0
ExecStart=/opt/netprobe/netprobe run
# Cage variant (only if Session 2 selects Path B):
# ExecStart=/usr/bin/cage -- /usr/bin/foot -e /opt/netprobe/netprobe run
TTYPath=/dev/tty1
StandardInput=tty
StandardOutput=tty
StandardError=journal
TTYReset=yes
TTYVHangup=yes
TTYVTDisallocate=yes
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
```

Identical model to v2.1: exclusive TTY ownership, root for networkctl/evdev/timedatectl, crash-loop visible within 2s,
structured `slog` output in `journalctl -u netprobe`. The complete deployment on disk is three files: the binary,
`.env`, and `netprobe.sqlite`.

---

## 13. Claude Code Session Order

Eighteen sessions, strictly ordered — each begins with failing tests, ends `go test -race ./...` green plus
`golangci-lint run` clean, and commits. Sessions marked 🔧 require the physical Pi.

**Session 1 — Scaffold** 🔧: `go mod init` (+ `go mod edit -go=1.26`), cobra skeleton (`run`/`diagnostics`/`migrate`/
`version`), Makefile, golangci-lint config, testify, `.env.example`; display verification checklist; `make deploy`
puts "Hello from NetProbe" on the panel.

**Session 2 — Touch input spike** 🔧: PoC A (`spike/touch-evdev`: enumerate devices, print `AbsInfos()` ranges, live
tap→cell mapping, record `testdata/touch_events.bin`) and PoC B (cage + foot + minimal Bubble Tea v2 mouse demo +
`wlr-randr` rotation + boot/RAM measurements). Decision gate → SETUP.md → `TOUCH_PROVIDER`.

**Session 3 — `internal/netinfo`**: `ip -j` fixture parsing, resolv.conf, prefixlen→mask table, `WaitForInterface` with
injected clock.

**Session 4 — `internal/wancheck`**: Dialer interface + fake; Online/Offline/Degraded + RTT.

**Session 5 — `internal/speedtest`**: `ParseResult` pure function (flagship table test, §8), `Service` over a `Runner`
interface, context timeout, `*SpeedtestError` taxonomy.

**Session 6 — `internal/staticip`**: `net/netip` validation, `.network` generation with byte-exact goldens, networkctl
sequencing on a fake runner, DHCP restore.

**Session 7 — `internal/store`**: embedded goose migrations, pragma DSN `Open()`, repositories (completed-only averages,
last-12 incl. failed, session export set, orphan cleanup), temp-file SQLite tests.

**Session 8 — `internal/email`**: CSV goldens incl. failed row, `mail.Msg` asserted via `WriteTo` buffer, `Sender`
interface, `.env.example` mail block.

**Session 9 — `internal/clock` + `internal/session`**: faked timedatectl; the lifecycle state machine (open / grace /
close / reopen / orphan) tested exhaustively as pure logic.

**Session 10 — `netprobe diagnostics`** 🔧: cobra command + feature test, then run on the Pi under systemd-networkd —
real IP, real speedtest, persisted row.

**Session 11 — `tui/boot`**: step-machine model, DHCP-failure state with tap targets; Update tests + 160×25 View
goldens; embedded banner.

**Session 12 — `internal/touch`**: winning Provider in full (evdev: discovery, decode loop, rotation transform tables,
fixture-driven tests — or terminal adapter + environment glue); `TapEvent`, channel→`Program.Send` bridge, hit-test
helpers regardless of winner.

**Session 13 — `tui/staticip`**: keypad component with tap regions, four-field navigation state machine, per-field
validation, `staticip` integration, cancel path.

**Session 14 — `tui/dashboard`**: four-row lipgloss layout, all widgets incl. failed rows + sync glyph,
`bubbles/progress` countdown; View goldens.

**Session 15 — Input wiring**: `tapMsg` hit-testing for `[Run Now]` / `[Email Results]` and the keypad; countdown reset
on manual run.

**Session 16 — Root program (`run`)**: full wiring in `cmd/netprobe` — boot→dashboard model transition, link-monitor
goroutine, session messages, test-cycle Cmds, email Cmd, alt-screen View, graceful shutdown closing the session;
headless end-to-end test with fakes.

**Session 17 — `install.sh` + unit + `make deploy`** 🔧: fresh-card install, 5× cold-boot consistency, SETUP.md.

**Session 18 — QA & v1.0.0** 🔧: Phase 9 edge-case matrix, WAL power-pull verification, race-detector suite green, tag
v1.0.0.

---

## 14. Build & Distribution Plan

### Stage A — Development builds (now)

`make deploy` from the dev machine: cross-compile, scp, restart. No compiler, runtime, or dependency resolution ever
runs on a Pi.

### Stage B — Distributable Pi image (after v1.0.0)

Custom `.img` via **pi-gen**. The Go switch makes the custom stage almost declarative: copy one binary + the service
unit + the networkd file + cmdline/console-setup edits into the chroot, and add the Speedtest CLI package (plus
cage/foot if Path B won). The interactive email prompt becomes a first-boot setup wizard shown before the dashboard.
Output: flash with Raspberry Pi Imager, boot to a working NetProbe — zero commands.

---

## 15. Decision Log

| #  | Decision                   | Choice                                                                                                           | Status                           |
|----|----------------------------|------------------------------------------------------------------------------------------------------------------|----------------------------------|
| 1  | WAN check method           | TCP socket to 8.8.8.8:53                                                                                         | Locked (v2.0)                    |
| 2  | Bandwidth conversion       | bytes/sec ÷ 125,000                                                                                              | Locked (v2.0)                    |
| 3  | Thresholds                 | ABB 1000/40 table (§6.4)                                                                                         | Locked (v2.0)                    |
| 4  | Static IP fallback         | Stage 1, on-screen keypad                                                                                        | Locked (v2.0)                    |
| 5  | Speedtest server selection | Auto (manual selection = Stage 2)                                                                                | Locked (v2.0)                    |
| 6  | Persistence                | SQLite                                                                                                           | Locked (v2.0)                    |
| 7  | Reporting                  | On-demand SMTP + CSV                                                                                             | Locked (v2.0)                    |
| 8  | ~~Framework version~~      | ~~Laravel Zero 12~~ — superseded by #16                                                                          | Superseded (v3.0)                |
| 9  | Touch input                | Spike both (evdev vs cage+foot) behind `touch.Provider`; decide end of Session 2                                 | Locked (v2.1)                    |
| 10 | Network stack              | systemd-networkd + systemd-resolved; NM disabled                                                                 | Locked (v2.1)                    |
| 11 | Failed test runs           | Persisted — status + failure_reason, nullable metrics                                                            | Locked (v2.1)                    |
| 12 | Test interval              | 60s default, data-usage caveat documented                                                                        | Default applied — flag to change |
| 13 | Session boundary           | Link-down > 10s ends session; re-link = new session; orphan cleanup at boot                                      | Default applied — flag to change |
| 14 | Timezone / clock           | Australia/Brisbane default; NTP sync indicator; WAL mode                                                         | Default applied — flag to change |
| 15 | CSV scope / retention      | CSV = current session; DB keeps everything                                                                       | Default applied — flag to change |
| 16 | **Language**               | **Go 1.26** — single static ARM64 binary, dominant TUI ecosystem, goroutines, learning goal                      | **Locked (v3.0)**                |
| 17 | **TUI framework**          | **Bubble Tea v2** (`charm.land/bubbletea/v2`) + Bubbles + Lip Gloss                                              | **Locked (v3.0)**                |
| 18 | DB access layer            | `database/sql` + hand-written repositories (GORM = the Eloquent-shaped alternative; swap affects Session 7 only) | Default applied — flag to change |
| 19 | CLI framework              | cobra                                                                                                            | Default applied                  |
| 20 | Mail library               | wneessen/go-mail                                                                                                 | Default applied                  |
| 21 | Config handling            | godotenv + caarlos0/env struct tags                                                                              | Default applied                  |

---

*Document version: 3.0 — Supersedes v2.1. Re-targets the implementation to Go 1.26 with Bubble Tea v2; deletes
DisplayStateService, the raw-ANSI boot phase, ProcessFactory, and evdev calibration as obsolete; preserves all domain
decisions, the systemd-networkd design, KMS display handling, session semantics, thresholds, schema, and the 18-session
TDD structure; adds the Go idiom guide, Makefile deployment workflow, and five stack defaults.*
