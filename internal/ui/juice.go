package ui

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/model"
)

// Ticking a todo off gets a moment of its own ("juice"): a ring and sparks
// spring from the check box, and the todo dashes off to the done ones like
// a cartoon character, leaving a cloud of glitter in its empty row. After a
// second the rows below close the gap, and the cloud fades slowly. The day in the calendar lights up, and confetti falls on a day
// with nothing left open. Every effect takes no input, so the next tick
// never waits for it.

// slideWait is how long the row of a todo just ticked off stays empty, for
// the glitter, before the rows below close the gap.
const slideWait = 500 * time.Millisecond

// slideTime is how long the rows take to glide to their new places.
const slideTime = 250 * time.Millisecond

// juiceLayer holds the effects: the ring and sparks, the glitter, the
// light on
// a day and the confetti. Like dragLayer it is a plain container over the
// window, so clicks go through it.
type juiceLayer struct {
	root  *fyne.Container
	stars map[color.NRGBA]fyne.Resource // by colour, made once
}

func newJuiceLayer() *juiceLayer {
	return &juiceLayer{root: container.NewWithoutLayout(), stars: map[color.NRGBA]fyne.Resource{}}
}

// local is where an object sits on the layer.
func (j *juiceLayer) local(o fyne.CanvasObject) fyne.Position {
	drv := fyne.CurrentApp().Driver()
	return drv.AbsolutePositionForObject(o).Subtract(drv.AbsolutePositionForObject(j.root))
}

// play runs one effect: it puts objs into box, calls step with the share of
// d that has passed (0 to 1) on every frame, and takes objs away at the end.
func play(box *fyne.Container, d time.Duration, objs []fyne.CanvasObject, step func(t float32)) {
	for _, o := range objs {
		box.Add(o)
	}
	anim := fyne.NewAnimation(d, func(t float32) {
		if t >= 1 {
			for _, o := range objs {
				box.Remove(o)
			}
			return
		}
		step(t)
		for _, o := range objs {
			o.Refresh()
		}
	})
	anim.Curve = fyne.AnimationLinear
	anim.Start()
}

// ticked starts the effects on the row of a todo just ticked off, before
// the list is rebuilt: they need to know where the row is (setDone).
func (a *App) ticked(check *widget.Check, row *dragRow) {
	a.juice.pop(check)
	a.juice.dust(row.title)
}

// dayDone lights up the day the todo is now done on, and throws confetti
// over the selected day if nothing is left open there.
func (a *App) dayDone() {
	if c := a.cal.cell(a.today); c != nil {
		a.juice.pulse(c)
	}
	if a.selected >= a.today && !anyOpen(a.data.On(a.selected, a.today)) {
		if c := a.cal.cell(a.selected); c != nil {
			a.juice.confetti(c)
		}
	}
}

// pop: a ring springs out of the check box and overshoots a little, and
// eight sparks fly off it.
func (j *juiceLayer) pop(check *widget.Check) {
	inner := theme.Size(theme.SizeNameInnerPadding)
	icon := theme.Size(theme.SizeNameInlineIcon)
	// Where Fyne's check renderer puts the box (checkRenderer.Layout).
	center := j.local(check).Add(fyne.NewPos(inner/2+theme.Size(theme.SizeNameInputBorder)+icon/2, check.Size().Height/2))
	green := theme.Color(theme.ColorNameSuccess)
	r0 := icon / 2

	ring := canvas.NewCircle(color.Transparent)
	ring.StrokeWidth = 2
	objs := []fyne.CanvasObject{ring}
	const n = 8
	sparks := make([]*canvas.Circle, n)
	colors := make([]color.Color, n)
	for i := range sparks {
		colors[i] = green
		if i%2 == 1 {
			colors[i] = theme.Color(theme.ColorNamePrimary)
		}
		sparks[i] = canvas.NewCircle(colors[i])
		objs = append(objs, sparks[i])
	}
	place := func(c *canvas.Circle, at fyne.Position, r float32) {
		c.Move(at.SubtractXY(r, r))
		c.Resize(fyne.NewSquareSize(2 * r))
	}
	play(j.root, 350*time.Millisecond, objs, func(t float32) {
		ring.StrokeColor = fade(green, 1-t)
		place(ring, center, r0+12*backOut(t))
		for i, s := range sparks {
			angle := float64(i)*2*math.Pi/n + math.Pi/8
			dist := r0 + 4 + 18*easeOut(t)
			at := center.AddXY(dist*float32(math.Cos(angle)), dist*float32(math.Sin(angle)))
			s.FillColor = fade(colors[i], 1-t*t)
			place(s, at, 2.5*(1-t/2))
		}
	})
}

// dust leaves a cloud of glitter over the title's text, there at once and
// as wide as the text. The stars go out one by one, slowly.
func (j *juiceLayer) dust(title *widget.Label) {
	at := j.local(title)
	inner := theme.Size(theme.SizeNameInnerPadding)
	w := fyne.MeasureText(title.Text, theme.TextSize(), title.TextStyle).Width
	w = fyne.Min(w, title.Size().Width-2*inner)
	x0 := at.X + inner
	cy := at.Y + title.Size().Height/2
	band := title.Size().Height * 0.35 // how far above and below the middle
	yellows := []color.NRGBA{
		{0xff, 0xd2, 0x3f, 0xff},
		{0xff, 0xe1, 0x4d, 0xff},
		{0xff, 0xc6, 0x1a, 0xff},
		{0xff, 0xf0, 0x7a, 0xff},
	}
	type star struct {
		img   *canvas.Image
		at    fyne.Position
		drift fyne.Delta // how far it floats over the whole time
		base  float32    // full size in pixels
		life  float32    // share of the whole time until it is gone
	}
	n := int(min(70, max(16, w/4)))   // dense: about one star per 4 pixels of text
	const d = 3000 * time.Millisecond // the wait, the dash and a slow fade
	stars := make([]star, n)
	objs := make([]fyne.CanvasObject, n)
	for i := range stars {
		// Two random numbers added: thicker in the middle, as dust is.
		y := cy + (rand.Float32()+rand.Float32()-1)*band
		s := star{
			at:    fyne.NewPos(x0+rand.Float32()*w, y),
			drift: fyne.NewDelta((rand.Float32()*2-1)*10, -4-rand.Float32()*10),
			base:  5 + rand.Float32()*8,
			life:  0.5 + rand.Float32()*0.5,
		}
		s.img = canvas.NewImageFromResource(j.star(yellows[i%len(yellows)]))
		stars[i] = s
		objs[i] = s.img
	}
	step := func(t float32) {
		for _, s := range stars {
			p := phase(t, 0, s.life)
			alive := 1 - p*p // bright for a while, then going out
			// Whole pixels: Fyne draws an SVG anew for every size, so
			// fewer sizes mean fewer drawings.
			px := float32(math.Round(float64(s.base * (0.4 + 0.6*alive))))
			c := s.at.AddXY(s.drift.DX*t, s.drift.DY*t)
			s.img.Move(c.SubtractXY(px/2, px/2))
			s.img.Resize(fyne.NewSquareSize(px))
			s.img.Translucency = float64(1 - alive)
		}
	}
	step(0) // there at once, not only from the first frame on
	play(j.root, d, objs, step)
}

// star is a four-pointed glitter star in one colour. An SVG, not a
// character: Fyne's fonts have no star.
func (j *juiceLayer) star(c color.NRGBA) fyne.Resource {
	if r, ok := j.stars[c]; ok {
		return r
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">`+
		`<path d="M12 0 Q13.4 10.6 24 12 Q13.4 13.4 12 24 Q10.6 13.4 0 12 Q10.6 10.6 12 0Z" fill="#%02x%02x%02x"/></svg>`,
		c.R, c.G, c.B)
	r := fyne.NewStaticResource(fmt.Sprintf("star-%02x%02x%02x.svg", c.R, c.G, c.B), []byte(svg))
	j.stars[c] = r
	return r
}

// pulse lights the day up green as long as the gap in the list is open
// and fades as the rows close it, at their pace (slide).
func (j *juiceLayer) pulse(cell *dayCell) {
	green := theme.Color(theme.ColorNameSuccess)
	glow := canvas.NewRectangle(color.Transparent)
	glow.CornerRadius = 4
	glow.Move(j.local(cell))
	glow.Resize(cell.Size())
	d := slideWait + slideTime
	flash := float32(100*time.Millisecond) / float32(d)
	held := float32(slideWait) / float32(d)
	play(j.root, d, []fyne.CanvasObject{glow}, func(t float32) {
		on := easeOut(phase(t, 0, flash)) * (1 - easeInOut(phase(t, held, 1)))
		glow.FillColor = fade(green, 0.45*on)
	})
}

// confetti: a handful of bits flies up from the day and falls back down.
func (j *juiceLayer) confetti(cell *dayCell) {
	names := []fyne.ThemeColorName{theme.ColorNamePrimary, theme.ColorNameSuccess, theme.ColorNameWarning, theme.ColorNameError}
	at := j.local(cell)
	origin := at.AddXY(cell.Size().Width/2, cell.Size().Height/2)
	type bit struct {
		rect   *canvas.Rectangle
		vx, vy float32 // pixels per second
		c      color.Color
	}
	const n = 28
	bits := make([]bit, n)
	objs := make([]fyne.CanvasObject, n)
	for i := range bits {
		c := theme.Color(names[i%len(names)])
		r := canvas.NewRectangle(c)
		r.Resize(fyne.NewSize(4, 6))
		r.Move(origin)
		bits[i] = bit{rect: r, vx: rand.Float32()*240 - 120, vy: -120 - rand.Float32()*160, c: c}
		objs[i] = r
	}
	const gravity = 600 // pixels per second squared
	const d = 900 * time.Millisecond
	play(j.root, d, objs, func(t float32) {
		s := t * float32(d.Seconds())
		alpha := min(1, (1-t)/0.4) // fades over the last 40 %
		for _, b := range bits {
			b.rect.Move(origin.AddXY(b.vx*s, b.vy*s+gravity*s*s/2))
			b.rect.FillColor = fade(b.c, alpha)
		}
	})
}

// places is where each row is now, by todo, for slide.
func (l *dayList) places() map[string]float32 {
	m := make(map[string]float32, len(l.rowObjs))
	for i, o := range l.rowObjs {
		m[itemKey(l.items[i])] = o.Position().Y
	}
	return m
}

// slide moves the rows just rebuilt back to where they were and lets them
// glide to their places. The todo just ticked off (the row going down)
// dashes off at once, starting slowly and leaving fast, to below the last
// row; its old row stays empty for wait, for the glitter, and only then do
// the rows below close the gap, the todo with them.
//
// The list is rebuilt at once all the same, so a sync or a drag meanwhile
// meets the rows it expects; a rebuild meanwhile leaves the old rows
// gliding unseen. The box lays its rows out again on the next frame, so
// one animation runs from the start and moves each row on every frame,
// through the wait too.
func (l *dayList) slide(old map[string]float32, wait time.Duration) {
	// The gap is how far the rows below the ticked todo move up.
	var gap float32
	for i, o := range l.rowObjs {
		if y0, ok := old[itemKey(l.items[i])]; ok {
			gap = max(gap, y0-o.Position().Y)
		}
	}
	d := wait + slideTime
	held := float32(wait) / float32(d)
	dash := float32(slideTime) / float32(d)
	for i, o := range l.rowObjs {
		y0, ok := old[itemKey(l.items[i])]
		to := o.Position()
		if !ok || y0 == to.Y {
			continue
		}
		step := func(t float32) float32 { // rows going up: wait, then close the gap
			return y0 + (to.Y-y0)*easeInOut(phase(t, held, 1))
		}
		if to.Y > y0 {
			below := to.Y + gap // below the last row while the gap is open
			step = func(t float32) float32 {
				if t < held {
					return y0 + (below-y0)*easeIn(phase(t, 0, dash))
				}
				return below + (to.Y-below)*easeInOut(phase(t, held, 1))
			}
		}
		o.Move(fyne.NewPos(to.X, y0))
		anim := fyne.NewAnimation(d, func(t float32) {
			o.Move(fyne.NewPos(to.X, step(t)))
		})
		anim.Curve = fyne.AnimationLinear
		anim.Start()
	}
}

// itemKey names a todo across a rebuild. A day of a series that was not
// stored yet is stored when it is ticked off, so it is named by series and
// day, not by the todo.
func itemKey(it model.Item) string {
	if it.Series != nil {
		return "s " + it.Series.ID + " " + string(it.Occurrence)
	}
	return it.Todo.ID
}

// cell is the calendar's field of a day, nil if it is not shown.
func (c *calendar) cell(d model.Day) *dayCell {
	for _, cell := range c.cells {
		if cell.day == d {
			return cell
		}
	}
	return nil
}

// --- curves ---------------------------------------------------------------

// phase is how far t has got from from to to, held to 0..1.
func phase(t, from, to float32) float32 {
	return min(1, max(0, (t-from)/(to-from)))
}

func easeOut(t float32) float32 { return 1 - (1-t)*(1-t) }

func easeIn(t float32) float32 { return t * t }

func easeInOut(t float32) float32 {
	if t < 0.5 {
		return 2 * t * t
	}
	return 1 - 2*(1-t)*(1-t)
}

// backOut runs past 1 and settles back: the overshoot of a spring.
func backOut(t float32) float32 {
	const s = 1.70158
	u := t - 1
	return 1 + u*u*((s+1)*u+s)
}

// fade is c with its opacity set to alpha (0 to 1).
func fade(c color.Color, alpha float32) color.Color {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(255 * max(0, min(1, alpha)))}
}
