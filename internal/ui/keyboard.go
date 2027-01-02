package ui

import (
	"reflect"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"
)

// This file holds what the phone's on-screen keyboard needs beyond Fyne.

// tapTime is how long a touch can last and still be a tap: Fyne's
// tapSecondaryDelay, which it does not export.
const tapTime = 300 * time.Millisecond

// keepKeyboard leaves the keyboard up until the finger has lifted. Fyne
// hides it as soon as a finger touches anything but the focused entry. The
// window then grows, a dialog moves to its new middle, and the finger lifts
// where the button no longer is: "Save" only closed the keyboard.
//
// A dialog that closes still takes the keyboard with it at once, as Fyne
// does that in another way.
func keepKeyboard(c fyne.Canvas) {
	hook, ok := unfocusHook(c)
	if !ok || *hook == nil {
		return
	}
	hide := *hook
	var wait *time.Timer
	*hook = func() {
		if wait != nil {
			wait.Stop()
		}
		wait = time.AfterFunc(tapTime, func() {
			fyne.Do(func() {
				// The tap may have put the focus into an entry again.
				if c.Focused() == nil {
					hide()
				}
			})
		})
	}
}

// unfocusHook is what Fyne's canvas calls when nothing has the focus any
// more. The canvas is an internal type, so only reflection reaches it.
// Should a later Fyne name it otherwise, the keyboard only hides too early
// again (TestUnfocusHook).
func unfocusHook(c fyne.Canvas) (hook *func(), ok bool) {
	v := reflect.ValueOf(c)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil, false
	}
	f := v.Elem().FieldByName("OnUnfocus")
	if !f.IsValid() || !f.CanSet() {
		return nil, false
	}
	hook, ok = f.Addr().Interface().(*func())
	return hook, ok
}

// todoEntry is the entry for new todos. Several are typed in a row, so the
// keyboard has to stay after each. For a single line Fyne asks for the key
// "Done", and Android hides the keyboard after that one by itself. The
// default keyboard has a plain Enter key, which submits just the same.
type todoEntry struct{ widget.Entry }

func newTodoEntry() *todoEntry {
	e := &todoEntry{}
	e.Wrapping = fyne.TextWrap(fyne.TextTruncateClip) // as widget.NewEntry
	e.ExtendBaseWidget(e)
	return e
}

func (e *todoEntry) Keyboard() mobile.KeyboardType { return mobile.DefaultKeyboard }

// cursorToEnd is for an entry that opens with a text: SetText leaves the
// cursor before it.
func cursorToEnd(e *widget.Entry) {
	e.CursorColumn = len([]rune(e.Text))
	e.Refresh()
}
