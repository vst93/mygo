package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// A long draft in a bounded TextArea scrolls with a finger drag instead of
// only moving the caret or selecting text, and a short one still selects.
func TestTextAreaFingerDragScrollsLongDraft(t *testing.T) {
	draft := NewSignal(strings.Repeat("a line of the draft\n", 40))
	var lines Reader[TextLines]
	tt := NewTester(func() {
		area := TextArea(draft).Lines(1, 6)
		area.Label("Draft").Style(style.Width(300), style.Height(120))
		lines = area.TrackLines()
	}, 360, 240)
	tt.Frame()
	before := lines.Get().ScrollY
	tt.FingerDown(Point{X: 150, Y: 90})
	tt.FingerMove(Point{X: 150, Y: 40})
	tt.Frame()
	tt.FingerMove(Point{X: 150, Y: 10})
	tt.Frame()
	tt.FingerUp(Point{X: 150, Y: 10})
	tt.Frame()
	if got := lines.Get().ScrollY; got <= before {
		t.Fatalf("finger drag did not scroll the draft: before=%v after=%v", before, got)
	}
	// The drag selected nothing: the draft is intact.
	if draft.Peek() != strings.Repeat("a line of the draft\n", 40) {
		t.Fatal("drag changed the draft text")
	}
}

// NoOverscroll keeps a list from bouncing or stretching past its ends.
func TestNoOverscrollListStaysPut(t *testing.T) {
	var items []int
	for i := 0; i < 30; i++ {
		items = append(items, i)
	}
	tt := NewTester(func() {
		list := List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			Text("row")
		}).RowHeight(30)
		list.Element = list.Element.NoOverscroll()
		list.Style(style.Width(200), style.Height(200))
	}, 240, 240)
	tt.Frame()
	tt.FingerDown(Point{X: 100, Y: 60})
	tt.FingerMove(Point{X: 100, Y: 180})
	tt.Frame()
	tt.FingerMove(Point{X: 100, Y: 230})
	tt.Frame()
	tt.FingerUp(Point{X: 100, Y: 230})
	tt.Frame()
	if tt.Animating() {
		t.Fatal("a NoOverscroll list kept animating a bounce")
	}
}
