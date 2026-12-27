package ui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
)

// The window of a desktop opens where it was closed, as big as it was. A
// phone has no such window: the part that asks the system is in
// window_desktop.go, and empty on Android. (The scheme of MultiPlayer's
// internal/ui/window.go.)

// prefWindow holds the window's place (place.String). It is a preference:
// losing it costs one drag (see syncConfig for what must not get lost).
const prefWindow = "window"

// firstWindow is the size of the window before anybody has changed it. On a
// smaller screen it is cut down (frame.fit).
var firstWindow = fyne.NewSize(1000, 820)

// place is where a window is and how big. X and Y are the system's own
// coordinates of the content's corner, which only the system can read; the
// size is in Fyne's units, so it keeps its look on a screen of another scale.
// Max says that it is maximized; the rest is then how it was before.
type place struct {
	X, Y int
	W, H float32
	Max  bool
}

func (p place) String() string {
	m := 0
	if p.Max {
		m = 1
	}
	return fmt.Sprintf("%d %d %.1f %.1f %d", p.X, p.Y, p.W, p.H, m)
}

// parsePlace reads what String wrote; ok is false for anything else.
func parsePlace(s string) (p place, ok bool) {
	var m int
	if n, err := fmt.Sscanf(s, "%d %d %f %f %d", &p.X, &p.Y, &p.W, &p.H, &m); err != nil || n != 5 {
		return place{}, false
	}
	// Never NaN either: every comparison with it is false.
	if !(p.W >= 1 && p.W < 100000 && p.H >= 1 && p.H < 100000) {
		return place{}, false
	}
	p.Max = m == 1
	return p, true
}

// area is a rectangle in the system's coordinates: a screen without its task
// bar.
type area struct{ X, Y, W, H int }

// reachable says whether a window at x, y and w wide can be seen and taken
// hold of. The screen it was on may be gone, and a window opened out there
// would never be found again. Its upper edge must be on a screen, with enough
// of it to grab the title bar just above.
func reachable(x, y, w int, screens []area) bool {
	const grab = 100
	for _, s := range screens {
		if y >= s.Y && y < s.Y+s.H-grab && min(x+w, s.X+s.W)-max(x, s.X) >= min(grab, w) {
			return true
		}
	}
	return false
}

// frameWatch decides which of the window's places is worth keeping.
type frameWatch struct {
	kept    place // as in the preferences, or as the window opened
	seen    place // the last one looked at
	settled bool  // the window has come to rest after opening
}

// look takes the place the window has now and says whether kept has changed.
//
// Only a place seen twice counts: while the window is dragged there is a new
// one each time, and one that is being maximized is for a moment big and not
// yet maximized. The first that counts is where the window came to rest. It
// is not a change: window managers put windows down a little beside the place
// asked for, and one kept from every start would wander over the screen.
func (f *frameWatch) look(now place) bool {
	if now != f.seen {
		f.seen = now
		return false
	}
	if now.Max {
		now = f.kept
		now.Max = true
	}
	if !f.settled {
		f.settled = true
		if now.Max == f.kept.Max {
			f.kept = now
			return false
		}
	}
	if now == f.kept {
		return false
	}
	f.kept = now
	return true
}

// frame keeps the place of the window in the preferences.
type frame struct {
	win   fyne.Window
	prefs fyne.Preferences
	watch frameWatch
}

// frameEvery is how often the window is looked at.
const frameEvery = 250 * time.Millisecond

// follow looks at the window again and again. Closing alone is not enough:
// how big a window was before it was maximized can only be seen before, and
// at the end of a desktop session the app may not come to closing.
func (f *frame) follow() {
	for range time.Tick(frameEvery) {
		fyne.Do(f.tick)
	}
}

func (f *frame) tick() {
	if p, ok := f.now(); ok && f.watch.look(p) {
		f.save()
	}
}

// closing keeps the window as it is at the very end: moved and closed at
// once, no tick saw it. On a phone there is no frame, f is nil.
func (f *frame) closing() {
	if f == nil {
		return
	}
	p, ok := f.now()
	if !ok {
		return
	}
	changed := false
	for range 2 { // look wants to see it twice
		changed = f.watch.look(p) || changed
	}
	if changed {
		f.save()
	}
}

func (f *frame) save() { f.prefs.SetString(prefWindow, f.watch.kept.String()) }
