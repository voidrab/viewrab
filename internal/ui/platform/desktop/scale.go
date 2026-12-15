package desktop

import (
	"math"

	"viewrab/internal/ui/platform"
)

// Logical returns the size a window of size device pixels has at scale
// device pixels to one of the window's. A part of a pixel left over counts as
// a whole one, so that a frame drawn at that size covers all of the window.
func Logical(device platform.Size, scale float64) platform.Size {
	up := func(v int) int { return int(math.Ceil(float64(v)/scale - 1e-6)) }
	return platform.Size{W: up(device.W), H: up(device.H)}
}

// Device returns size at scale in device pixels, rounded as paint.NewScaled
// rounds it.
func Device(size platform.Size, scale float64) platform.Size {
	return platform.Size{W: int(math.Round(float64(size.W) * scale)), H: int(math.Round(float64(size.H) * scale))}
}

// DPIScale returns the scale for a screen of dpi dots per inch, where 96
// stands for one device pixel to one of the window's: between 1 and 4.
func DPIScale(dpi float64) float64 {
	if !(dpi > 96) { // also rejects NaN
		return 1
	}
	return min(dpi/96, 4)
}
