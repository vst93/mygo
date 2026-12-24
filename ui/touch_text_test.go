package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textTester is a text input holding "hello world", 300 wide.
func textTester(t *testing.T) (*Tester, *Signal[string]) {
	t.Helper()
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextInput(v).Label("Note").Style(style.Width(300))
		})
	}, 400, 200)
	return tt, v
}

// selected returns the selection of the focused input, in runes.
func selected(tt *Tester) (int, int) {
	in := tt.TextInputState()
	return in.Start, in.End
}

// TestTouchTextHandles: a finger held on a word chooses it, with the
// system's edit menu over it; a finger on a handle drags its end, with
// the magnifier, and the menu shows again as it lifts; keys typed take
// the menu away.
func TestTouchTextHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	// On "world", past the middle.
	at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	if a, b := selected(tt); a != 6 || b != 11 {
		t.Fatalf("held on world: selected %d to %d", a, b)
	}
	menu, _ := tt.EditMenu()
	if !slices.Contains(menu, "copy") || !slices.Contains(menu, "cut") {
		t.Fatalf("the edit menu shows %q", menu)
	}
	f := tt.e.touch.(*fingers)
	_, start, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles show")
	}
	// iOS's knob at the end of the selection, below its line.
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("the end's knob shows %v, not the accent %v", knob, accent)
	}
	// The end handle, dragged back to before "world"'s second letter.
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("a finger landing leaves the edit menu")
	}
	to := Point{float32(start.X) + (float32(end.X-start.X))/5 + 1, from.Y}
	tt.FingerMove(Point{(from.X + to.X) / 2, from.Y})
	tt.FingerMove(to)
	if a, b := selected(tt); a != 6 || b >= 11 || b <= 6 {
		t.Errorf("the end dragged: selected %d to %d", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	if menu, _ := tt.EditMenu(); menu == nil {
		t.Error("no edit menu as the finger lifts off the handle")
	}
	tt.Type("X")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("typing leaves the edit menu")
	}
}

// TestTouchTextTapCaret: a tap places the caret; another on it shows the
// edit menu, and one more takes it away. On Android, the caret has a
// handle for a while.
func TestTouchTextTapCaret(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	tap := func(p Point) {
		t.Helper()
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	p := Point{r.X + r.W - 10, r.Y + r.H/2}
	tap(p)
	if a, b := selected(tt); a != 11 || b != 11 {
		t.Fatalf("a tap at the end: %d to %d", a, b)
	}
	f := tt.e.touch.(*fingers)
	if menu, _ := tt.EditMenu(); menu != nil || !f.caretHandle() {
		t.Errorf("a first tap: menu %q, caret handle %v", menu, f.caretHandle())
	}
	tap(p)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "paste") && !slices.Contains(menu, "selectAll") {
		t.Errorf("a tap on the caret shows %q", menu)
	}
	tap(p)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("a tap with the menu showing leaves %q", menu)
	}
	tt.Advance(5 * time.Second)
	if f.caretHandle() {
		t.Error("the caret's handle stays")
	}
}

// TestTouchTextZoom: zoomed, the system's edit menu and magnifier show
// where the text is in the window, and the input method's client tells
// the window's places, as the window's DIPs are the zoom's times the
// content's.
func TestTouchTextZoom(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	type told struct {
		menu, magnifier, finger Point
		bounds                  Rect
		index                   int
	}
	at := func(z float32) told {
		t.Helper()
		tt, _ := textTester(t)
		tt.SetZoom(z)
		r := box(t, tt, "Note") // in the window's DIPs
		win := func(p Point) Point { return Point{p.X * z, p.Y * z} }
		// Held on "world".
		p := Point{r.X + r.W*0.75 - 100*z, r.Y + r.H/2}
		tt.FingerDown(p)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(p)
		tt.Frame()
		if a, b := selected(tt); a != 6 || b != 11 {
			t.Fatalf("zoomed %v, held on world: selected %d to %d", z, a, b)
		}
		var w told
		_, w.menu = tt.EditMenu()
		c := tt.TextInputState().Client
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 6})
		if !ok {
			t.Fatalf("zoomed %v: no bounds", z)
		}
		w.bounds = Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
		w.index, _ = c.IndexForPoint(b.X+1, b.Y+b.H/2)
		f := tt.e.touch.(*fingers)
		_, _, end, _, _ := f.handles()
		from := win(Point{float32(end.X), float32(end.Y + end.H)})
		tt.FingerDown(from)
		w.finger = Point{from.X - 10*z, from.Y}
		tt.FingerMove(Point{from.X - 5*z, from.Y})
		tt.FingerMove(w.finger)
		w.magnifier, _ = tt.Magnifier()
		tt.FingerUp(w.finger)
		return w
	}
	a, b := at(1), at(2)
	if a.menu == (Point{}) || b.menu != (Point{2 * a.menu.X, 2 * a.menu.Y}) {
		t.Errorf("edit menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.magnifier != a.finger || b.magnifier != b.finger {
		t.Errorf("magnifier at %v under the finger at %v, %v under %v unzoomed", b.magnifier, b.finger, a.magnifier, a.finger)
	}
	if b.bounds != (Rect{2 * a.bounds.X, 2 * a.bounds.Y, 2 * a.bounds.W, 2 * a.bounds.H}) {
		t.Errorf("the client's bounds %v zoomed 2 times, %v unzoomed", b.bounds, a.bounds)
	}
	if a.index != 6 || b.index != 6 {
		t.Errorf("the client's index at the bounds: %d zoomed, %d unzoomed", b.index, a.index)
	}
}

// TestTouchPansSelectableText: a finger dragging over a text that can be
// selected, alone or in a Selectable container, pans what scrolls around
// it rather than selecting, also once it rested past the press delay, as
// before 1.0 (#3450); what the app gave OnPointer still follows it.
func TestTouchPansSelectableText(t *testing.T) {
	long := strings.Repeat("A line of text to drag a finger over. ", 200)
	cases := []struct {
		name  string
		body  func()
		still bool
	}{
		{"text", func() { Text(long).Selectable() }, false},
		{"column", func() { Column().Children(func() { Text(long) }).Selectable() }, false},
		{"rich text", func() {
			RichText(func() { Text(long); Link("a link", "https://example.com") }).Selectable()
		}, false},
		{"rich text in a column", func() {
			Column().Children(func() { RichText(func() { Text(long) }) }).Selectable()
		}, false},
		{"OnPointer", func() { Text(long).Selectable().OnPointer(func(PointerEvent) {}) }, true},
	}
	for _, c := range cases {
		for _, rest := range []time.Duration{0, 150 * time.Millisecond} {
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(c.body)
			}, 390, 760)
			tt.Frame()
			tt.FingerDown(Point{200, 500})
			tt.Advance(rest)
			for i := 1; i <= 20; i++ {
				tt.FingerMove(Point{200, 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(Point{200, 200})
			tt.Advance(16 * time.Millisecond)
			y, _ := scrollOf(tt, sv)
			if c.still && y != 0 {
				t.Errorf("%s, rested %v: scrolled %v, not following the finger", c.name, rest, y)
			} else if !c.still && y < 250 {
				t.Errorf("%s, rested %v: scrolled %v", c.name, rest, y)
			}
			tt.Close()
		}
	}
}

// TestTouchHoldSelectsWord: a finger held on a text that can be selected
// chooses the word under it, with the system's edit menu, as before 1.0.
func TestTouchHoldSelectsWord(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, name := range []string{"text", "column"} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				if name == "text" {
					Text("alpha beta gamma").Selectable()
				} else {
					Column().Children(func() { Text("alpha beta gamma") }).Selectable()
				}
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 390, 760)
		tt.Frame()
		r := box(t, tt, "alpha beta gamma")
		at := Point{r.X + r.W/2, r.Y + r.H/2} // on "beta"
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("%s: the edit menu shows %q", name, menu)
		}
		if !tt.Command("copy") || tt.Clipboard() != "beta" {
			t.Errorf("%s: held on beta, copied %q", name, tt.Clipboard())
		}
		tt.Close()
	}
}

type readOnlyTouchClient struct {
	primitiveClient
	readOnly bool
}

func (c *readOnlyTouchClient) NoInputMethod() bool { return false }
func (c *readOnlyTouchClient) ReadOnly() bool      { return c.readOnly }
func (c *readOnlyTouchClient) SetTextSelection(r TextInputRange) {
	c.selection = TextInputSelection{Range: r}
}
func (c *readOnlyTouchClient) Command(name string, run bool) bool {
	a, b := c.selection.Range.Start, c.selection.Range.End
	switch name {
	case "copy":
		return a != b
	case "selectAll":
		if run {
			c.selection = TextInputSelection{Range: TextInputRange{Start: 0, End: UTF16Len(c.text)}}
		}
		return len(c.text) > 0
	}
	return false
}

// TestTouchReadOnlyTextInputClientHandles: a read-only TextInputClient
// shows draggable selection handles for a selection while keeping input
// methods off and disallowing edits; a plain caret gets no handle.
func TestTouchReadOnlyTextInputClientHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	c := &readOnlyTouchClient{
		text:      "alpha beta gamma",
		selection: TextInputSelection{Range: TextInputRange{Start: 0, End: 5}},
		readOnly:  true,
	}
	tt := NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Label("ro").TextInputClient(c).OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerPress && ev.Clicks == 2 {
				c.selection = TextInputSelection{Range: TextInputRange{Start: 0, End: 5}}
			}
		})
	}, 300, 120)
	tt.Frame()
	r := box(t, tt, "ro")
	p := Point{r.X + 10, r.Y + 12}
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Frame()
	if active, _ := tt.TextInputActive(); active {
		t.Fatal("a read-only TextInputClient activated input methods")
	}
	if tt.TextInputState().Client != nil {
		t.Fatal("a read-only TextInputClient exposed a platform IME client")
	}
	f := tt.e.touch.(*fingers)
	_, start, end, sel, ok := f.handles()
	if !ok || sel.Start != 0 || sel.End != 5 {
		t.Fatalf("read-only client handles: ok=%v sel=%v", ok, sel)
	}
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("read-only client end knob shows %v, want accent %v", knob, accent)
	}
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on end handle, finger holds %d", f.tx.held)
	}
	to := Point{from.X + 40, from.Y}
	tt.FingerMove(to)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while dragging read-only client handle")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") || slices.Contains(menu, "cut") {
		t.Errorf("read-only edit menu shows %q", menu)
	}
	if c.selection.Range.End <= 5 {
		t.Errorf("dragging end handle left selection at %v", c.selection.Range)
	}
	tt.Type("NOPE")
	if c.text != "alpha beta gamma" {
		t.Errorf("read-only client was edited to %q", c.text)
	}
	_ = start

	// Android: a tap leaving a plain caret on a read-only client shows no caret handle.
	withOverscroll(t, overscrollStretch)
	c.selection = TextInputSelection{Range: TextInputRange{Start: 2, End: 2}}
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Advance(16 * time.Millisecond)
	if _, _, _, _, ok := f.handles(); ok {
		t.Error("read-only client caret showed a handle")
	}
}

// TestTouchStandaloneTextHoldDragAndHandles: standalone Text.Selectable()
// extends selection when held and dragged without lifting, shows draggable
// handles at its ends, hides them for mouse selections, and keeps the
// selection on FingerCancel.
func TestTouchStandaloneTextHoldDragAndHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const line = "alpha beta gamma delta"
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Text(line).Selectable()
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 390, 200)
	tt.Frame()
	p := textAt(t, tt, line, 1)   // "alpha"
	to := textAt(t, tt, line, 12) // "gamma"
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(to)
	tt.Advance(16 * time.Millisecond)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while hold-dragging standalone Text.Selectable()")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("magnifier remained after lift")
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("hold-dragging scrolled to %v", y)
	}
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("edit menu after hold-drag shows %q", menu)
	}
	if got := copied(tt); got != "alpha beta gamma" {
		t.Fatalf("hold-drag selected %q, want %q", got, "alpha beta gamma")
	}

	// Drag the end handle to "delta" and the start handle to "beta".
	f := tt.e.touch.(*fingers)
	endPos := textAt(t, tt, line, len("alpha beta gamma"))
	endHandle := Point{endPos.X, endPos.Y + 6}
	tt.FingerDown(endHandle)
	if f.tx.held != handleEnd {
		t.Fatalf("on standalone text end handle, finger holds %d", f.tx.held)
	}
	dragTo := textAt(t, tt, line, len(line))
	dragTo = Point{dragTo.X + 20, dragTo.Y + 12}
	tt.FingerMove(dragTo)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while dragging standalone text handle")
	}
	tt.FingerUp(dragTo)
	tt.Frame()
	if got := copied(tt); got != line {
		t.Fatalf("end handle drag selected %q, want %q", got, line)
	}

	startPos := textAt(t, tt, line, 0)
	startHandle := Point{startPos.X, startPos.Y - 6}
	tt.FingerDown(startHandle)
	if f.tx.held != handleStart {
		t.Fatalf("on standalone text start handle, finger holds %d", f.tx.held)
	}
	dragStart := textAt(t, tt, line, len("alpha "))
	dragStart.Y += 12
	tt.FingerMove(dragStart)
	tt.FingerUp(dragStart)
	tt.Frame()
	if got := copied(tt); got != "beta gamma delta" {
		t.Fatalf("start handle drag selected %q, want %q", got, "beta gamma delta")
	}

	// Dragging start past end stops one grapheme short of end.
	startPos = textAt(t, tt, line, len("alpha "))
	tt.FingerDown(Point{startPos.X, startPos.Y - 6})
	if f.tx.held != handleStart {
		t.Fatalf("re-grabbing start handle: finger holds %d", f.tx.held)
	}
	tt.FingerMove(Point{dragTo.X + 30, dragTo.Y})
	tt.FingerUp(Point{dragTo.X + 30, dragTo.Y})
	if got := copied(tt); got != "a" {
		t.Errorf("start dragged past end selected %q, want %q", got, "a")
	}

	// Mouse selection has no touch handles.
	selectBetween(t, tt, line, 0, line, 5)
	if got := copied(tt); got != "alpha" {
		t.Fatalf("mouse selected %q", got)
	}
	endPos = textAt(t, tt, line, 5)
	if h := f.handleAt(endPos.X, endPos.Y+6); h != handleNone {
		t.Errorf("mouse selection exposed handle %d", h)
	}

	// FingerCancel during hold-drag preserves the selection and hides the magnifier.
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(to)
	tt.FingerCancel()
	if _, ok := tt.Magnifier(); ok {
		t.Error("magnifier remained after FingerCancel")
	}
	if got := copied(tt); got != "alpha beta gamma" {
		t.Errorf("after FingerCancel copied %q, want %q", got, "alpha beta gamma")
	}
}

// TestTouchHoldDragTextInput: long-pressing and dragging without lifting on
// a TextInput or TextArea extends the selection by word with the magnifier.
func TestTouchHoldDragTextInput(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, readOnly := range []bool{false, true} {
		v := NewSignal("alpha beta gamma delta")
		tt := NewTester(func() {
			TextArea(v).ReadOnly(readOnly).Label("Area").Style(style.Width(300), style.Height(100))
		}, 340, 140)
		tt.Frame()
		r := box(t, tt, "Area")
		from := Point{r.X + 16, r.Y + 14} // "alpha"
		to := Point{r.X + 120, r.Y + 14}  // "gamma"
		tt.FingerDown(from)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(to)
		if _, ok := tt.Magnifier(); !ok {
			t.Errorf("readOnly=%v: no magnifier while hold-dragging TextArea", readOnly)
		}
		tt.FingerUp(to)
		tt.Frame()
		if _, ok := tt.Magnifier(); ok {
			t.Errorf("readOnly=%v: magnifier stayed after lift", readOnly)
		}
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("readOnly=%v: edit menu shows %q", readOnly, menu)
		}
		got := copied(tt)
		if got == "alpha" || !strings.HasPrefix(got, "alpha ") {
			t.Errorf("readOnly=%v: hold-drag copied %q, want extended word selection", readOnly, got)
		}
		tt.Close()
	}
}

// TestTouchStandaloneTextClippedEnd: when one end of a standalone
// Text.Selectable() selection is scrolled or clipped out of view, only the
// visible end's handle shows and the edit menu anchors at the visible end.
func TestTouchStandaloneTextClippedEnd(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const long = "alpha beta gamma delta epsilon zeta"
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Overflow(style.Clip)).Children(func() {
			Text(long).Selectable().Style(style.NoWrap(true))
		})
	}, 300, 100)
	tt.Frame()
	p := textAt(t, tt, long, 1)
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Key(Cmd, KeyA)
	f := tt.e.touch.(*fingers)
	s, ok := f.ends()
	if !ok || !s.startShows || s.endShows || s.end.X <= 100 {
		t.Fatalf("clipped standalone text ends: ok=%v %+v", ok, s)
	}
	f.showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at != (Point{float32(s.start.X), float32(s.start.Y)}) {
		t.Errorf("edit menu shows %q at %v, want at visible start (%v, %v)", menu, at, s.start.X, s.start.Y)
	}
}
