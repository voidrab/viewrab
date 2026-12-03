package pageview

import (
	"image"
	"image/color"
	"testing"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
)

var markColor = color.NRGBA{0x20, 0xa0, 0x40, 0xff}

// sigView is a text view of two pages with a signature mark over the start of
// the first line of page 0, over a link, an invisible mark, and a mark on page
// 1. Clicked marks are sent to opened.
func sigView(t *testing.T) (*View, *[]int) {
	t.Helper()
	link := gopdfrab.Link{Box: gopdfrab.Rect{X0: 10, Y0: 10, X1: 40, Y1: 22}, URI: "https://example.com", Page: -1}
	v, _, _ := textView(t, 2, []gopdfrab.Link{link})
	var opened []int
	v.opts.OpenSignature = func(id int) { opened = append(opened, id) }
	v.SetSignatures([]SignatureMark{
		{ID: 7, Page: 0, Box: gopdfrab.Rect{X0: 5, Y0: 5, X1: 50, Y1: 25}, Color: markColor},
		{ID: 9, Page: 1, Box: gopdfrab.Rect{X0: 5, Y0: 5, X1: 50, Y1: 25}, Color: markColor},
		{ID: 10, Page: 5, Box: gopdfrab.Rect{X0: 5, Y0: 5, X1: 50, Y1: 25}}, // no such page
	})
	return v, &opened
}

func TestSetSignaturesKeepsOnlyVisibleMarks(t *testing.T) {
	v, _ := sigView(t)
	if n := len(v.sigs.marks); n != 2 {
		t.Fatalf("%d marks kept, want 2", n)
	}
}

func TestHoveringASignatureWinsOverTheLinkBelow(t *testing.T) {
	v, _ := sigView(t)
	c := paint.New(124, 300)
	ready(t, v, c, 0)
	if !v.HandlePointer(ptr(platform.Move, platform.None, at(v, 0, 20, 15).X, at(v, 0, 20, 15).Y)) {
		t.Error("moving onto a mark asked for no redraw")
	}
	if !v.OverSignature() || !v.OverLink() {
		t.Errorf("OverSignature %v, OverLink %v over a mark", v.OverSignature(), v.OverLink())
	}
	if v.text.hovered != nil || v.OverText() {
		t.Error("the link or text under the mark is hovered too")
	}
	move(v, at(v, 0, 80, 80))
	if v.OverSignature() {
		t.Error("the mark stays hovered off it")
	}
	move(v, at(v, 0, 20, 15))
	v.HandlePointer(platform.PointerEvent{Kind: platform.Leave})
	if v.OverSignature() {
		t.Error("the mark stays hovered after the pointer leaves")
	}
}

func TestClickingASignatureOpensIt(t *testing.T) {
	v, opened := sigView(t)
	c := paint.New(124, 300)
	ready(t, v, c, 0)
	p := at(v, 0, 20, 15)
	press(v, p)
	if v.text.selecting {
		t.Error("a press on a mark started a selection")
	}
	release(v, p)
	if len(*opened) != 1 || (*opened)[0] != 7 {
		t.Fatalf("opened %v, want [7]", *opened)
	}
	// A release off the mark it began on opens nothing.
	press(v, p)
	release(v, at(v, 0, 80, 80))
	// Nor does a click beside it.
	press(v, at(v, 0, 80, 80))
	release(v, at(v, 0, 80, 80))
	if len(*opened) != 1 {
		t.Errorf("opened %v, want only [7]", *opened)
	}
}

func TestSignatureMarksAreDrawn(t *testing.T) {
	v, _ := sigView(t)
	c := paint.New(124, 300)
	ready(t, v, c, 0)
	marks := v.sigs.marks
	r := v.markRect(image.Point{}, 0, marks[0].Box)
	edge := func() color.RGBA { return c.Img.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y) }
	inside := func() color.RGBA { return c.Img.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }
	v.SetSignatures(nil)
	v.Draw(c)
	plainEdge, plainInside := edge(), inside()
	v.SetSignatures(marks)
	v.Draw(c)
	rest, restInside := edge(), inside()
	if rest == plainEdge {
		t.Error("the mark is not outlined at rest")
	}
	if restInside != plainInside {
		t.Error("the mark is washed at rest")
	}
	move(v, at(v, 0, 20, 15))
	v.Draw(c)
	if h := inside(); h == plainInside {
		t.Error("the hovered mark is not washed")
	}
}

func TestRevealSignatureScrollsAndHighlights(t *testing.T) {
	v, _ := sigView(t)
	if v.RevealSignature(8) || v.RevealSignature(99) {
		t.Error("revealed a mark that is not shown")
	}
	if !v.RevealSignature(9) {
		t.Fatal("did not reveal the mark on page 1")
	}
	if v.Page() != 1 || v.sigs.flashed < 0 {
		t.Errorf("page %d, flashed %d", v.Page(), v.sigs.flashed)
	}
	move(v, image.Pt(1, 1))
	if v.sigs.flashed >= 0 {
		t.Error("the highlight stays after the pointer moves")
	}
}

func TestSignatureRectFindsAMark(t *testing.T) {
	v, _ := sigView(t)
	r, ok := v.SignatureRect(7)
	if want := v.markRect(image.Point{}, 0, v.sigs.marks[0].Box); !ok || r != want {
		t.Errorf("SignatureRect(7) = %v, %v; want %v", r, ok, want)
	}
	if _, ok := v.SignatureRect(8); ok {
		t.Error("an invisible mark has a rectangle")
	}
}

func TestTheActiveSignatureIsLitWithAHalo(t *testing.T) {
	v, _ := sigView(t)
	c := paint.New(124, 300)
	ready(t, v, c, 0)
	r := v.markRect(image.Point{}, 0, v.sigs.marks[0].Box)
	inside := func() color.RGBA { return c.Img.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }
	halo := func() color.RGBA { return c.Img.RGBAAt(r.Min.X+r.Dx()/2, r.Max.Y+2) }
	v.Draw(c)
	restInside, restHalo := inside(), halo()
	// Lit, as while its details show, it is washed and glows round its edge
	// though the pointer is elsewhere.
	v.SetActiveSignature(7)
	v.Draw(c)
	if inside() == restInside || halo() == restHalo {
		t.Errorf("the lit mark: inside %v (was %v), halo %v (was %v)", inside(), restInside, halo(), restHalo)
	}
	// Unlit, it is at rest again; a new set of marks starts unlit.
	v.SetActiveSignature(-1)
	v.Draw(c)
	if inside() != restInside || halo() != restHalo {
		t.Error("the mark stayed lit")
	}
	v.SetActiveSignature(7)
	v.SetSignatures(v.sigs.marks)
	if v.sigs.active != -1 {
		t.Error("new marks start lit")
	}
}
