// Command touch-evdev is Session 2 PoC A (plan §1 touch table, §6.8): a
// throwaway probe that (1) enumerates input devices, (2) prints the
// touchscreen's absolute-axis ranges read via ioctl — no manual calibration —
// and (3) live-maps each tap to a 160x25 console cell through the rotation
// transform.
//
// It must run ON THE PI (needs /dev/input access, typically as root):
//
//	sudo go run ./spike/touch-evdev             # auto-detect the touchscreen
//	sudo go run ./spike/touch-evdev /dev/input/event0
//
// Env overrides mirror the real config (§9): TOUCH_DEVICE (auto|/dev/input/eventX)
// and TOUCH_ROTATION (degrees, must match fbcon=rotate).
//
// This is a prototype: the winning decode loop + rotation transform graduate
// into internal/touch in Phase 7 / Session 12 (issue #7), where the transform
// gets table tests across all four rotations and the decoder is asserted
// against testdata/touch_events.bin.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/holoplot/go-evdev"
)

// The console is a fixed 160 columns x 25 rows (1280x400 at an 8x16 font, §1).
const (
	cols = 160
	rows = 25
)

// axisRange is the min/max an absolute axis reports, read via AbsInfos (ioctl).
type axisRange struct{ min, max int }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "touch-evdev:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	rotation := envInt("TOUCH_ROTATION", 90)

	devicePath := ""
	switch {
	case len(args) > 0:
		devicePath = args[0]
	case os.Getenv("TOUCH_DEVICE") != "" && os.Getenv("TOUCH_DEVICE") != "auto":
		devicePath = os.Getenv("TOUCH_DEVICE")
	}

	paths, err := evdev.ListDevicePaths()
	if err != nil {
		return fmt.Errorf("listing input devices: %w", err)
	}
	fmt.Println("input devices:")
	for _, p := range paths {
		fmt.Printf("  %-22s %s\n", p.Path, p.Name)
	}

	if devicePath == "" {
		devicePath, err = autodetect(paths)
		if err != nil {
			return err
		}
	}

	dev, err := evdev.Open(devicePath)
	if err != nil {
		return fmt.Errorf("opening %s: %w", devicePath, err)
	}
	defer dev.Close()

	name, _ := dev.Name()
	ax, ay, err := axisRanges(dev)
	if err != nil {
		return err
	}

	fmt.Printf("\nusing device: %s (%s)\n", devicePath, name)
	fmt.Printf("axis X: min=%d max=%d\n", ax.min, ax.max)
	fmt.Printf("axis Y: min=%d max=%d\n", ay.min, ay.max)
	fmt.Printf("rotation: %d deg   console: %dx%d\n", rotation, cols, rows)
	fmt.Println("\ntap the four corners, then centre; Ctrl-C to stop.")

	return readLoop(dev, ax, ay, rotation)
}

// autodetect returns the path of the first device that looks like a
// touchscreen (absolute X/Y plus a BTN_TOUCH key).
func autodetect(paths []evdev.InputPath) (string, error) {
	for _, p := range paths {
		dev, err := evdev.Open(p.Path)
		if err != nil {
			continue
		}
		ts := isTouchscreen(dev)
		dev.Close()
		if ts {
			return p.Path, nil
		}
	}
	return "", errors.New("no touchscreen auto-detected; pass a /dev/input/eventX path")
}

func isTouchscreen(dev *evdev.InputDevice) bool {
	infos, err := dev.AbsInfos()
	if err != nil {
		return false
	}
	_, hasX := infos[evdev.ABS_X]
	_, hasMTX := infos[evdev.ABS_MT_POSITION_X]
	if !hasX && !hasMTX {
		return false
	}
	for _, code := range dev.CapableEvents(evdev.EV_KEY) {
		if code == evdev.BTN_TOUCH {
			return true
		}
	}
	return false
}

// axisRanges reads the X/Y absolute-axis ranges, preferring the multitouch
// position axes when the controller reports them.
func axisRanges(dev *evdev.InputDevice) (ax, ay axisRange, err error) {
	infos, err := dev.AbsInfos()
	if err != nil {
		return ax, ay, fmt.Errorf("reading abs infos: %w", err)
	}
	switch {
	case has(infos, evdev.ABS_MT_POSITION_X):
		ax = rangeOf(infos[evdev.ABS_MT_POSITION_X])
	case has(infos, evdev.ABS_X):
		ax = rangeOf(infos[evdev.ABS_X])
	default:
		return ax, ay, errors.New("device reports no absolute X axis")
	}
	switch {
	case has(infos, evdev.ABS_MT_POSITION_Y):
		ay = rangeOf(infos[evdev.ABS_MT_POSITION_Y])
	case has(infos, evdev.ABS_Y):
		ay = rangeOf(infos[evdev.ABS_Y])
	default:
		return ax, ay, errors.New("device reports no absolute Y axis")
	}
	return ax, ay, nil
}

func has(m map[evdev.EvCode]evdev.AbsInfo, code evdev.EvCode) bool {
	_, ok := m[code]
	return ok
}

func rangeOf(info evdev.AbsInfo) axisRange {
	return axisRange{min: int(info.Minimum), max: int(info.Maximum)}
}

// readLoop decodes EV_ABS X/Y (incl. multitouch), and fires a tap on BTN_TOUCH
// release, frame-delimited by SYN_REPORT (§6.8).
func readLoop(dev *evdev.InputDevice, ax, ay axisRange, rotation int) error {
	var x, y int
	var released bool
	for {
		ev, err := dev.ReadOne()
		if err != nil {
			return fmt.Errorf("reading event: %w", err)
		}
		switch ev.Type {
		case evdev.EV_ABS:
			switch ev.Code {
			case evdev.ABS_X, evdev.ABS_MT_POSITION_X:
				x = int(ev.Value)
			case evdev.ABS_Y, evdev.ABS_MT_POSITION_Y:
				y = int(ev.Value)
			}
		case evdev.EV_KEY:
			if ev.Code == evdev.BTN_TOUCH && ev.Value == 0 {
				released = true
			}
		case evdev.EV_SYN:
			if ev.Code == evdev.SYN_REPORT && released {
				col, row := cellFor(x, y, ax, ay, rotation)
				fmt.Printf("tap  raw=(%5d,%5d)  ->  cell=(col %3d, row %2d)\n", x, y, col, row)
				released = false
			}
		}
	}
}

// cellFor maps a raw digitiser coordinate to a console cell. It normalises each
// axis to [0,1], applies the clockwise rotation that aligns the portrait panel
// with the landscape console, then scales to cols x rows. Pure by design so it
// can be lifted verbatim into internal/touch and table-tested (§6.8).
func cellFor(x, y int, ax, ay axisRange, rotation int) (col, row int) {
	nx := norm(x, ax)
	ny := norm(y, ay)

	var u, v float64 // u across the landscape width, v down the height
	switch ((rotation % 360) + 360) % 360 {
	case 90:
		u, v = ny, 1-nx
	case 180:
		u, v = 1-nx, 1-ny
	case 270:
		u, v = 1-ny, nx
	default:
		u, v = nx, ny
	}

	col = clamp(int(u*float64(cols)), 0, cols-1)
	row = clamp(int(v*float64(rows)), 0, rows-1)
	return col, row
}

func norm(v int, r axisRange) float64 {
	span := r.max - r.min
	if span <= 0 {
		return 0
	}
	f := float64(v-r.min) / float64(span)
	switch {
	case f < 0:
		return 0
	case f > 1:
		return 1
	default:
		return f
	}
}

func clamp(v, lo, hi int) int {
	switch {
	case v < lo:
		return lo
	case v > hi:
		return hi
	default:
		return v
	}
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
