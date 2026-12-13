package ui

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
