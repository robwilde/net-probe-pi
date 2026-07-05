package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Portrait digitiser ranges used across the cases (round spans keep the
// expected cells exact): X in [0,400], Y in [0,1280].
var (
	testAX = axisRange{min: 0, max: 400}
	testAY = axisRange{min: 0, max: 1280}
)

func TestCellFor(t *testing.T) {
	cases := []struct {
		name             string
		rotation         int
		x, y             int
		wantCol, wantRow int
	}{
		// rotation 0 — identity mapping, plus far-corner clamping.
		{"rot0 origin", 0, 0, 0, 0, 0},
		{"rot0 centre", 0, 200, 640, 80, 12},
		{"rot0 far corner clamps", 0, 400, 1280, 159, 24},

		// rotation 90 (default) — u=ny, v=1-nx.
		{"rot90 origin", 90, 0, 0, 0, 24},
		{"rot90 x-max", 90, 400, 0, 0, 0},
		{"rot90 y-max", 90, 0, 1280, 159, 24},
		{"rot90 both-max", 90, 400, 1280, 159, 0},
		{"rot90 centre", 90, 200, 640, 80, 12},

		// rotation 180 / 270 corners.
		{"rot180 origin", 180, 0, 0, 159, 24},
		{"rot270 origin", 270, 0, 0, 159, 0},

		// rotation is normalised mod 360 (and handles negatives).
		{"rot450 == rot90", 450, 0, 1280, 159, 24},
		{"rot-270 == rot90", -270, 0, 1280, 159, 24},

		// out-of-range raw coords clamp into the panel.
		{"below min clamps", 90, -50, -50, 0, 24},
		{"above max clamps", 90, 999, 9999, 159, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			col, row := cellFor(tc.x, tc.y, testAX, testAY, tc.rotation)
			assert.Equal(t, tc.wantCol, col, "col")
			assert.Equal(t, tc.wantRow, row, "row")
		})
	}
}

func TestNorm(t *testing.T) {
	r := axisRange{min: 100, max: 200}
	assert.Equal(t, 0.0, norm(100, r))
	assert.Equal(t, 0.5, norm(150, r))
	assert.Equal(t, 1.0, norm(200, r))
	assert.Equal(t, 0.0, norm(50, r), "below min clamps to 0")
	assert.Equal(t, 1.0, norm(500, r), "above max clamps to 1")
	assert.Equal(t, 0.0, norm(10, axisRange{min: 5, max: 5}), "zero span is safe")
}

func TestClamp(t *testing.T) {
	assert.Equal(t, 0, clamp(-3, 0, 159))
	assert.Equal(t, 159, clamp(200, 0, 159))
	assert.Equal(t, 42, clamp(42, 0, 159))
}
