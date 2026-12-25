package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// keyboardComposer lays out a chat's composer at the bottom, as on a phone
// whose keyboard covers kb DIPs of it while a text input has the focus.
func keyboardComposer(t *testing.T, onSend func()) (*Tester, *Signal[bool]) {
	t.Helper()
	val := NewSignal("draft")
	focused := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Grow(1))
			Row().Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.NoShrink(true)).Children(func() {
				TextArea(val).Label("Message").OnFocus(func(f bool) { focused.Set(f) }).Style(style.Grow(1), style.MinWidth(0), style.Height(40))
				Button("Send").OnClick(onSend).Style(style.Width(64), style.Height(40))
			})
		})
	}, 320, 480)
	return tt, focused
}

// keyboardFollows has the tester's window do what a phone's does as its
// keyboard shows and hides with the text input's focus: the bottom inset
// grows and shrinks by the keyboard's height.
func keyboardFollows(tt *Tester) {
	if tt.h.input.Active {
		tt.SetInsets(0, 0, 300, 0)
	} else {
		tt.SetInsets(0, 0, 0, 0)
	}
}

// A finger tapping a button while the keyboard is up clicks it: the focus
// leaves the text input, hiding the keyboard and moving what was above it,
// only as the finger lifts (#4148).
func TestTouchTapButtonWithKeyboardClicks(t *testing.T) {
	sent := 0
	tt, focused := keyboardComposer(t, func() { sent++ })
	defer tt.Close()

	r, _ := tt.Find("Message")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	if !focused.Peek() || !tt.h.input.Active {
		t.Fatalf("message did not focus on tap: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
	keyboardFollows(tt)

	send, _ := tt.Find("Send")
	tt.FingerDown(send.Center())
	if !tt.h.input.Active {
		t.Errorf("the keyboard hid as the finger went down on Send")
	}
	keyboardFollows(tt)
	tt.FingerUp(send.Center())
	if sent != 1 {
		t.Fatalf("Send clicked %d times, want 1", sent)
	}
	if focused.Peek() || tt.h.input.Active {
		t.Fatalf("the focus stayed in the message after the tap: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
}

// A finger that pans, from a button or from nothing, or is taken by the
// system, clicks nothing and leaves the focus in the text input.
func TestTouchCanceledPressKeepsTextFocus(t *testing.T) {
	for _, name := range []string{"pan", "pan from nothing", "cancel"} {
		t.Run(name, func(t *testing.T) {
			sent := 0
			tt, focused := keyboardComposer(t, func() { sent++ })
			defer tt.Close()

			r, _ := tt.Find("Message")
			tt.FingerDown(r.Center())
			tt.FingerUp(r.Center())
			keyboardFollows(tt)

			send, _ := tt.Find("Send")
			if name == "pan from nothing" {
				send = Rect{X: 150, Y: 30, W: 20, H: 20}
			}
			tt.FingerDown(send.Center())
			if name != "cancel" {
				p := send.Center()
				p.X -= 60
				tt.FingerMove(p)
				tt.FingerUp(p)
			} else {
				tt.FingerCancel()
			}
			if sent != 0 {
				t.Fatalf("Send clicked %d times, want 0", sent)
			}
			if !focused.Peek() || !tt.h.input.Active {
				t.Fatalf("the message lost the focus: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
			}
		})
	}
}

// A tap on nothing still takes the focus from the text input, as it
// lifts.
func TestTouchTapNothingBlursAsItLifts(t *testing.T) {
	tt, focused := keyboardComposer(t, func() {})
	defer tt.Close()

	r, _ := tt.Find("Message")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	keyboardFollows(tt)

	tt.FingerDown(Point{160, 40})
	if !tt.h.input.Active {
		t.Errorf("the keyboard hid as the finger went down")
	}
	tt.FingerUp(Point{160, 40})
	if focused.Peek() || tt.h.input.Active {
		t.Fatalf("a tap on nothing kept the focus: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
}

// The mouse still moves the focus as it goes down, as on desktops.
func TestMousePressMovesFocusAsItGoesDown(t *testing.T) {
	tt, focused := keyboardComposer(t, func() {})
	defer tt.Close()
	if err := tt.Click("Message"); err != nil {
		t.Fatal(err)
	}
	send, _ := tt.Find("Send")
	tt.PressButton(send.Center(), 0, 1)
	if focused.Peek() {
		t.Fatal("the mouse's press left the focus in the message")
	}
}

// A finger that lands on a text field only focuses it and raises the
// on-screen keyboard when it lifts as a tap: a swipe that begins on the field
// is not a tap, shows no keyboard, and leaves the field unfocused.
func TestTouchTextInputRaisesKeyboardOnTapOnly(t *testing.T) {
	val := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16)).Children(func() {
			TextInput(val).Label("field").Style(style.Width(300), style.MinHeight(40))
		})
	}, 320, 480)
	defer tt.Close()
	r, _ := tt.Find("field")
	p := r.Center()

	// A finger that lands on the field and drags away is not a tap.
	tt.FingerDown(p)
	tt.FingerMove(Point{X: p.X, Y: p.Y + 30})
	tt.FingerMove(Point{X: p.X, Y: p.Y + 90})
	tt.FingerUp(Point{X: p.X, Y: p.Y + 90})
	tt.Frame()
	if got := tt.TextInputState(); got.Active {
		t.Fatalf("a swipe from a field raised the keyboard: %+v", got)
	}
	if tt.Focused("field") {
		t.Fatal("a swipe from a field focused it")
	}

	// A tap on the field: focused and the keyboard asked for.
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Frame()
	first := tt.TextInputState()
	if !first.Active || first.ShowKeyboard == 0 || !tt.Focused("field") {
		t.Fatalf("a tap on a field did not raise the keyboard: %+v", first)
	}

	// A second tap asks for the keyboard again.
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Frame()
	if second := tt.TextInputState(); !second.Active || second.ShowKeyboard <= first.ShowKeyboard {
		t.Fatalf("a tap on the focused field did not ask again: %d -> %d", first.ShowKeyboard, second.ShowKeyboard)
	}
}
