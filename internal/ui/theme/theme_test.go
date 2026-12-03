package theme

import (
	"image/color"
	"testing"
)

func TestPalettes(t *testing.T) {
	light, dark := Light(), Dark()
	if light.Accent != (color.NRGBA{0x4e, 0x8a, 0x0c, 255}) || dark.Accent != (color.NRGBA{0xb9, 0xf2, 0x6b, 255}) {
		t.Errorf("accents: light %v dark %v", light.Accent, dark.Accent)
	}
	for name, p := range map[string]Palette{"light": light, "dark": dark} {
		// The backdrop, the cards and the text are opaque.
		for field, c := range map[string]color.NRGBA{
			"Canvas": p.Canvas, "Glow": p.Glow, "Sheet": p.Sheet, "Text": p.Text, "Muted": p.Muted, "Faint": p.Faint,
			"Accent": p.Accent, "OnAccent": p.OnAccent, "OK": p.OK, "Bad": p.Bad, "Warn": p.Warn,
		} {
			if c.A != 255 {
				t.Errorf("%s %s = %v, want opaque", name, field, c)
			}
		}
		// The glass lets a little through, and the washes and lines more.
		for field, c := range map[string]color.NRGBA{
			"Glass": p.Glass, "Edge": p.Edge, "Border": p.Border, "Hover": p.Hover, "Active": p.Active,
			"Card": p.Card, "CardHover": p.CardHover, "Chip": p.Chip, "ChipHover": p.ChipHover, "Selection": p.Selection,
		} {
			if c.A == 0 || c.A == 255 {
				t.Errorf("%s %s = %v, want translucent", name, field, c)
			}
		}
		if p.Hover.A >= p.Active.A || p.Card.A >= p.CardHover.A || p.Chip.A >= p.ChipHover.A {
			t.Errorf("%s: a hovered or pressed wash is no stronger than at rest", name)
		}
	}
	// Light text is darker than its glass, and dark text lighter, when their
	// channels are summed; so is the accent's text on the accent.
	lum := func(c color.NRGBA) int { return int(c.R) + int(c.G) + int(c.B) }
	if lum(light.Text) >= lum(light.Sheet) || lum(dark.Text) <= lum(dark.Sheet) {
		t.Error("text does not contrast with the cards")
	}
	if lum(light.OnAccent) <= lum(light.Accent) || lum(dark.OnAccent) >= lum(dark.Accent) {
		t.Error("text on the accent does not contrast with it")
	}
	// The glow is brighter than the canvas in the light palette, and in the
	// dark one.
	if lum(light.Glow) <= lum(light.Canvas) || lum(dark.Glow) <= lum(dark.Canvas) {
		t.Error("the backdrop does not glow")
	}
}

func TestOfPicksThePalette(t *testing.T) {
	if Of(true) != Dark() || Of(false) != Light() || !Dark().Dark || Light().Dark {
		t.Error("Of or Dark is wrong")
	}
	if CloseHover.A != 255 {
		t.Error("CloseHover is translucent")
	}
}
