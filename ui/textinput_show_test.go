package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A tap on a text input asks the on-screen keyboard to show, even when the
// input already has the focus: after the system dismissed the keyboard the
// next tap must bring it back. ClearFocus gives the focus up and turns the
// input inactive so the host hides the keyboard.
func TestTextInputTapAsksForKeyboardAgain(t *testing.T) {
	value := NewSignal("hello")
	var c *Context
	tt := NewTester(func() {
		c = Current()
		TextInput(value).Label("field").Style(style.Width(200), style.MinHeight(32))
	}, 300, 100)
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("an unfocused input is active")
	}
	r, _ := tt.Find("field")
	p := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.ClickAt(p)
	tt.Frame()
	first := tt.TextInputState()
	if !first.Active || first.ShowKeyboard == 0 {
		t.Fatalf("the first tap did not ask for the keyboard: active=%v show=%d", first.Active, first.ShowKeyboard)
	}
	// The focus stays; a second tap is a new request for the keyboard.
	tt.ClickAt(p)
	tt.Frame()
	second := tt.TextInputState()
	if !second.Active || second.ShowKeyboard <= first.ShowKeyboard {
		t.Fatalf("a tap on the focused input did not ask again: %d -> %d", first.ShowKeyboard, second.ShowKeyboard)
	}
	c.ClearFocus()
	tt.Frame()
	if got := tt.TextInputState(); got.Active || got.ShowKeyboard != 0 {
		t.Fatalf("ClearFocus left the input active: %+v", got)
	}
	// Focusing it again shows the keyboard again.
	tt.ClickAt(p)
	tt.Frame()
	third := tt.TextInputState()
	if !third.Active || third.ShowKeyboard <= second.ShowKeyboard {
		t.Fatalf("refocusing did not ask for the keyboard: %+v", third)
	}
}

// A custom text client, as a terminal's view, asks the keyboard to show on
// every tap, not only the one that takes the focus.
func TestTextClientTapAsksForKeyboardAgain(t *testing.T) {
	var c *Context
	var term Element
	tt := NewTester(func() {
		c = Current()
		term = Box().Style(style.Width(200), style.Height(80)).Label("terminal").TextClient(keysClient{})
	}, 300, 100)
	tt.Frame()
	r, _ := tt.Find("terminal")
	p := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.ClickAt(p)
	tt.Frame()
	first := tt.TextInputState()
	if !first.Active || first.ShowKeyboard == 0 {
		t.Fatalf("the first tap did not ask for the keyboard: active=%v show=%d", first.Active, first.ShowKeyboard)
	}
	tt.ClickAt(p)
	tt.Frame()
	second := tt.TextInputState()
	if !second.Active || second.ShowKeyboard <= first.ShowKeyboard {
		t.Fatalf("a tap on the focused terminal did not ask again: %d -> %d", first.ShowKeyboard, second.ShowKeyboard)
	}
	c.ClearFocus()
	tt.Frame()
	if got := tt.TextInputState(); got.Active || got.ShowKeyboard != 0 {
		t.Fatalf("ClearFocus left the terminal input active: %+v", got)
	}
	tt.ClickAt(p)
	tt.Frame()
	third := tt.TextInputState()
	if !third.Active || third.ShowKeyboard <= second.ShowKeyboard {
		t.Fatalf("refocusing the terminal did not ask for the keyboard: %+v", third)
	}
	_ = term
}
