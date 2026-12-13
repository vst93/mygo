package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
)

// RebuildCompat is set by apps that port an immediate-mode view: their
// views are rebuilt every frame, so elements are remade between a press
// and its release, and between a wheel notch and the frame that applies
// it. With it, presses, hovers and wheel glides move to the element the
// pointer is over now, and ScrollStates keep where a rebuilt container
// was scrolled. The framework's own tests and apps that keep their
// elements leave it off, and behave as they always did.
var rebuildCompat bool

// EnableRebuildCompat turns the immediate-mode view compatibility on for
// the window making its view. Call it while the window's view is made.
func EnableRebuildCompat() { rebuildCompat = true }

// NewAnimatedDetached returns a value as NewAnimated does, which does not
// stop when the component, branch or row making it goes: for a view
// rebuilt every frame (EnableRebuildCompat), whose values outlive each
// build.
func NewAnimatedDetached(v float32, a Animation) *Animated {
	return newAnimated(v, a, false)
}

// NewAnimatedColorDetached is NewAnimatedColor, detached as
// NewAnimatedDetached is.
func NewAnimatedColorDetached(c style.Color, a Animation) *AnimatedColor {
	return newAnimatedColor(c, a, false)
}

// LoopDetached is Loop, detached as NewAnimatedDetached is.
func LoopDetached(period time.Duration, ease Easing) *Animated {
	if ease == nil {
		ease = Linear
	}
	frames := []Keyframe{{Value: 0}, {At: max(period, time.Millisecond), Value: 1, Ease: ease}}
	checkKeyframes(frames, nil)
	x := newAnimated(frames[0].Value, Animation{}, false)
	x.Play(frames, KeyframeOptions{Repeat: RepeatForever})
	return x
}

// FocusVisibleKeyed reports whether the focused element is this one by
// key or label (a view rebuilt every frame makes its elements anew, so
// the node the focus was given is not the one built next): the ring
// shows on the element given the key or the label of the focused one.
func (el Element) FocusVisibleKeyed() bool {
	id := el.node()
	if id == 0 {
		return false
	}
	e := el.c.e
	if e.focused == 0 || e.focused == id || !e.focusVisible {
		return false
	}
	if k := el.AnimKey(); k != "" {
		if fmt.Sprint(e.nodeKey(e.focused)) == k {
			return true
		}
	}
	own := e.x(id).label
	return own != "" && e.x(e.focused).label == own
}

// AnimKey names the element's key, as its Key(…) gave it, for the
// animations a view rebuilt every frame keeps across its builds: "" when
// it has none, which animations of one kind on the same view then share.
func (el Element) AnimKey() string {
	if id := el.node(); id != 0 {
		if k := el.c.e.nodeKey(id); k != nil {
			return fmt.Sprint(k)
		}
	}
	return ""
}
