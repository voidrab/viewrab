// Package desktop holds what the windowing backends share of desktop
// conventions: keysyms, the text/uri-list format of dragged files, the limits
// on clipboard transfers, and the BGRA pixel layout that display servers and
// Windows bitmaps take.
package desktop

import (
	"encoding/binary"
	"image"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
)

// URIListMime is the format files are dragged in: a list of URIs, one per
// line.
const URIListMime = "text/uri-list"

// MaxPaste bounds how much clipboard text, or dropped data, is read, and
// PasteTimeout bounds how long the program that holds it has to supply it.
const (
	MaxPaste     = 8 << 20
	PasteTimeout = 2 * time.Second
)

// ParseURIList returns the local paths of the file URIs in list, a
// text/uri-list, given the name of this host: comments, other schemes and
// files on other hosts are left out.
func ParseURIList(list, host string) []string {
	var paths []string
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || u.Path == "" {
			continue
		}
		if u.Host == "" || u.Host == "localhost" || u.Host == host {
			paths = append(paths, u.Path)
		}
	}
	return paths
}

// CopyBGRA copies src, premultiplied RGBA, into dst in the blue, green, red,
// alpha byte order of Wayland's ARGB8888 and of the usual 32-bit X11 pixel on
// little-endian hosts. dst must hold the whole image, and stride is the length
// of a row of dst in bytes.
func CopyBGRA(dst []byte, stride int, src *image.RGBA) { UpdateBGRA(dst, stride, src, src.Rect) }

// UpdateBGRA is CopyBGRA for a dst that already holds an earlier frame, and
// within area of src only: it writes only the pixels that differ, and
// returns the rectangle they lie in, empty when dst already shows src
// there.
func UpdateBGRA(dst []byte, stride int, src *image.RGBA, area image.Rectangle) image.Rectangle {
	return bgra(dst, stride, src, area, true)
}

// DiffBGRA returns the rectangle of the pixels of src that differ from dst,
// laid out as CopyBGRA writes it, without changing dst.
func DiffBGRA(dst []byte, stride int, src *image.RGBA) image.Rectangle {
	return bgra(dst, stride, src, src.Rect, false)
}

// bgra compares src with dst within area, writing the pixels that differ
// when write is set, and returns where they lie. Large areas are done a band
// of rows on each processor.
func bgra(dst []byte, stride int, src *image.RGBA, area image.Rectangle, write bool) image.Rectangle {
	area = area.Intersect(src.Rect).Sub(src.Rect.Min)
	if area.Empty() {
		return image.Rectangle{}
	}
	h := area.Dy()
	bands := 1
	if area.Dx()*h >= 1<<18 {
		bands = min(runtime.GOMAXPROCS(0), 8, h)
	}
	if bands <= 1 {
		return bgraRows(dst, stride, src, area, write)
	}
	changed := make([]image.Rectangle, bands)
	var wg sync.WaitGroup
	for b := range bands {
		wg.Go(func() {
			band := area
			band.Min.Y, band.Max.Y = area.Min.Y+h*b/bands, area.Min.Y+h*(b+1)/bands
			changed[b] = bgraRows(dst, stride, src, band, write)
		})
	}
	wg.Wait()
	var out image.Rectangle
	for _, r := range changed {
		out = out.Union(r)
	}
	return out
}

// bgraRows is bgra for one band, area, in src's own coordinates from 0.
func bgraRows(dst []byte, stride int, src *image.RGBA, area image.Rectangle, write bool) image.Rectangle {
	out := image.Rectangle{Min: area.Max, Max: area.Min}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		s := src.Pix[y*src.Stride+4*area.Min.X:][:4*area.Dx()]
		d := dst[y*stride+4*area.Min.X:][:4*area.Dx()]
		first, last := -1, -1
		for i := 0; i < len(s); i += 4 {
			// Swapping red and blue in one word: RGBA and BGRA read as
			// little-endian words differ only in their low and third bytes.
			v := binary.LittleEndian.Uint32(s[i:])
			v = v&0xff00ff00 | v>>16&0xff | v&0xff<<16
			if binary.LittleEndian.Uint32(d[i:]) != v {
				if write {
					binary.LittleEndian.PutUint32(d[i:], v)
				}
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first >= 0 {
			x0 := area.Min.X
			out.Min.X, out.Max.X = min(out.Min.X, x0+first/4), max(out.Max.X, x0+last/4+1)
			out.Min.Y, out.Max.Y = min(out.Min.Y, y), max(out.Max.Y, y+1)
		}
	}
	if out.Empty() {
		return image.Rectangle{}
	}
	return out
}
