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

// TestHoverRebuiltLeaves 钉住：每帧重建的视图里，悬停的元素被下一帧的
// 重建盖住/换掉（抽屉打开盖住按钮）时，指针不动也要收到 OnHover(false)。
// 原先 moveHover 会跳过已退休的旧节点，false 永远送不到 —— bili-fm 里按
// key 持久化的悬停信号卡在 true，点开抽屉再关掉，按钮的白底与上浮不消失。
func TestHoverRebuiltLeaves(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	tick := NewSignal(uint64(0))
	cover := NewSignal(false)
	var seen []bool
	view := func() {
		OnFrame(func(Frame) bool {
			tick.Update(func(v uint64) uint64 { return v + 1 })
			return true
		})
		Dynamic(func() {
			tick.Get()
			Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Width(60), style.Height(60)).
				Key("anon-named").
				OnHover(func(in bool) { seen = append(seen, in) })
			if cover.Get() {
				// 像抽屉遮罩：盖满窗口，指针下不再是按钮（遮罩自己也吃指针）。
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(200), style.Height(200), style.Background(style.Hex("#000000"))).
					Key("anon-cover").
					OnHover(func(bool) {})
			}
		})
	}
	tt := NewTester(view, 200, 200)
	tt.Frame()
	tt.MoveTo(Point{70, 70})
	tt.Advance(40 * time.Millisecond)
	if len(seen) == 0 || !seen[len(seen)-1] {
		t.Fatalf("指针进入元素后没有收到 OnHover(true)：%v", seen)
	}
	// 指针不动，遮罩盖上（抽屉打开）。
	cover.Set(true)
	tt.Advance(40 * time.Millisecond)
	if len(seen) == 0 || seen[len(seen)-1] {
		t.Errorf("元素被遮住后没有收到 OnHover(false)：%v", seen)
	}
	// 遮罩撤掉（抽屉关闭），指针还在：再收到 true。
	cover.Set(false)
	tt.Advance(40 * time.Millisecond)
	if !seen[len(seen)-1] {
		t.Errorf("遮罩撤掉后没有重新收到 OnHover(true)：%v", seen)
	}
}

// TestScrollbarDragInRebuiltView 钉住：每帧重建的视图里，鼠标拖动滚动条
// 的拇指要能一直拖下去。容器节点每帧换新，press 记的 nodeID 下一帧就退休
// 了；barDrag 按元素的 Key 找回重建出来的新容器，拖动才不会第一帧就断。
func TestScrollbarDragInRebuiltView(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	s := NewScrollState()
	tick := NewSignal(uint64(0))
	var sc Element
	view := func() {
		OnFrame(func(Frame) bool {
			tick.Update(func(v uint64) uint64 { return v + 1 })
			return true
		})
		Dynamic(func() {
			tick.Get()
			sc = ScrollView().TrackScroll(s).Key("scroll:test").KeepScrollbars(true).
				Style(style.Width(200), style.Height(200)).Children(func() {
				Box().Style(style.Width(200), style.Height(1200), style.NoShrink(true))
			})
		})
	}
	tt := NewTester(view, 200, 200)
	tt.Frame()
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if !g.vertical {
		t.Fatal("no vertical bar")
	}
	x, y := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.MoveTo(Point{x, y})
	tt.Press(Point{x, y}, 0)
	for i := 1; i <= 4; i++ {
		tt.MoveTo(Point{x, y + float32(i)*20})
		tt.Frame()
	}
	tt.Release(Point{x, y + 80})
	if s.Y() <= 0 {
		t.Errorf("dragging the thumb of a rebuilt scroll container scrolled nothing: y=%v", s.Y())
	}
}
