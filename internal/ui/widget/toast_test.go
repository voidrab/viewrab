package widget

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"viewrab/internal/ui/paint"
)

func TestToast(t *testing.T) {
	tt := NewToast(palette, newFaces(t).Text)
	dock := image.Rect(400, 600, 600, 656)
	if !tt.Rect(dock, 1000).Empty() {
		t.Error("a toast with no message")
	}
	tt.Message, tt.Kind = "report.pdf: 3 issues", MessageBad
	r := tt.Rect(dock, 1000)
	if r.Max.Y != dock.Min.Y-toastGap || abs(r.Min.X+r.Max.X-dock.Min.X-dock.Max.X) > 1 {
		t.Errorf("toast at %v above %v", r, dock)
	}
	c := paint.New(1000, 700)
	tt.Draw(c, dock, 1000)
	if inkIn(c, r, palette.Bad).Empty() || inkIn(c, r, palette.Text).Empty() {
		t.Error("the toast has no dot in its kind's colour, or no text")
	}
	// A long message stays inside the window.
	tt.Message = strings.Repeat("long ", 100)
	if r := tt.Rect(dock, 1000); r.Min.X < hudMargin || r.Max.X > 1000-hudMargin {
		t.Errorf("a long toast at %v", r)
	}
	for k, want := range map[MessageKind]color.NRGBA{MessageInfo: palette.Accent, MessageOK: palette.OK, MessageWarn: palette.Warn} {
		if tt.colour(k) != want {
			t.Errorf("kind %d has colour %v", k, tt.colour(k))
		}
	}
}
