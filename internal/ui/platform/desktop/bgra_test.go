package desktop

import (
	"image"
	"image/color"
	"testing"
)

// TestUpdateBGRAWritesAndFindsWhatChanged verifies that UpdateBGRA writes
// the pixels that differ, within its area only, and returns where they are,
// and that DiffBGRA finds the same without writing; on images small enough
// to copy at once and large enough to share out.
func TestUpdateBGRAWritesAndFindsWhatChanged(t *testing.T) {
	for _, size := range []image.Point{{7, 5}, {1000, 700}} {
		src := image.NewRGBA(image.Rectangle{Max: size})
		dst := make([]byte, len(src.Pix))
		whole := src.Rect
		if got := UpdateBGRA(dst, src.Stride, src, whole); !got.Empty() {
			t.Errorf("%v: a blank frame over a blank buffer changed %v", size, got)
		}
		src.SetRGBA(2, 1, color.RGBA{10, 20, 30, 255})
		src.SetRGBA(size.X-1, size.Y-2, color.RGBA{1, 2, 3, 4})
		want := image.Rect(2, 1, size.X, size.Y-1)
		if got := DiffBGRA(dst, src.Stride, src); got != want {
			t.Errorf("%v: diff = %v, want %v", size, got, want)
		}
		if dst[1*src.Stride+2*4] != 0 {
			t.Errorf("%v: DiffBGRA wrote", size)
		}
		// Within an area that leaves the second pixel out.
		if got := UpdateBGRA(dst, src.Stride, src, image.Rect(0, 0, 4, 4)); got != image.Rect(2, 1, 3, 2) {
			t.Errorf("%v: update within an area = %v", size, got)
		}
		if p := dst[1*src.Stride+2*4:][:4]; p[0] != 30 || p[1] != 20 || p[2] != 10 || p[3] != 255 {
			t.Errorf("%v: pixel = %v, want BGRA", size, p)
		}
		if p := dst[(size.Y-2)*src.Stride+(size.X-1)*4:][:4]; p[3] != 0 {
			t.Errorf("%v: a pixel outside the area was written", size)
		}
		CopyBGRA(dst, src.Stride, src)
		if got := DiffBGRA(dst, src.Stride, src); !got.Empty() {
			t.Errorf("%v: after a copy, %v still differs", size, got)
		}
	}
}

func BenchmarkUpdateBGRAUnchanged(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 2880, 1800))
	dst := make([]byte, len(src.Pix))
	for b.Loop() {
		UpdateBGRA(dst, src.Stride, src, src.Rect)
	}
}

// TestUpdateBGRAOutsideTheImage verifies that an area that misses the image
// changes nothing.
func TestUpdateBGRAOutsideTheImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	src.SetRGBA(1, 1, color.RGBA{1, 2, 3, 255})
	dst := make([]byte, len(src.Pix))
	if got := UpdateBGRA(dst, src.Stride, src, image.Rect(10, 10, 20, 20)); !got.Empty() || dst[src.PixOffset(1, 1)+3] != 0 {
		t.Errorf("an area outside the image changed %v", got)
	}
}
