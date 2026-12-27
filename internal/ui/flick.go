package ui

import (
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"
)

// flick scrolls the day's list on a phone by dragging and lets it coast on
// after the finger lifts, with the same friction as MultiPlayer (taken from
// there).
//
// The rows are draggable themselves (a drag on a todo's text scrolls), so
// the driver hands a drag to the row; a row passes it on through Dragged
// and DragEnd. Below and between the rows a catcher takes the drag and
// does the same.
//
// Fyne's touch driver (2.8.1) coasts by itself when the finger lifts: it
// sends the last step again and again, each 0.92 of the one before, every
// 16 ms, and DragEnd only when the step is down to 2 pixels. That brakes
// to a crawl within half a second, and flick used to take those steps for
// the finger and coast on from the crawl. The driver's steps carry
// AbsolutePosition (the finger's moves leave it empty) and share one
// event, so flick knows them, zeroes the step to end the driver's loop,
// and coasts on from the finger's own speed.
type flick struct {
	widget.BaseWidget

	scroll *container.Scroll

	// trail holds the finger's recent places (the sum of its steps) to
	// measure its speed when it lifts. gen invalidates a running coast when
	// a new drag begins, so two of them can never fight over the offset.
	trail []mark
	gen   int
	held  bool
}

// mark is one place of the finger: y is the sum of the steps so far.
type mark struct {
	at time.Time
	y  float32
}

// Deceleration per second of coasting, and the speed below which it stops.
// 0.135 per second is iOS's normal scroll deceleration (0.998 per
// millisecond): a flick runs out over two seconds or so. As in MultiPlayer.
//
// The finger's speed is measured over the last flickWindow, not over its
// last step alone: touch events come unevenly, and a single step can be
// half or double the true speed.
const (
	flickFriction = 0.135
	flickStop     = 20
	flickTick     = 16 * time.Millisecond
	flickWindow   = 100 * time.Millisecond
	flickRest     = 80 * time.Millisecond
)

func newFlick(s *container.Scroll) *flick {
	f := &flick{scroll: s}
	f.ExtendBaseWidget(f)
	return f
}

func (f *flick) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(f.scroll)
}

func (f *flick) Dragged(ev *fyne.DragEvent) {
	if !ev.AbsolutePosition.IsZero() {
		// The finger has lifted; this is the driver's own coast.
		ev.Dragged = fyne.Delta{}
		f.lift()
		return
	}
	now := time.Now()
	if !f.held {
		f.held = true
		f.trail = f.trail[:0]
		f.gen++ // any coast still running belongs to the previous gesture
	}
	y := ev.Dragged.DY
	if n := len(f.trail); n > 0 {
		y += f.trail[n-1].y
	}
	f.trail = append(f.trail, mark{now, y})
	// Keep one mark older than the window, so the window is always spanned.
	for len(f.trail) > 2 && now.Sub(f.trail[1].at) > flickWindow {
		f.trail = f.trail[1:]
	}
	f.by(-ev.Dragged.DY)
}

// DragEnd comes at once when the last step was short, otherwise after the
// driver's coast; lift ignores the second.
func (f *flick) DragEnd() { f.lift() }

// lift ends the gesture and coasts on with the finger's speed.
func (f *flick) lift() {
	if !f.held {
		return
	}
	f.held = false
	if v := f.speed(); float32(math.Abs(float64(v))) > flickStop {
		go f.coast(f.gen, v)
	}
}

// speed is the finger's speed in pixels per second over the last
// flickWindow; 0 when it rested before lifting, so a finger that stopped
// does not throw the list.
func (f *flick) speed() float32 {
	n := len(f.trail)
	if n < 2 || time.Since(f.trail[n-1].at) > flickRest {
		return 0
	}
	first, last := f.trail[0], f.trail[n-1]
	dt := last.at.Sub(first.at).Seconds()
	if dt <= 0 {
		return 0
	}
	return (last.y - first.y) / float32(dt)
}

// coast keeps the content moving after the finger has gone. It runs off the
// drawing goroutine, so every touch of a widget goes through fyne.Do.
func (f *flick) coast(gen int, v float32) {
	for range time.Tick(flickTick) {
		v *= float32(math.Pow(flickFriction, flickTick.Seconds()))
		stop := make(chan bool, 1)
		fyne.Do(func() {
			if gen != f.gen {
				stop <- true
				return
			}
			before := f.scroll.Offset.Y
			f.by(-v * float32(flickTick.Seconds()))
			// Hitting either end ends the coast; otherwise it would go on
			// decaying against a wall for another second.
			stop <- f.scroll.Offset.Y == before || float32(math.Abs(float64(v))) < flickStop
		})
		if <-stop {
			return
		}
	}
}

// halt stops a coast: a finger came down, or the list shows another day.
func (f *flick) halt() { f.gen++ }

func (f *flick) by(d float32) {
	limit := fyne.Max(0, f.scroll.Content.MinSize().Height-f.scroll.Size().Height)
	o := fyne.Min(fyne.Max(f.scroll.Offset.Y+d, 0), limit)
	f.scroll.ScrollToOffset(fyne.NewPos(0, o))
}

// catcher lies behind the rows and fills the list: a drag on empty space
// or beside a check box scrolls, and a finger coming down stops a coast,
// the way a phone does.
type catcher struct {
	widget.BaseWidget
	f *flick
}

func newCatcher(f *flick) *catcher {
	c := &catcher{f: f}
	c.ExtendBaseWidget(c)
	return c
}

func (c *catcher) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack())
}

func (c *catcher) Dragged(ev *fyne.DragEvent)     { c.f.Dragged(ev) }
func (c *catcher) DragEnd()                       { c.f.DragEnd() }
func (c *catcher) TouchDown(*mobile.TouchEvent)   { c.f.halt() }
func (c *catcher) TouchUp(*mobile.TouchEvent)     {}
func (c *catcher) TouchCancel(*mobile.TouchEvent) {}
