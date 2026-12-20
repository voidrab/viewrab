package paint

import "image"

// Snapshot copies what the canvas shows within r, logical and limited to the
// clip, into into, reused when it is large enough, and returns the copy. With
// Fade it draws something translucent that is drawn opaque: take a snapshot
// of its place, draw it, then fade it into the snapshot.
func (c *Canvas) Snapshot(r image.Rectangle, into *image.RGBA) *image.RGBA {
	dr := c.Device(r).Intersect(c.clip())
	need := 4 * dr.Dx() * dr.Dy()
	if into == nil || cap(into.Pix) < need {
		into = &image.RGBA{Pix: make([]uint8, need)}
	}
	*into = image.RGBA{Pix: into.Pix[:need], Stride: 4 * dr.Dx(), Rect: dr}
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		copy(into.Pix[into.PixOffset(dr.Min.X, y):][:4*dr.Dx()], c.Img.Pix[c.Img.PixOffset(dr.Min.X, y):][:4*dr.Dx()])
	}
	return into
}

// Fade mixes what was drawn since snap was taken back into it, keeping
// opacity of it, from 0, which leaves snap as it was, to 1, which keeps all
// that was drawn.
func (c *Canvas) Fade(snap *image.RGBA, opacity float64) {
	k := int32(min(max(opacity, 0), 1)*256 + 0.5)
	dr := snap.Rect.Intersect(c.Img.Rect)
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		s := snap.Pix[snap.PixOffset(dr.Min.X, y):][:4*dr.Dx()]
		d := c.Img.Pix[c.Img.PixOffset(dr.Min.X, y):][:4*dr.Dx()]
		for i := range d {
			b := int32(s[i])
			d[i] = uint8(b + (int32(d[i])-b)*k/256)
		}
	}
}
