package ui

import "time"

// wheelDuration is how long a notch of a mouse wheel scrolls: along a
// short ease out, as browsers scroll them, rather than the whole notch at
// once.
const wheelDuration = 150 * time.Millisecond

// wheelGlide is the notches of a wheel on their way through a scroll
// container: it scrolls dx, dy in all from start, along an ease out, to
// the offset toX, toY, and left the offset at lastX, lastY in the last
// frame. What moves the content meanwhile, as a list measuring its rows,
// moves where it goes by as much, so that it does not throw it off; it
// lands on toX, toY exactly, whatever the frames it took.
type wheelGlide struct {
	id           nodeID
	gen          uint32
	key          any
	start        time.Time
	dx, dy       float32
	toX, toY     float32
	lastX, lastY float32
	// misses counts the frames the container was not found at the
	// frame's start, as a view rebuilt every frame has not built it yet;
	// the pass after the build finds it.
	misses int
}

// wheeler is a virtual list (List, GridView), which scrolls its rows by
// its own offsets rather than the node's: the notches of a wheel glide
// through them.
type wheeler interface {
	// notch returns how far a notch of dx, dy scrolls the rows, 0, 0
	// where they cannot move; wheelAt returns where they are scrolled,
	// wheelEnd how far down they go, and wheelBy scrolls them, reporting
	// whether they moved.
	notch(dx, dy float32) (float32, float32)
	wheelAt() (x, y float32)
	wheelEnd() float32
	wheelBy(dx, dy float32) bool
}

// wheelAt returns where container id is scrolled, as its notches move it.
func (e *engine) wheelAt(id nodeID) (float32, float32) {
	x := e.x(id)
	if w, ok := x.virt.(wheeler); ok {
		return w.wheelAt()
	}
	return x.scrollX, x.scrollY
}

// wheelIn returns the offset x, y within where container id scrolls, so
// that notches past an end glide into it rather than stop dead there at
// full speed. A list's rows go sideways as far as they are asked.
func (e *engine) wheelIn(id nodeID, x, y float32) (float32, float32) {
	ex := e.x(id)
	if w, ok := ex.virt.(wheeler); ok {
		return x, max(min(y, w.wheelEnd()), 0)
	}
	n := e.n(id)
	return max(min(x, ex.contentW-n.w), 0), max(min(y, ex.contentH-n.h), 0)
}

// wheelScroll scrolls container id by a notch of dx, dy smoothly, on top
// of what notches on their way there have left to go.
func (e *engine) wheelScroll(id nodeID, dx, dy float32) {
	// It takes over from a scroll on its way (ScrollTo, ScrollIntoView),
	// as the content scrolled by the wheel at once does (scrollBy).
	e.stopScroll(id)
	now := e.clock()
	for i := range e.wheels {
		g := &e.wheels[i]
		if g.id != id || g.gen != e.n(id).gen {
			continue
		}
		// The notch goes on from where the ease is by now, not from
		// where the last frame left the content: a fast wheel's notches
		// come just before each frame, and starting each over from
		// there would leave every frame almost nothing to move. Reversed,
		// it turns at once, from where the content is.
		ax, ay := e.wheelAt(id)
		g.shifted(ax, ay)
		rest := 1 - g.eased(now)
		fx, fy := g.toX-g.dx*rest, g.toY-g.dy*rest
		if (g.toX-fx)*dx < 0 || (g.toX-ax)*dx < 0 {
			fx, g.toX = ax, ax
		}
		if (g.toY-fy)*dy < 0 || (g.toY-ay)*dy < 0 {
			fy, g.toY = ay, ay
		}
		g.start = now
		g.toX, g.toY = e.wheelIn(id, g.toX+dx, g.toY+dy)
		g.dx, g.dy = g.toX-fx, g.toY-fy
		e.wake()
		return
	}
	e.wheels = append(e.wheels, e.newWheelGlide(id, now, dx, dy))
	e.wake()
}

// wheelTurning returns the parts of dx, dy that go against notches on
// their way through container id: turned back before they moved it, the
// wheel can scroll it that way though it is still at the end.
func (e *engine) wheelTurning(id nodeID, dx, dy float32) (tx, ty float32) {
	for _, g := range e.wheels {
		if g.id != id || g.gen != e.n(id).gen {
			continue
		}
		if (g.toX-g.lastX)*dx < 0 {
			tx = dx
		}
		if (g.toY-g.lastY)*dy < 0 {
			ty = dy
		}
		return tx, ty
	}
	return 0, 0
}

// newWheelGlide starts a glide of container id by dx, dy from where it
// is scrolled.
func (e *engine) newWheelGlide(id nodeID, now time.Time, dx, dy float32) wheelGlide {
	x, y := e.wheelAt(id)
	toX, toY := e.wheelIn(id, x+dx, y+dy)
	return wheelGlide{id: id, gen: e.n(id).gen, key: e.nodeKey(id), start: now, dx: toX - x, dy: toY - y,
		toX: toX, toY: toY, lastX: x, lastY: y}
}

// shifted moves where the glide goes by what moved the content since
// its last frame, which is at x, y.
func (g *wheelGlide) shifted(x, y float32) {
	g.toX += x - g.lastX
	g.toY += y - g.lastY
	g.lastX, g.lastY = x, y
}

// eased returns how far along its ease the glide is at now, from 0 to 1.
func (g *wheelGlide) eased(now time.Time) float32 {
	el := now.Sub(g.start)
	if el >= wheelDuration {
		return 1
	}
	f := float32(max(el, 0)) / float32(wheelDuration)
	return 1 - (1-f)*(1-f)*(1-f)
}

// glideWheels moves the containers that notches of a wheel scroll to the
// frame's time.
func (e *engine) glideWheels(now time.Time) {
	kept := e.wheels[:0]
	for _, g := range e.wheels {
		if !e.alive(g.id, g.gen) {
			// The container was rebuilt away, as an immediate-mode view
			// rebuilds every frame: adopt the one at the pointer now, so
			// the notches go on where they would. Its key first: a
			// rebuilt layer's content may not be laid out yet at the
			// frame's start, so the hit under the pointer can be the
			// window's own tree.
			id := e.wheelContainerKeyed(e.pointer, g.key)
			if id == 0 {
				if rebuildCompat && g.misses < 3 {
					// The view has not built the container this frame
					// yet: the pass after the build finds it.
					g.misses++
					kept = append(kept, g)
				}
				continue
			}
			g.misses = 0
			g.id, g.gen = id, e.n(id).gen
			x, y := e.wheelAt(id)
			if rebuildCompat {
				// The container this frame made may not be laid out yet, so
				// where it is scrolled reads 0 whatever the state holds: the
				// distance the glide had left is what goes on from there, not
				// its old target. An upward notch kept as an absolute target
				// would read as a long way down from 0, and scroll the list
				// down where the wheel turned it up.
				restX, restY := g.toX-g.lastX, g.toY-g.lastY
				g.toX, g.toY = x+restX, y+restY
				g.lastX, g.lastY = x, y
			} else {
				g.toX, g.toY, g.lastX, g.lastY = x+g.dx, y+g.dy, x, y
			}
		}
		if rebuildCompat && e.n(g.id).h == 0 {
			// Not laid out yet, as the element this frame made is not: the
			// glide waits for the pass after the layout.
			kept = append(kept, g)
			continue
		}
		if now.Before(g.start) {
			// A notch came while this frame waited for the display, so the
			// frame's time is before the glide's: the glide starts with
			// it, as an animation starts with the first frame that shows
			// it, and its frames' times move it only forward.
			g.start = now
		}
		f := g.eased(now)
		x0, y0 := e.wheelAt(g.id)
		g.shifted(x0, y0)
		// Where the ease puts it, which at its end is toX, toY.
		x, y := g.toX, g.toY
		if f < 1 {
			x, y = g.toX-g.dx*(1-f), g.toY-g.dy*(1-f)
		}
		ddx, ddy := x-x0, y-y0
		var moved bool
		if w, ok := e.x(g.id).virt.(wheeler); ok {
			// A list moves its rows, which its next layout keeps within
			// the content as it measures them.
			moved = (ddx != 0 || ddy != 0) && w.wheelBy(ddx, ddy)
		} else {
			e.scrollBy(g.id, ddx, ddy)
		}
		if rebuildCompat {
			if t, ok := e.tracks.(*scrollTracks); ok {
				t.wroteKey(g.id, g.key)
			}
		}
		g.lastX, g.lastY = e.wheelAt(g.id)
		moved = moved || g.lastX != x0 || g.lastY != y0
		// It stops there, or at the end of the content.
		if f < 1 && (moved || ddx == 0 && ddy == 0) {
			kept = append(kept, g)
		}
	}
	e.wheels = kept
	if len(kept) > 0 {
		e.rehover()
	}
}

// scrollContainerAt returns the innermost scroll container the pointer at
// p is over, as the wheel finds it: the element at p or one around it
// that scrolls, for a view rebuilt since the notch came.
// wheelContainerKeyed returns the scroll container under p, preferring
// one whose key is key (the container a glide was given, remade by a
// rebuild). It falls back to scrollContainerAt.
func (e *engine) wheelContainerKeyed(p Point, key any) nodeID {
	if rebuildCompat && key != nil {
		// The element the view remade with that key, wherever it is: the
		// layer's content may not be laid out yet this frame, so what is
		// under the pointer can still be the window's own tree.
		// One laid out: a view rebuilt every frame made its containers
		// anew this frame, and the ones made have no size before the
		// layout — a glide adopting one moves nothing, and waits for a
		// frame that the next build takes away again. A retained view's
		// other components keep their layout meanwhile, so the pointer can
		// hit them before the new container is laid out: wait for the pass
		// after the layout instead of adopting a node that is not it.
		pending := false
		for id, k := range e.keys {
			if e.keysEqual(k, key) && e.n(id).flags&flagRemoved == 0 && e.scrollContainer(id) {
				if e.n(id).h > 0 && e.n(id).w > 0 {
					return id
				}
				pending = true
			}
		}
		if pending {
			return 0
		}
		h := e.deepHit(p)
		for id := h; id != 0; id = e.n(id).parent {
			if e.keysEqual(e.nodeKey(id), key) && e.scrollContainer(id) {
				return id
			}
		}
	}
	return e.scrollContainerAt(p)
}

// scrollContainer reports whether id scrolls, as scrollContainerAt's walk
// decides.
func (e *engine) scrollContainer(id nodeID) bool {
	if x := e.ext[id]; x != nil && (x.virt != nil || x.onScroll != nil) {
		return true
	}
	sx, sy := e.style(id).scrolls()
	return sx || sy
}

func (e *engine) scrollContainerAt(p Point) nodeID {
	h, under := e.hitUnder(p)
	if rebuildCompat {
		// A layer's content (a popover's inner scroll) is what the
		// pointer is over; hitUnder only tests the main tree and would
		// hand the glide the window's own scroll container.
		h = e.deepHit(p)
		// What the view made this frame is not laid out yet, so nothing of
		// it is hit: the glide waits for the pass after the layout
		// (glideWheels runs again there) rather than taking the window's
		// own tree, which does not scroll.
		if h == 0 {
			return 0
		}
	}
	for id := h; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && (x.virt != nil || x.onScroll != nil) {
			return id
		}
		if sx, sy := e.style(id).scrolls(); sx || sy {
			return id
		}
	}
	return under
}
