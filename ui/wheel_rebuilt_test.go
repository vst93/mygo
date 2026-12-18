package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The wheel in a view rebuilt every frame (#bili-fm): the container is
// made anew each build, so a glide adopts the one of the next build — which
// is not laid out when the glide looks at the frame's start, and has no
// size to scroll. It must wait for the pass after the layout, and it must
// find the container by its key, laid out, rather than by the pointer.

// rebuiltList is a list of rows in a view built every frame, bound to s,
// with key naming the element the view remakes.
func rebuiltList(s *ScrollState, key string) func() {
	items := make([]int, 60)
	for i := range items {
		items[i] = i
	}
	tick := NewSignal(uint64(0))
	return func() {
		OnFrame(func(Frame) bool {
			tick.Update(func(v uint64) uint64 { return v + 1 })
			return true
		})
		Dynamic(func() {
			tick.Get()
			l := List(items, func(i int) any { return i }, func(i int, _ ListRow) {
				Box().Style(style.Height(40)).Children(func() { Textf("row %d", i) })
			}).Style(style.Width(style.Fill)).TrackScroll(s)
			if key != "" {
				l.Key(key)
			}
		})
	}
}

// wheelBounces scrolls a list down some notches and back up, as a mouse
// wheel turns, and reports where it ended: it must go down and come back.
func wheelBounces(t *testing.T, tt *Tester, s *ScrollState, p Point) (down, up float32) {
	t.Helper()
	for range 6 {
		tt.Wheel(p, 0, 100, false, 0)
		tt.Advance(60 * time.Millisecond)
	}
	down = s.Y()
	if down <= 0 {
		t.Fatalf("the notches scrolled nothing: at %v", down)
	}
	for range 3 {
		tt.Wheel(p, 0, -100, false, 0)
		tt.Advance(60 * time.Millisecond)
	}
	return down, s.Y()
}

// A list remade every frame, with a key: the glide finds it laid out and
// turns back up.
func TestWheelKeyedListInRebuiltViewScrollsBothWays(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	s := NewScrollState()
	tt := NewTester(rebuiltList(s, "feed"), 400, 300)
	down, up := wheelBounces(t, tt, s, Point{200, 150})
	if up >= down {
		t.Errorf("the wheel turned down to %v and back up only to %v", down, up)
	}
}

// A list remade every frame without a key: what is under the pointer at the
// frame's start is not laid out either, so the glide waits for the pass
// after the layout rather than taking the window's own tree.
func TestWheelUnkeyedListInRebuiltViewScrollsBothWays(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	s := NewScrollState()
	tt := NewTester(rebuiltList(s, ""), 400, 300)
	down, up := wheelBounces(t, tt, s, Point{200, 150})
	if up >= down {
		t.Errorf("the wheel turned down to %v and back up only to %v", down, up)
	}
}

// A touchpad scrolls the rows at once (no glide): the travel up past the
// row at the top is left for the layout to measure, not clamped away.
func TestTouchpadScrollsListBackUp(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	s := NewScrollState()
	tt := NewTester(rebuiltList(s, "feed"), 400, 300)
	p := Point{200, 150}
	for range 4 {
		tt.Wheel(p, 0, 100, true, 0)
	}
	down := s.Y()
	if down <= 0 {
		t.Fatalf("the touchpad scrolled nothing: at %v", down)
	}
	for range 2 {
		tt.Wheel(p, 0, -100, true, 0)
	}
	if up := s.Y(); up >= down {
		t.Errorf("the touchpad scrolled down to %v and back up only to %v", down, up)
	}
}
