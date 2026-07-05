# NetProbe Pi — Setup & Hardware Verification

Living record of the Phase 1 (issue #1) hardware checks. Software scaffolding is
done and verified on the dev machine; items marked **⏳ PENDING (Pi)** require the
physical Raspberry Pi 4B + Waveshare 7.9" panel and must be run on-device, then
filled in here.

- **Target:** Raspberry Pi 4B · Waveshare 7.9" capacitive touch LCD (native
  400×1280 portrait, mounted landscape → 1280×400 → **160 cols × 25 rows**).
- **Module:** `github.com/robwilde/net-probe-pi` · binary `netprobe`.

## Dev machine toolchain (verified)

- Go **1.26.3** (`go mod edit -go=1.26`).
- `golangci-lint` v2 — installed with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`
  (pure-Go install; the Pi never needs it).
- `make test` (`go test -race ./...`), `make lint`, `make build`, `make build-pi`,
  `make deploy` — see the Makefile (§10).
- ARM64 cross-compile verified: `make build-pi` → statically-linked, stripped
  `aarch64` ELF (`CGO_ENABLED=0`, pure Go per §3).

## Session 1 — Display verification ⏳ PENDING (Pi)

Per plan §1, in order of preference:

- [ ] **EDID auto-detect (try first).** Append to the single line in
      `/boot/firmware/cmdline.txt` (back it up first):

          fbcon=rotate:1 consoleblank=0

      `fbcon=rotate:1` = 90° CW (portrait panel → landscape console; use
      `rotate:3` for the opposite mount). `consoleblank=0` disables blanking.
- [ ] **Confirm the console geometry** after reboot:

          stty size        # expect: 25 160

- [ ] **Force the mode only if EDID fails** — also append
      `video=HDMI-A-1:400x1280M@60`, then re-check `stty size`. Record here
      whether forcing was needed (drives install.sh step 12).
- [ ] Legacy `hdmi_timings` path (requires disabling `vc4-kms-v3d`) — last
      resort, avoid. Record only if both steps above fail.
- [ ] Optional clean-boot cosmetics: `quiet loglevel=0 vt.global_cursor_default=0 logo.nologo`.

**Console font** (`/etc/default/console-setup`, then `sudo update-initramfs -u`):

    CHARMAP="UTF-8"
    CODESET="guess"
    FONTFACE="Terminus"
    FONTSIZE="8x16"

### `make deploy` → "Hello from NetProbe" on the panel ⏳ PENDING (Pi)

`netprobe run` currently prints `Hello from NetProbe` + version (the Bubble Tea
kiosk replaces this body in Phases 6/8). To put it on the panel:

    make deploy      # cross-compile ARM64 → scp → install → restart netprobe

`make deploy` targets `pi@netprobe.local` and `systemctl restart netprobe`, so it
assumes the service unit is already installed (that is Phase 9 / install.sh). For
the Session-1 smoke test before install.sh exists, either drop `scripts/netprobe.service`
(§12) in place first, or run the binary directly on tty1:

    scp bin/netprobe-arm64 pi@netprobe.local:/tmp/netprobe
    ssh pi@netprobe.local 'sudo /tmp/netprobe run'   # expect: Hello from NetProbe

**Outcome (record):** ____ (EDID sufficient? `video=` forced? `stty size` result?)

## Session 2 — Touch input spike ⏳ PENDING (Pi)

Decide between **Path A (evdev)** and **Path B (cage+foot)** from on-device
measurements (§1 touch table, §6.8).

### PoC A — direct evdev reader (`spike/touch-evdev`)

Runs on the Pi (needs `/dev/input` access — root):

    sudo go run ./spike/touch-evdev            # auto-detect the touchscreen
    sudo go run ./spike/touch-evdev /dev/input/event0

Prints the device list, the touchscreen's `AbsInfos()` axis ranges (via ioctl —
**no manual calibration**), and live `tap raw=(x,y) → cell=(col,row)` lines
through the rotation transform. Tap the four corners + centre and confirm the
cells match the physical positions; adjust `TOUCH_ROTATION` if the mapping is
rotated/mirrored.

- [ ] Device auto-detected (or note the explicit `/dev/input/eventX`).
- [ ] Axis ranges printed; corner taps map to expected cells at rotation 90.
- [ ] **Record `testdata/touch_events.bin`** (corner taps) for the Session 12
      decoder tests, e.g.:

          sudo cat /dev/input/eventX > testdata/touch_events.bin   # tap corners, then Ctrl-C

### PoC B — Wayland kiosk (cage + foot)

Setup, launch, the minimal Bubble Tea mouse demo, and the boot/RAM measurement
procedure are in [`spike/touch-cage.md`](spike/touch-cage.md).

### Decision gate ⏳ PENDING

Fill the measurement table in `spike/touch-cage.md`, then record the choice:

- **TOUCH_PROVIDER = ____** (`evdev` | `terminal`) — default `evdev` until measured.
- **Boot-time delta (Path B):** ____ s   **Idle RAM delta:** ____ MB
- **Rationale:** ____

## Software status (verified on the dev machine)

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean.
- `golangci-lint run` → 0 issues.
- `go test -race ./...` green.
