package ui

import (
	"testing"

	"github.com/egoist/mygo/ui/style"
)

func TestTmpSliderPress(t *testing.T) {
	sig := NewSignal(0.0)
	tst := NewTester(func(c *Context) {
		s := SliderBase(sig, 0, 1).Style(style.Grow(1), style.Height(24), style.Padding(0, 6, 0, 6)).Label("sl")
		s.Draw(func(p *Painter, r Rect) { p.Fill(r, style.Hex("#888888")) })
	}, 400, 300)
	tst.Frame()
	r, ok := tst.Find("sl")
	if !ok {
		t.Fatal("no slider")
	}
	t.Logf("rect=%v", r)
	tst.MoveTo(Point{X: r.X + r.W*0.4, Y: r.Y + r.H/2})
	tst.ClickAt(Point{X: r.X + r.W*0.4, Y: r.Y + r.H/2})
	tst.Frame()
	t.Logf("after press sig=%v", sig.Peek())
}
