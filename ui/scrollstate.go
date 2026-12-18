package ui

import (
	"math"

	"github.com/egoist/mygo/internal/reactive"
)

// ScrollState is where a scroll container shows its content, kept by the
// app (TrackScroll): its reads are reactive, so that a binding or an
// effect reading Y follows the user scrolling, and the app scrolls it
// with ScrollTo. A state outlives the container: bound to another, as a
// page shown again, it scrolls it to where the last one was.
//
//	feed := ui.NewScrollState()
//	ui.ScrollView().TrackScroll(feed).Children(posts)
//	ui.Show(func() bool { return feed.Y() > 200 }, backToTop)
type ScrollState struct {
	// boundAt is the frame the container was last bound in: a state bound
	// to a container made this frame, as an immediate-mode view makes one
	// every frame, is not written from it before it is told where the
	// state is (#bili-fm).
	boundAt int
	rebound bool
	// firstRow, lastRow are the rows a bound virtual list showed in its
	// last layout, written with the place, for a view rebuilt since.
	firstRow, lastRow int
	// anchorKey is the key of the row at the top of a bound virtual list,
	// kept across a view rebuilt, as an immediate-mode one is every frame.
	anchorKey any
	place     *reactive.Signal[scrollPlace]
	scrolling *reactive.Signal[bool]
	// target is where the last ScrollTo goes, while it waits for the
	// container's layout or glides there (Target).
	target *reactive.Signal[scrollTarget]
	// el is the container it is bound to, if any.
	el Element
	// want is a ScrollTo for the container's next layout, as a says.
	want   bool
	wantAt [2]float32
	wantA  []Animation
	// row is the row of a virtual list at the top of its view, and
	// how far into it, as the last frame showed it: bound to a list
	// again, the state shows that row there (wantRow), as the offset
	// alone, estimated over rows not measured, would not.
	row     rowPlace
	wantRow bool
}

// rowPlace is where a virtual list shows its rows: row i at the top of
// its view, off DIPs into it.
type rowPlace struct {
	i   int
	off float64
	ok  bool
}

// rowPlacer is a virtual list, which tells and takes where it shows its
// rows by row (rowPlace).
type rowPlacer interface {
	rowPlace() (i int, off float64)
	setRowPlace(i int, off float64)
}

// scrollPlace is where a container scrolls, as ScrollState reads it.
type scrollPlace struct{ x, y, maxX, maxY float32 }

// scrollTarget is where a ScrollTo on its way goes, as Target reads it.
type scrollTarget struct {
	x, y float32
	on   bool
}

// NewScrollState returns the state of a container scrolled to its start.
func NewScrollState() *ScrollState {
	return &ScrollState{
		place:     reactive.NewSignal(scrollPlace{}),
		scrolling: reactive.NewSignal(false),
		// ScrollTo may be called as a view builds, as it was before it
		// kept its target.
		target: reactive.NewSignal(scrollTarget{}).OwnedWrite(),
	}
}

// VisibleRows are the rows a bound virtual list showed in its last
// layout: 0, -1 before it laid out.
func (s *ScrollState) VisibleRows() (first, last int) {
	return s.firstRow, s.lastRow
}

// X and Y return how far the content is scrolled from its start, in
// DIPs, as the last frame showed it: right to left (Direction), X is how
// far it is scrolled right from its start at the right. A List's Y is as
// far down as the heights of its rows known put its view.
func (s *ScrollState) X() float32 { return s.place.Get().x }

// Y returns how far the content is scrolled down from its top.
func (s *ScrollState) Y() float32 { return s.place.Get().y }

// MaxX and MaxY return as far as X and Y go, as the content was laid
// out: Y is MaxY at the end.
func (s *ScrollState) MaxX() float32 { return s.place.Get().maxX }

// MaxY returns as far as Y goes.
func (s *ScrollState) MaxY() float32 { return s.place.Get().maxY }

// Scrolling reports whether a ScrollTo with an Animation is on its way.
func (s *ScrollState) Scrolling() bool { return s.scrolling.Get() }

// Target returns where the last ScrollTo goes, as it asked, while it is
// on its way: while it waits for the container to lay out, as on a page
// not shown, or for a state not bound yet, and while it glides there.
// ok is false once the container is there, as X and Y read: where it
// asked, or as near as the content let it go. An app that keeps where
// each view was, as a history does, saves the target of one on its way
// rather than the place it leaves.
//
//	x, y, ok := s.Target()
//	if !ok {
//		x, y = s.X(), s.Y()
//	}
func (s *ScrollState) Target() (x, y float32, ok bool) {
	t := s.target.Get()
	return t.x, t.y, t.on
}

// ScrollTo scrolls the container to (x, y) from its start, as X and Y
// read, once it is laid out: at once, or, given an Animation, smoothly,
// as Element.ScrollTo does. math.MaxFloat32 is the end. A state not
// bound yet scrolls the container TrackScroll binds it to.
//
//	log.ScrollTo(0, math.MaxFloat32, ui.Smooth) // to the latest line
func (s *ScrollState) ScrollTo(x, y float32, a ...Animation) {
	if s == nil {
		// A zero state, as a struct made without NewScrollState: it holds
		// no container, so there is nothing to scroll.
		return
	}
	if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) {
		panic("ui: ScrollTo to NaN")
	}
	s.want, s.wantAt, s.wantA, s.wantRow = true, [2]float32{x, y}, a, false
	s.target.Set(scrollTarget{x, y, true})
	if rebuildCompat && s.place != nil {
		// A view rebuilt every frame reads X and Y as it set them, before
		// the container it binds them to is laid out: an immediate view's
		// ScrollTo wrote where it scrolled at once.
		p := s.place.Peek()
		p.x, p.y = x, y
		s.place.Set(p)
	}
	if s.el.c != nil {
		if id := s.el.node(); id != 0 {
			s.el.c.e.mark(id, dirtyPaint)
		}
	}
}

// ScrollToRow shows row i at the top of the list TrackScroll binds it to,
// as the rows' heights known put it: for a view rebuilt every frame, whose
// list is made anew each frame (ScrollTo on the list made then is lost
// with it).
func (s *ScrollState) ScrollToRow(i int) {
	s.row = rowPlace{i: max(i, 0), ok: true}
	s.want, s.wantAt, s.wantA, s.wantRow = true, [2]float32{}, nil, true
}

// TrackScroll keeps where the element, a scroll container (ScrollView, a
// List, a GridView), shows its content in s: s reads where the user
// scrolled it, and its ScrollTo scrolls it. Bound to a state already
// scrolled, the container starts where the state is, as a page shown
// again does where it was left.
func (el Element) TrackScroll(s *ScrollState) Element {
	id := el.node()
	if id == 0 || s == nil {
		return el
	}
	e := el.c.e
	// The container is bound anew, another element than the state last
	// knew: it is not written from it before the container knows where the
	// state is. A view rebuilt every frame binds the same element again
	// and again (its id kept), and what it writes is where it is.
	if rebuildCompat && s.el.node() != id {
		s.rebound = true
	}
	s.el = el
	if !s.want {
		if p := s.place.Peek(); p.x != 0 || p.y != 0 {
			s.want, s.wantAt, s.wantA = true, [2]float32{p.x, p.y}, nil
			s.wantRow = s.row.ok
		} else if s.row.ok {
			// A list bound again, as an immediate-mode view binds one every
			// frame: it starts at the row the state shows, unless the view
			// scrolled it itself in this build.
			if lw, ok := e.x(id).virt.(interface{ hasWant() bool }); ok && lw.hasWant() {
				t, _ := e.tracks.(*scrollTracks)
				if t == nil {
					t = &scrollTracks{e: e}
					e.tracks = t
				}
				t.states = append(t.states, s)
				e.mark(id, dirtyPaint)
				return el
			}
			s.want, s.wantAt, s.wantA = true, [2]float32{}, nil
			s.wantRow = true
		}
	}
	t, _ := e.tracks.(*scrollTracks)
	if t == nil {
		t = &scrollTracks{e: e}
		e.tracks = t
	}
	t.states = append(t.states, s)
	e.mark(id, dirtyPaint)
	return el
}

// scrollSyncer is what the frame calls of the ScrollStates bound in a
// window, nil until TrackScroll.
type scrollSyncer interface {
	sync(presented bool)
	cancelAnimation(id nodeID)
}

// scrollTracks are the ScrollStates bound to containers of a window.
type scrollTracks struct {
	e      *engine
	states []*ScrollState
}

// cancelAnimation leaves instant requests and restored positions alone.
func (t *scrollTracks) cancelAnimation(id nodeID) {
	for _, s := range t.states {
		if s.want && len(s.wantA) != 0 && s.el.node() == id && s.el.c.e == t.e {
			s.want, s.wantA = false, nil
		}
	}
}

// sync scrolls the containers of the states bound in this window as
// their ScrollTo asked, once laid out, and writes where they are into
// the states once the frame is presented.
func (t *scrollTracks) sync(presented bool) {
	e := t.e
	kept := t.states[:0]
	for _, s := range t.states {
		id := s.el.node()
		if id == 0 || s.el.c.e != e {
			if id == 0 && s.el.c != nil && s.el.c.e == e {
				// Its container went: the state, which may outlive the
				// window, holds it no more (#3373).
				s.el = Element{}
			}
			continue
		}
		dup := false
		for _, k := range kept {
			dup = dup || k == s
		}
		if !dup {
			kept = append(kept, s)
		}
		if presented {
			// Where the container is, as this frame laid it out: a view
			// rebuilt every frame makes its containers anew, and the state
			// follows the one of this frame (its own, bound this build).
			s.rebound = false
			s.write(e, id)
		} else if s.want {
			s.apply(e, id)
		}
	}
	clear(t.states[len(kept):])
	t.states = kept
}

// wrote writes where container id is into the states bound to it, as soon
// as it scrolls (between frames), so that a container rebuilt before the
// frame is presented does not take the state back to its start.
func (t *scrollTracks) wrote(id nodeID) { t.wroteKey(id, nil) }

// wroteKey is wrote for a container the view remade: key names the element
// the state is bound to now, as the glide kept it.
func (t *scrollTracks) wroteKey(id nodeID, key any) {
	matched := false
	for _, s := range t.states {
		if s.el.node() == id {
			s.write(t.e, id)
			matched = true
		}
	}
	if matched || !rebuildCompat {
		return
	}
	// The container was remade by a view rebuilt every frame: the state is
	// bound to the new element, and takes where the one it was made from
	// is, by the key they share.
	if key == nil {
		key = t.e.nodeKey(id)
	}
	if key != nil {
		for _, s := range t.states {
			if n := s.el.node(); n != 0 && t.e.keysEqual(key, t.e.nodeKey(n)) {
				s.write(t.e, id)
			}
		}
	}
}

// unbind lets go of the containers of the window's states, as it closes:
// a state kept beyond the window holds it no more, and keeps where it
// was, for the next container it is bound to (#3373).
func (t *scrollTracks) unbind() {
	for _, s := range t.states {
		if s.el.c != nil && s.el.c.e == t.e {
			s.el = Element{}
		}
	}
	t.states = nil
}

// limits returns how far id scrolls, its offset and how far it goes,
// physical, and whether it scrolls sideways from the right.
func (e *engine) scrollLimits(id nodeID) (x, y, maxX, maxY float32, rtl bool) {
	xe := e.x(id)
	if v := virtualList(xe); v != nil {
		off, total, view := v.bar()
		return 0, float32(off), 0, float32(max(total-view, 0)), false
	}
	n := e.n(id)
	return xe.scrollX, xe.scrollY, max(xe.contentW-n.w, 0), max(xe.contentH-n.h, 0), xe.scrollRTL
}

// apply scrolls the container as ScrollTo asked.
func (s *ScrollState) apply(e *engine, id nodeID) {
	if rp, ok := e.x(id).virt.(rowPlacer); ok && s.wantRow && virtualList(e.x(id)) != nil {
		s.want, s.wantA, s.wantRow = false, nil, false
		if lw, ok := e.x(id).virt.(interface{ hasWant() bool }); ok && lw.hasWant() {
			// The view scrolled the list itself this build (ScrollTo): its
			// row lands where it asked, not where the state remembers.
			return
		}
		// A list shown again, or one whose items changed since it wrote:
		// the row it showed at the top, by its key where the list has it,
		// where it was.
		rp.setRowPlace(s.row.i, s.row.off)
		e.layout()
		return
	}
	_, _, maxX, maxY, rtl := e.scrollLimits(id)
	x, y := max(0, min(s.wantAt[0], maxX)), max(0, min(s.wantAt[1], maxY))
	if rtl {
		x = maxX - x
	}
	a := s.wantA
	s.want, s.wantA = false, nil
	e.scrollToAt(id, x, y, a)
	if virtualList(e.x(id)) != nil && len(a) == 0 {
		// Its rows are placed anew where it scrolled to.
		e.layout()
	}
}

// write sets the state to where the container is.
func (s *ScrollState) write(e *engine, id nodeID) {
	x, y, maxX, maxY, rtl := e.scrollLimits(id)
	if rtl {
		x = maxX - x
	}
	if rp, ok := e.ext[id].virt.(rowPlacer); ok {
		s.row.i, s.row.off = rp.rowPlace()
		s.row.ok = true
		if vr, ok := e.ext[id].virt.(interface{ visibleRows() (int, int) }); ok {
			s.firstRow, s.lastRow = vr.visibleRows()
		}
		if ak, ok := e.ext[id].virt.(interface{ anchorKeyRows() any }); ok {
			s.anchorKey = ak.anchorKeyRows()
		}
	} else {
		s.row = rowPlace{}
		s.firstRow, s.lastRow = 0, 0
		s.anchorKey = nil
	}
	m := e.ext[id].motion
	moving := e.n(id).flags&flagMoving != 0 && m != nil && m.tracks[propScroll] != nil
	reactive.Batch(func() {
		s.place.Set(scrollPlace{x, y, maxX, maxY})
		s.scrolling.Set(moving)
		if !s.want && !moving {
			// There, in the frame that shows it.
			s.target.Set(scrollTarget{})
		}
	})
}
