package paint

import (
	"image"
	"image/color"
	"testing"
)

func TestSnapshotAndFade(t *testing.T) {
	c := NewScaled(10, 10, 2)
	c.Fill(c.Bounds(), color.NRGBA{0, 0, 0, 255})
	c.PushClip(image.Rect(0, 0, 5, 10))
	r := image.Rect(2, 2, 8, 8)
	snap := c.Snapshot(r, nil)
	if snap.Rect != image.Rect(4, 4, 10, 16) {
		t.Fatalf("snapshot of %v", snap.Rect)
	}
	c.Fill(r, color.NRGBA{200, 100, 0, 255})
	c.Fade(snap, 0.5)
	if got := c.Img.RGBAAt(5, 5); got != (color.RGBA{100, 50, 0, 255}) {
		t.Errorf("faded to %v", got)
	}
	// What the clip kept out is not touched; what the snapshot left out is not.
	if got := c.Img.RGBAAt(12, 5); got != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("outside the clip: %v", got)
	}
	// A large enough buffer is reused; a fade by 0 and by 1.
	again := c.Snapshot(image.Rect(2, 2, 4, 4), snap)
	if &again.Pix[0] != &snap.Pix[0] {
		t.Error("the buffer was not reused")
	}
	c.Fill(image.Rect(2, 2, 4, 4), color.NRGBA{255, 255, 255, 255})
	c.Fade(again, 0)
	if got := c.Img.RGBAAt(5, 5); got != (color.RGBA{100, 50, 0, 255}) {
		t.Errorf("a fade by 0 kept %v", got)
	}
	c.Fill(image.Rect(2, 2, 4, 4), color.NRGBA{255, 255, 255, 255})
	c.Fade(c.Snapshot(image.Rect(2, 2, 4, 4), nil), 1)
	if got := c.Img.RGBAAt(5, 5); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("a fade by 1 kept %v", got)
	}
}
