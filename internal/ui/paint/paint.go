// Package paint is a small software painter over an RGBA bitmap: filled and
// stroked rectangles, square or rounded, image blits and a clip stack. Text
// and icons build on it.
//
// A canvas has a scale, the device pixels of its bitmap per logical pixel, as
// a high-density display has two or three. Everything is drawn at logical
// coordinates, which the canvas maps to device pixels, so that the interface
// keeps its size and gets sharper; bitmaps are drawn at device resolution.
package paint

import (
	"image"
	"image/color"
	"math"
	"sync"
)

// Canvas draws into Img, its bitmap in device pixels, limited to the current
// clip rectangle.
type Canvas struct {
	Img   *image.RGBA
	scale float64
	size  image.Point       // in logical pixels
	clips []image.Rectangle // in logical pixels
}

// New returns a canvas over a fresh w x h bitmap, at scale 1.
func New(w, h int) *Canvas { return NewScaled(w, h, 1) }

// NewScaled returns a canvas of w x h logical pixels at scale s, over a fresh
// bitmap of w*s x h*s device pixels. A scale that is not positive is 1.
func NewScaled(w, h int, s float64) *Canvas {
	if !(s > 0) { // also rejects NaN
		s = 1
	}
	c := &Canvas{scale: s, size: image.Pt(w, h)}
	c.Img = image.NewRGBA(c.Device(c.Bounds()))
	return c
}

// Resize returns a canvas of w x h logical pixels at scale s like
// NewScaled, over c's bitmap memory when it is large enough, so that a window
// being resized does not allocate a bitmap at every size it passes through.
// What the new canvas shows is undefined until drawn; c must not be used
// after.
func (c *Canvas) Resize(w, h int, s float64) *Canvas {
	if c == nil {
		return NewScaled(w, h, s)
	}
	n := newScaledHeader(w, h, s)
	r := n.Img.Rect
	if need := 4 * r.Dx() * r.Dy(); need <= cap(c.Img.Pix) {
		n.Img.Pix = c.Img.Pix[:need]
		return n
	}
	return NewScaled(w, h, s)
}

// newScaledHeader returns a canvas like NewScaled with no bitmap memory.
func newScaledHeader(w, h int, s float64) *Canvas {
	if !(s > 0) { // also rejects NaN
		s = 1
	}
	c := &Canvas{scale: s, size: image.Pt(w, h)}
	r := c.Device(c.Bounds())
	c.Img = &image.RGBA{Rect: r, Stride: 4 * r.Dx()}
	return c
}

// Scale returns the canvas's device pixels per logical pixel.
func (c *Canvas) Scale() float64 { return c.scale }

// Bounds returns the canvas's rectangle, in logical pixels.
func (c *Canvas) Bounds() image.Rectangle { return image.Rectangle{Max: c.size} }

// Device returns where the logical rectangle r lies in the bitmap. Every
// coordinate is mapped alone, so rectangles that share an edge share it in
// device pixels too and leave no seam.
func (c *Canvas) Device(r image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: c.devicePoint(r.Min), Max: c.devicePoint(r.Max)}
}

// devicePoint returns where the logical point p lies in the bitmap.
func (c *Canvas) devicePoint(p image.Point) image.Point {
	return image.Pt(c.dev(p.X), c.dev(p.Y))
}

// dev maps a logical coordinate to device pixels.
func (c *Canvas) dev(v int) int { return int(math.Round(float64(v) * c.scale)) }

// deviceLen maps a logical length, a width or radius, to device pixels: at
// least one pixel for a positive length, so that a hairline stays visible.
func (c *Canvas) deviceLen(v int) int {
	if v <= 0 {
		return v
	}
	return max(1, c.dev(v))
}

// Clip returns the rectangle drawing is currently limited to, in logical
// pixels.
func (c *Canvas) Clip() image.Rectangle {
	if n := len(c.clips); n > 0 {
		return c.clips[n-1]
	}
	return c.Bounds()
}

// clip returns the clip in device pixels.
func (c *Canvas) clip() image.Rectangle { return c.Device(c.Clip()) }

// PushClip narrows the clip to its intersection with r.
func (c *Canvas) PushClip(r image.Rectangle) {
	c.clips = append(c.clips, c.Clip().Intersect(r))
}

// PopClip restores the clip before the matching PushClip. An unmatched call
// does nothing.
func (c *Canvas) PopClip() {
	if n := len(c.clips); n > 0 {
		c.clips = c.clips[:n-1]
	}
}

// Fill paints r with col, blending source-over; col is non-premultiplied.
func (c *Canvas) Fill(r image.Rectangle, col color.NRGBA) { c.fill(c.Device(r), col) }

// fill is Fill in device pixels.
func (c *Canvas) fill(r image.Rectangle, col color.NRGBA) {
	r = r.Intersect(c.clip())
	if r.Empty() || col.A == 0 {
		return
	}
	pre := color.RGBAModel.Convert(col).(color.RGBA)
	if col.A == 255 {
		// An opaque fill replaces what is there: the first row is written
		// once and copied to the others.
		first := c.Img.Pix[c.Img.PixOffset(r.Min.X, r.Min.Y):][:4*r.Dx()]
		for i := 0; i < len(first); i += 4 {
			first[i], first[i+1], first[i+2], first[i+3] = pre.R, pre.G, pre.B, 255
		}
		for y := r.Min.Y + 1; y < r.Max.Y; y++ {
			copy(c.Img.Pix[c.Img.PixOffset(r.Min.X, y):][:4*r.Dx()], first)
		}
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := c.Img.Pix[c.Img.PixOffset(r.Min.X, y):][:4*r.Dx()]
		for i := 0; i < len(row); i += 4 {
			blend(row[i:i+4:i+4], pre)
		}
	}
}

// Stroke paints a border of the given width just inside r.
func (c *Canvas) Stroke(r image.Rectangle, width int, col color.NRGBA) {
	c.stroke(c.Device(r), c.deviceLen(width), col)
}

// stroke is Stroke in device pixels.
func (c *Canvas) stroke(r image.Rectangle, width int, col color.NRGBA) {
	w := min(width, r.Dx()/2+1, r.Dy()/2+1)
	if w <= 0 {
		return
	}
	c.fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), col)
	c.fill(image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), col)
	c.fill(image.Rect(r.Min.X, r.Min.Y+w, r.Min.X+w, r.Max.Y-w), col)
	c.fill(image.Rect(r.Max.X-w, r.Min.Y+w, r.Max.X, r.Max.Y-w), col)
}

// FillRound paints r with col like Fill, with its corners rounded to radius
// and their edges anti-aliased. A radius of half the shorter side or more
// makes the ends round, and a square r a circle.
func (c *Canvas) FillRound(r image.Rectangle, radius int, col color.NRGBA) {
	c.round(c.Device(r), c.deviceLen(radius), 0, col)
}

// StrokeRound paints a border of the given width just inside r like Stroke,
// following the corners rounded to radius.
func (c *Canvas) StrokeRound(r image.Rectangle, radius, width int, col color.NRGBA) {
	if width <= 0 {
		return
	}
	c.round(c.Device(r), c.deviceLen(radius), c.deviceLen(width), col)
}

// round paints the rounded rectangle r, or with a positive width only the
// band of that width inside its edge, all in device pixels. The straight
// parts are plain fills; only the corner squares are worked out pixel by
// pixel.
func (c *Canvas) round(r image.Rectangle, radius, width int, col color.NRGBA) {
	radius = min(radius, r.Dx()/2, r.Dy()/2)
	if radius <= 0 {
		if width > 0 {
			c.stroke(r, width, col)
		} else {
			c.fill(r, col)
		}
		return
	}
	if col.A == 0 {
		return
	}
	x0, y0, x1, y1, k := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, radius
	if width > radius {
		// A band wider than the corners: no straight parts to spare.
		c.curve(r, r, radius, width, col)
		return
	}
	var straight []image.Rectangle
	if width > 0 {
		straight = []image.Rectangle{
			image.Rect(x0+k, y0, x1-k, y0+width), image.Rect(x0+k, y1-width, x1-k, y1),
			image.Rect(x0, y0+k, x0+width, y1-k), image.Rect(x1-width, y0+k, x1, y1-k),
		}
	} else {
		straight = []image.Rectangle{
			image.Rect(x0+k, y0, x1-k, y1), image.Rect(x0, y0+k, x0+k, y1-k), image.Rect(x1-k, y0+k, x1, y1-k),
		}
	}
	for _, s := range straight {
		c.fill(s, col)
	}
	for _, corner := range []image.Rectangle{
		image.Rect(x0, y0, x0+k, y0+k), image.Rect(x1-k, y0, x1, y0+k),
		image.Rect(x0, y1-k, x0+k, y1), image.Rect(x1-k, y1-k, x1, y1),
	} {
		c.curve(r, corner, radius, width, col)
	}
}

// curve paints the part within area of the rounded rectangle r, or of its
// band of the given width, blending each pixel by how much of it is covered.
func (c *Canvas) curve(r, area image.Rectangle, radius, width int, col color.NRGBA) {
	area = area.Intersect(c.clip())
	cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	hx, hy := float64(r.Dx())/2, float64(r.Dy())/2
	inner := float64(max(radius-width, 0))
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := c.Img.Pix[c.Img.PixOffset(area.Min.X, y):][:4*area.Dx()]
		for i := 0; i < len(row); i += 4 {
			px, py := float64(area.Min.X+i/4)+0.5-cx, float64(y)+0.5-cy
			cov := coverage(px, py, hx, hy, float64(radius))
			if width > 0 {
				w := float64(width)
				cov -= coverage(px, py, hx-w, hy-w, inner)
			}
			if cov <= 0 {
				continue
			}
			// Premultiplied, at the covered share of the colour's opacity.
			a := uint32(float64(col.A)*min(cov, 1) + 0.5)
			pre := color.RGBA{uint8(uint32(col.R) * a / 255), uint8(uint32(col.G) * a / 255), uint8(uint32(col.B) * a / 255), uint8(a)}
			blend(row[i:i+4:i+4], pre)
		}
	}
}

// Shadow paints a soft shadow around r, whose corners are rounded to radius:
// a ring of black at each of the opacities given, outwards from r's edge, the
// rings dropped by drop pixels. A dropped shadow is filled inside its rings at
// the first opacity, so that none of the backdrop shows between r and the
// shadow below it; that fill is left out where r covers it, since what casts
// the shadow is drawn there.
//
// Each shape of shadow is drawn once, into a template no larger than its
// corners need, and stretched along its straight sides to the size of r:
// the rings are the same all along them.
func (c *Canvas) Shadow(r image.Rectangle, radius, drop int, opacities []uint8) {
	if len(opacities) == 0 || r.Empty() {
		return
	}
	radius = max(min(radius, r.Dx()/2, r.Dy()/2), 0)
	t := shadowTemplate(c.scale, r.Size(), radius, drop, opacities)
	rd := c.Device(r)
	// Where the template's box lies on the canvas when its left and top
	// edges meet r's (o1), and when its right and bottom edges do (o2).
	o1 := rd.Min.Sub(t.box.Min)
	o2 := rd.Max.Sub(t.box.Max)
	split := t.split
	area := image.Rectangle{Min: o1, Max: o2.Add(t.size)}.Intersect(c.clip())
	k := c.deviceLen(radius)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		sy := y - o1.Y
		switch {
		case sy < split.Y:
		case y-o2.Y >= split.Y:
			sy = y - o2.Y
		default:
			sy = split.Y
		}
		// What casts the shadow covers the middle of r, and the rings need
		// not be blended there.
		skip0, skip1 := 0, 0
		switch {
		case y >= rd.Min.Y+k && y < rd.Max.Y-k:
			skip0, skip1 = rd.Min.X, rd.Max.X
		case y >= rd.Min.Y && y < rd.Max.Y:
			skip0, skip1 = rd.Min.X+k, rd.Max.X-k
		}
		row := c.Img.Pix[c.Img.PixOffset(area.Min.X, y):][:4*area.Dx()]
		src := t.alpha[sy*t.size.X:][:t.size.X]
		for x := area.Min.X; x < area.Max.X; x++ {
			if x >= skip0 && x < skip1 {
				x = skip1 - 1
				continue
			}
			sx := x - o1.X
			switch {
			case sx < split.X:
			case x-o2.X >= split.X:
				sx = x - o2.X
			default:
				sx = split.X
			}
			a := uint32(src[sx])
			if a == 0 {
				continue
			}
			d := row[4*(x-area.Min.X):][:4:4]
			inv := 255 - a
			d[0] = uint8((uint32(d[0])*inv + 127) / 255)
			d[1] = uint8((uint32(d[1])*inv + 127) / 255)
			d[2] = uint8((uint32(d[2])*inv + 127) / 255)
			d[3] = uint8(a + (uint32(d[3])*inv+127)/255)
		}
	}
}

// shadow is a drawn shadow: the opacity of each of its device pixels, size
// wide and high, around the box of what casts it. split is the middle of the
// shadow, dropped below the box: the column and row it repeats along the
// sides, and from which on it is aligned with the far edges of what casts it.
type shadow struct {
	alpha []uint8
	size  image.Point
	box   image.Rectangle
	split image.Point
}

// shadowKey names the shape of a shadow, all a template depends on. Its
// width and height are those of what casts it, or the least that stretches
// to any wider or taller one when it is wider or taller than that.
type shadowKey struct {
	scale              float64
	w, h, radius, drop int
	opacities          string
}

var (
	shadowsMu sync.Mutex
	shadows   = map[shadowKey]*shadow{}
)

// shadowTemplate returns the template of the shadow of a size box with
// corners rounded to radius, drawing it the first time it is asked for.
func shadowTemplate(scale float64, size image.Point, radius, drop int, opacities []uint8) *shadow {
	// Beyond the corners and a column and a row more, the straight sides
	// only repeat: two more device pixels than the corners at any scale.
	least := 2*radius + 2 + int(math.Ceil(2/scale))
	key := shadowKey{scale: scale, w: min(size.X, least), h: min(size.Y, least), radius: radius, drop: drop, opacities: string(opacities)}
	shadowsMu.Lock()
	defer shadowsMu.Unlock()
	if t, ok := shadows[key]; ok {
		return t
	}
	if len(shadows) >= 256 {
		clear(shadows) // shapes come and go as windows are resized
	}
	e := len(opacities) + 1
	box := image.Rect(e, e, e+key.w, e+key.h)
	tc := NewScaled(key.w+2*e, key.h+2*e+max(drop, 0), scale)
	tc.drawShadow(box, radius, drop, opacities)
	t := &shadow{size: tc.Img.Rect.Size(), box: tc.Device(box), split: tc.devicePoint(image.Pt(e+key.w/2, e+max(drop, 0)+key.h/2))}
	t.alpha = make([]uint8, t.size.X*t.size.Y)
	for i := range t.alpha {
		t.alpha[i] = tc.Img.Pix[4*i+3]
	}
	shadows[key] = t
	return t
}

// drawShadow draws the shadow Shadow describes, ring by ring.
func (c *Canvas) drawShadow(r image.Rectangle, radius, drop int, opacities []uint8) {
	if drop > 0 {
		c.FillRound(r.Add(image.Pt(0, drop)), radius, color.NRGBA{0, 0, 0, opacities[0]})
	}
	for i, a := range opacities {
		c.StrokeRound(r.Inset(-1-i).Add(image.Pt(0, drop)), radius+i, 1, color.NRGBA{0, 0, 0, a})
	}
}

// coverage returns how much of the pixel centred at (px, py) lies inside the
// rectangle of half-size (hx, hy) centred at the origin, with corners rounded
// to radius r: 1 well inside, 0 well outside, and in between on the edge. An
// empty rectangle covers nothing.
func coverage(px, py, hx, hy, r float64) float64 {
	if hx <= 0 || hy <= 0 {
		return 0
	}
	qx, qy := math.Abs(px)-hx+r, math.Abs(py)-hy+r
	ox, oy := max(qx, 0), max(qy, 0)
	d := math.Sqrt(ox*ox+oy*oy) + min(max(qx, qy), 0) - r
	return max(min(0.5-d, 1), 0)
}

// DrawImage blends src over the canvas with its top-left corner at the
// logical point p. src is taken in device pixels and is not scaled, so that
// it is drawn sharp: on a canvas at scale 2, an icon filling 16 logical pixels
// must be 32 pixels wide. It must be premultiplied, as image.RGBA samples are.
func (c *Canvas) DrawImage(p image.Point, src *image.RGBA) {
	p = c.devicePoint(p)
	dst := src.Rect.Sub(src.Rect.Min).Add(p).Intersect(c.clip())
	if dst.Empty() {
		return
	}
	off := dst.Min.Sub(p).Add(src.Rect.Min)
	for y := 0; y < dst.Dy(); y++ {
		s := src.Pix[src.PixOffset(off.X, off.Y+y):][:4*dst.Dx()]
		d := c.Img.Pix[c.Img.PixOffset(dst.Min.X, dst.Min.Y+y):][:4*dst.Dx()]
		for i := 0; i < len(s); i += 4 {
			blend(d[i:i+4:i+4], color.RGBA{s[i], s[i+1], s[i+2], s[i+3]})
		}
	}
}

// blend composites the premultiplied pixel src over d in place.
func blend(d []uint8, src color.RGBA) {
	if src.A == 255 {
		d[0], d[1], d[2], d[3] = src.R, src.G, src.B, 255
		return
	}
	inv := 255 - uint32(src.A)
	d[0] = uint8(uint32(src.R) + (uint32(d[0])*inv+127)/255)
	d[1] = uint8(uint32(src.G) + (uint32(d[1])*inv+127)/255)
	d[2] = uint8(uint32(src.B) + (uint32(d[2])*inv+127)/255)
	d[3] = uint8(uint32(src.A) + (uint32(d[3])*inv+127)/255)
}

// DrawScaled replaces the pixels of dst, a rectangle in device pixels, with
// src stretched to fill it, using nearest-neighbour sampling. src must be
// opaque, because its pixels replace the canvas's rather than blend over
// them. It is meant for showing a page rendered at a slightly different size
// than its slot.
//
// dst is in device pixels because what is drawn this way is laid out in
// them: the tiles of a page, which must meet with no seam, each copied one to
// one when rendered at the size of its place. Callers map a logical rectangle
// with Device.
func (c *Canvas) DrawScaled(dst image.Rectangle, src *image.RGBA) {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if dst.Empty() || sw == 0 || sh == 0 {
		return
	}
	clip := dst.Intersect(c.clip())
	if clip.Empty() {
		return
	}
	if dst.Dx() == sw && dst.Dy() == sh {
		from := clip.Min.Sub(dst.Min).Add(src.Rect.Min)
		for y := 0; y < clip.Dy(); y++ {
			copy(c.Img.Pix[c.Img.PixOffset(clip.Min.X, clip.Min.Y+y):][:4*clip.Dx()], src.Pix[src.PixOffset(from.X, from.Y+y):])
		}
		return
	}
	// The source column of each destination column is the same on every row.
	cols := make([]int, clip.Dx())
	for i := range cols {
		cols[i] = 4 * ((clip.Min.X + i - dst.Min.X) * sw / dst.Dx())
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		sy := src.Rect.Min.Y + (y-dst.Min.Y)*sh/dst.Dy()
		srow := src.Pix[src.PixOffset(src.Rect.Min.X, sy):]
		row := c.Img.Pix[c.Img.PixOffset(clip.Min.X, y):][:4*clip.Dx()]
		for i := 0; i < len(row); i += 4 {
			s := srow[cols[i/4] : cols[i/4]+4 : cols[i/4]+4]
			row[i], row[i+1], row[i+2], row[i+3] = s[0], s[1], s[2], s[3]
		}
	}
}

// Glow returns a bitmap of size device pixels filled with a radial gradient:
// inner at centre, blending to outer along an ellipse of radii rx and ry, and
// outer beyond it. Positions and radii are in device pixels. It is meant to
// be made once per window size and copied in with DrawScaled.
//
// The gradient is worked out once for each block of glowBlock pixels square:
// it changes far too slowly for the blocks to show, and a window being resized
// makes one at every size it passes through.
func Glow(size, centre image.Point, rx, ry float64, inner, outer color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: size})
	if size.X <= 0 || size.Y <= 0 {
		return img
	}
	if rx <= 0 || ry <= 0 {
		rx, ry = 1, 1
	}
	// The blend follows a smooth step of the distance, which hides the bands
	// a linear ramp shows on a dark backdrop.
	lerp := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	row := make([]uint8, 4*size.X)
	for y0 := 0; y0 < size.Y; y0 += glowBlock {
		dy := (float64(y0) + glowBlock/2 - float64(centre.Y)) / ry
		for x0 := 0; x0 < size.X; x0 += glowBlock {
			dx := (float64(x0) + glowBlock/2 - float64(centre.X)) / rx
			t := min(math.Sqrt(dx*dx+dy*dy), 1)
			t = t * t * (3 - 2*t)
			px := [4]uint8{lerp(inner.R, outer.R, t), lerp(inner.G, outer.G, t), lerp(inner.B, outer.B, t), 255}
			for x := x0; x < min(x0+glowBlock, size.X); x++ {
				copy(row[4*x:], px[:])
			}
		}
		for y := y0; y < min(y0+glowBlock, size.Y); y++ {
			copy(img.Pix[img.PixOffset(0, y):], row)
		}
	}
	return img
}

// glowBlock is the side of the blocks Glow works the gradient out for.
const glowBlock = 4
