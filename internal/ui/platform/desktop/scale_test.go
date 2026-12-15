package desktop

import (
	"math"
	"testing"

	"viewrab/internal/ui/platform"
)

func TestScaledSizesCoverTheWindow(t *testing.T) {
	for _, scale := range []float64{1, 1.1, 1.25, 1.5, 1.75, 2, 3} {
		for w := 600; w < 700; w++ {
			device := platform.Size{W: w, H: w + 7}
			frame := Device(Logical(device, scale), scale)
			if d := frame.W - device.W; d < 0 || float64(d) > math.Ceil(scale) {
				t.Errorf("at %v a window %d wide gets a frame %d wide", scale, device.W, frame.W)
			}
			if frame.H < device.H {
				t.Errorf("at %v a window %d high gets a frame %d high", scale, device.H, frame.H)
			}
		}
	}
	// A size the scale divides comes back as it was.
	if got := Logical(platform.Size{W: 330, H: 1100}, 1.1); got != (platform.Size{W: 300, H: 1000}) {
		t.Errorf("Logical = %v", got)
	}
}

func TestDPIScale(t *testing.T) {
	for dpi, want := range map[float64]float64{0: 1, 72: 1, 96: 1, 144: 1.5, 192: 2, 9600: 4, math.NaN(): 1} {
		if got := DPIScale(dpi); got != want {
			t.Errorf("DPIScale(%v) = %v, want %v", dpi, got, want)
		}
	}
}
