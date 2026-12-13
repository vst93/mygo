package ui

import "time"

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
