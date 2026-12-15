package win32

import "image"

// printDPI is the most dots per inch pages are rendered at for printing: text
// is sharp at it, and a page's bitmap stays at a few dozen megabytes.
const printDPI = 300

// paper is what a printer reports of its paper, in its own dots: the size of
// the sheet, the area it can print on, and the density.
type paper struct {
	sheet     image.Point
	printable image.Rectangle
	dpi       image.Point
}

// place returns where on the paper a page of w by h points goes, relative to
// the printable area's corner, as Windows positions what is printed: at its
// own size in the middle of the sheet, or scaled down to the printable area
// if it is larger. A page that lies the other way than the sheet is turned by
// a quarter, which turned reports; r is then its place once turned.
func (p paper) place(w, h float64) (r image.Rectangle, turned bool) {
	if (w > h) != (p.sheet.X > p.sheet.Y) && w != h {
		w, h, turned = h, w, true
	}
	pw, ph := w*float64(p.dpi.X)/72, h*float64(p.dpi.Y)/72
	area := p.printable
	s := min(1, float64(area.Dx())/pw, float64(area.Dy())/ph)
	// A page the size of the sheet keeps its size: what the printer cannot
	// reach is its margin.
	if pw <= float64(p.sheet.X)*1.01 && ph <= float64(p.sheet.Y)*1.01 {
		s = 1
	}
	size := image.Pt(int(pw*s+0.5), int(ph*s+0.5))
	at := p.sheet.Sub(size).Div(2)
	if s < 1 {
		at = area.Min.Add(area.Size().Sub(size).Div(2))
	}
	at = at.Sub(area.Min)
	return image.Rectangle{Min: at, Max: at.Add(size)}, turned
}

// quarterTurn returns img turned clockwise by a quarter.
func quarterTurn(img *image.RGBA) *image.RGBA {
	b := img.Rect
	out := image.NewRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := range b.Dy() {
		row := img.Pix[y*img.Stride:]
		for x := range b.Dx() {
			o := x*out.Stride + 4*(b.Dy()-1-y)
			copy(out.Pix[o:o+4], row[4*x:4*x+4])
		}
	}
	return out
}

// printRange returns the pages to print, counted from zero, [first, last),
// for the range the user chose, counted from one, of n pages.
func printRange(from, to, n int) (first, last int) {
	if from > to {
		from, to = to, from
	}
	return max(from, 1) - 1, min(to, n)
}
