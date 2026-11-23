package frontend

import (
	"testing"

	"github.com/DevinRiley/nes"
)

func TestStickButtons(t *testing.T) {
	for _, test := range []struct {
		x, y float64
		want byte
	}{
		{0, 0, 0},
		{0.3, -0.3, 0}, // not pushed far enough
		{-1, 0, nes.ButtonLeft},
		{0.8, -0.8, nes.ButtonRight | nes.ButtonUp},
		{0, 1, nes.ButtonDown},
	} {
		if got := stickButtons(test.x, test.y); got != test.want {
			t.Errorf("stick at %v, %v: got %#x, want %#x", test.x, test.y, got, test.want)
		}
	}
}
