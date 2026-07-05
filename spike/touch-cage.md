# Session 2 · PoC B — Wayland kiosk (cage + foot)

Throwaway prototype for the **Path B** touch option (plan §1 touch table, §6.8).
Path B runs the TUI inside a `foot` terminal under the `cage` kiosk compositor,
where Bubble Tea's xterm mouse protocol works normally — so touches arrive as
ordinary mouse messages with **zero decode code of our own**. The cost is
environmental: extra packages on the Pi and a boot-time / RAM hit to measure
here against Path A (`spike/touch-evdev`).

## Packages (Raspberry Pi OS Lite, Bookworm)

    sudo apt install cage foot seatd
    sudo systemctl enable --now seatd

## Launch (manual spike)

    # rotate the panel to landscape via the compositor, then run the demo:
    cage -- foot -e sh -c 'wlr-randr --transform 90; ./bt-mouse-demo'

In production this becomes the unit's `ExecStart` (§12, the commented "Cage
variant"):

    ExecStart=/usr/bin/cage -- /usr/bin/foot -e /opt/netprobe/netprobe run

Rotation is applied by the compositor (`wlr-randr --transform 90`), in contrast
with Path A where `fbcon=rotate:1` rotates the console and we rotate the touch
coordinates ourselves.

## Minimal Bubble Tea v2 mouse demo

Proves taps land as mouse messages under cage+foot. `MouseMode` is declared on
the v2 `tea.View` (plan §3). Kept as a snippet, **not** a compiled program — Path
A is the default, and we don't want `charm.land/bubbletea/v2` in `go.mod` until
the TUI phases (6–8).

    package main

    import (
        "fmt"

        tea "charm.land/bubbletea/v2"
    )

    type model struct{ last string }

    func (m model) Init() tea.Cmd { return nil }

    func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
        switch msg := msg.(type) {
        case tea.MouseClickMsg:
            m.last = fmt.Sprintf("tap at col %d, row %d", msg.X, msg.Y)
        case tea.KeyPressMsg:
            if s := msg.String(); s == "q" || s == "ctrl+c" {
                return m, tea.Quit
            }
        }
        return m, nil
    }

    func (m model) View() tea.View {
        v := tea.NewView("cage+foot mouse demo — tap anywhere, q to quit\n\n" + m.last)
        v.MouseMode = tea.MouseModeCell
        return v
    }

    func main() {
        if _, err := tea.NewProgram(model{}).Run(); err != nil {
            panic(err)
        }
    }

> The exact v2 mouse-message type names and `MouseMode` constant are pinned when
> the real TUI is built. This snippet only has to prove that *a* tap becomes *a*
> mouse message on hardware.

## Measurements — TO RECORD ON THE PI (pending hardware)

| Metric                        | Path A (evdev)      | Path B (cage+foot) |
|-------------------------------|---------------------|--------------------|
| Extra packages on the Pi      | none                | cage, foot, seatd + deps |
| Cold boot-to-dashboard (s)    | _pending_           | _pending_          |
| Idle RAM (MB)                 | _pending_           | _pending_          |
| Taps register reliably        | _pending_           | _pending_          |
| Rotation correct end-to-end   | _pending_           | _pending_          |

- **Boot time:** `systemd-analyze` plus a stopwatch to first dashboard paint
  (target < 20s cold, §2; allow +1–3s if Path B wins).
- **RAM:** `free -m` and the service RSS (`systemctl status netprobe`) with the
  app idle.

## Decision

Recorded in [`../SETUP.md`](../SETUP.md) under "Touch decision". Default until
measured: `TOUCH_PROVIDER=evdev` (Path A), per the plan's lean — revisit only if
evdev taps prove unreliable or the rotation math fights the panel.
