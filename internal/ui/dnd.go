package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
)

// Fyne has no drag and drop between widgets: a drag belongs to the widget it
// started on, from the first movement to the release. So the row that was
// picked up keeps receiving the drag and reports it here, and this works out
// what is under the pointer: a day in the calendar, or one of the action
// zones that open on the right while dragging. (The scheme of MultiPlayer's
// internal/ui/dnd.go.)
//
// Everything drawn here sits on a layer laid over the whole window. The
// layer is a plain container, not a pop-up, so it takes no input and clicks
// and the scroll wheel go through it as if it were not there.

// dropTarget is somewhere an item can be let go. over is called as the
// pointer moves and reports whether the pointer is on the target and the
// target would take the item; drop is called on release over it.
type dropTarget interface {
	over(abs fyne.Position, items []model.Item) bool
	leave()
	drop(items []model.Item)
}

type dragLayer struct {
	root     *fyne.Container
	ghost    *fyne.Container
	line     *canvas.Rectangle // where a todo would land in the list
	bg       *canvas.Rectangle
	text     *canvas.Text
	zones    []*zone
	zoneArea func() fyne.CanvasObject // what the zones are laid over
	targets  func() []dropTarget      // the calendar's days
	hover    dropTarget
	active   bool
	cargo    []model.Item
	last     fyne.Position
	afterEnd func() // called when a drag ends, dropped or not
}

func newDragLayer(targets func() []dropTarget, zoneArea func() fyne.CanvasObject, zones ...*zone) *dragLayer {
	d := &dragLayer{
		bg:       canvas.NewRectangle(color.Transparent),
		text:     canvas.NewText("", color.Transparent),
		targets:  targets,
		zoneArea: zoneArea,
		zones:    zones,
	}
	d.bg.CornerRadius = 6
	d.text.TextStyle.Bold = true
	d.ghost = container.NewWithoutLayout(d.bg, d.text)
	d.ghost.Hide()
	d.line = canvas.NewRectangle(color.Transparent)
	d.line.CornerRadius = 2
	d.line.Hide()
	d.root = container.NewWithoutLayout(d.line)
	for _, z := range zones {
		z.box.Hide()
		d.root.Add(z.box)
	}
	d.root.Add(d.ghost) // last, so it is drawn above the zones
	return d
}

func (d *dragLayer) start(items []model.Item, abs fyne.Position) {
	d.cargo, d.active = items, true
	label := items[0].Title()
	if len(items) > 1 {
		label = lang.N("drag.todos", len(items))
	}
	title := []rune(label)
	if len(title) > 40 {
		title = append(title[:39], '…')
	}
	d.bg.FillColor = theme.Color(theme.ColorNamePrimary)
	d.text.Color = theme.Color(theme.ColorNameForegroundOnPrimary)
	d.text.Text = string(title)
	ts := d.text.MinSize()
	size := fyne.NewSize(ts.Width+20, ts.Height+12)
	d.bg.Resize(size)
	d.text.Move(fyne.NewPos(10, 6))
	d.text.Resize(ts)
	d.ghost.Resize(size)
	d.ghost.Show()
	d.showZones(items)
	d.move(abs)
}

// showZones opens the action zones over the right part of the list, one
// above the other, each as tall as a share of the list.
func (d *dragLayer) showZones(items []model.Item) {
	area := d.zoneArea()
	at := d.local(fyne.CurrentApp().Driver().AbsolutePositionForObject(area))
	size := area.Size()
	var shown []*zone
	for _, z := range d.zones {
		if z.accepts(items) {
			shown = append(shown, z)
		} else {
			z.box.Hide()
		}
	}
	if len(shown) == 0 {
		return
	}
	const gap = 6
	w := fyne.Min(240, size.Width/3)
	h := (size.Height - gap*float32(len(shown)+1)) / float32(len(shown))
	for i, z := range shown {
		z.place(fyne.NewPos(at.X+size.Width-w-gap, at.Y+gap+float32(i)*(h+gap)), fyne.NewSize(w, h))
		z.box.Show()
	}
}

// move follows the pointer and tells the targets where it is. The ghost sits
// up and to the right of the pointer so it does not hide the day below.
func (d *dragLayer) move(abs fyne.Position) {
	if !d.active {
		return
	}
	d.last = abs
	p := d.local(abs)
	gs := d.ghost.Size()
	x := p.X + 12
	if w := d.root.Size().Width; w > 0 && x+gs.Width > w {
		x = p.X - 12 - gs.Width // flip to the left at the window's edge
	}
	d.ghost.Move(fyne.NewPos(x, p.Y-gs.Height-8))
	d.root.Refresh()

	var now dropTarget
	for _, t := range d.all() {
		if t.over(abs, d.cargo) {
			now = t
			break
		}
	}
	if d.hover != nil && d.hover != now {
		d.hover.leave()
	}
	d.hover = now
}

// zoneWidth is how much of the list's right side the zones cover.
func (d *dragLayer) zoneWidth() float32 {
	return fyne.Min(240, d.zoneArea().Size().Width/3) + 12
}

// showLine draws the insertion mark at a position on the window.
func (d *dragLayer) showLine(abs fyne.Position, width float32) {
	d.line.FillColor = theme.Color(theme.ColorNamePrimary)
	d.line.Move(d.local(abs).SubtractXY(0, 2))
	d.line.Resize(fyne.NewSize(width, 4))
	d.line.Show()
	d.root.Refresh()
}

func (d *dragLayer) hideLine() {
	if d.line.Visible() {
		d.line.Hide()
		d.root.Refresh()
	}
}

// local turns a position on the window into one on the layer, which starts
// where the window's padding ends.
func (d *dragLayer) local(abs fyne.Position) fyne.Position {
	return abs.Subtract(fyne.CurrentApp().Driver().AbsolutePositionForObject(d.root))
}

// again asks the targets anew where the pointer is, after the calendar has
// turned to another week or month under it.
func (d *dragLayer) again() {
	if d.active {
		d.hover = nil
		d.move(d.last)
	}
}

func (d *dragLayer) all() []dropTarget {
	var out []dropTarget
	for _, z := range d.zones {
		if z.box.Visible() {
			out = append(out, z)
		}
	}
	return append(out, d.targets()...)
}

// end lets go. Over a target the item is dropped there; anywhere else it
// simply stays where it was.
func (d *dragLayer) end() {
	if !d.active {
		return
	}
	d.active = false
	d.ghost.Hide()
	d.line.Hide()
	for _, z := range d.zones {
		z.box.Hide()
	}
	d.root.Refresh()
	if t := d.hover; t != nil {
		d.hover = nil
		t.leave()
		t.drop(d.cargo)
	}
	if d.afterEnd != nil {
		d.afterEnd()
	}
}

// zone is an action that opens beside the list while a todo is dragged:
// letting go over it does the action.
type zone struct {
	label   string
	danger  bool
	accepts func([]model.Item) bool
	act     func([]model.Item)

	box     *fyne.Container
	bg      *canvas.Rectangle
	text    *canvas.Text
	hovered bool
}

func newZone(label string, danger bool, accepts func([]model.Item) bool, act func([]model.Item)) *zone {
	z := &zone{label: label, danger: danger, accepts: accepts, act: act,
		bg: canvas.NewRectangle(color.Transparent), text: canvas.NewText(label, color.Transparent)}
	z.bg.CornerRadius = 8
	z.bg.StrokeWidth = 2
	z.text.TextStyle.Bold = true
	z.text.TextSize = theme.TextSize() + 2
	z.box = container.NewWithoutLayout(z.bg, z.text)
	return z
}

func (z *zone) place(pos fyne.Position, size fyne.Size) {
	z.box.Move(pos)
	z.box.Resize(size)
	z.bg.Resize(size)
	ts := z.text.MinSize()
	z.text.Resize(ts)
	z.text.Move(fyne.NewPos((size.Width-ts.Width)/2, (size.Height-ts.Height)/2))
	z.hovered = false
	z.paint()
}

// paint fetches the colours each time, so they follow the theme variant.
func (z *zone) paint() {
	accent := theme.Color(theme.ColorNamePrimary)
	if z.danger {
		accent = theme.Color(theme.ColorNameError)
	}
	z.bg.StrokeColor = accent
	if z.hovered {
		z.bg.FillColor = accent
		z.text.Color = theme.Color(theme.ColorNameForegroundOnPrimary)
	} else {
		z.bg.FillColor = theme.Color(theme.ColorNameOverlayBackground)
		z.text.Color = theme.Color(theme.ColorNameForeground)
	}
	z.bg.Refresh()
	z.text.Refresh()
}

func (z *zone) over(abs fyne.Position, _ []model.Item) bool {
	ok := inside(z.box, abs)
	if ok != z.hovered {
		z.hovered = ok
		z.paint()
	}
	return ok
}

func (z *zone) leave() {
	if z.hovered {
		z.hovered = false
		z.paint()
	}
}

func (z *zone) drop(items []model.Item) { z.act(items) }

// inside says whether an absolute position lies on an object.
func inside(o fyne.CanvasObject, abs fyne.Position) bool {
	if o == nil || !o.Visible() {
		return false
	}
	at := fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
	rel := abs.Subtract(at)
	s := o.Size()
	return rel.X >= 0 && rel.Y >= 0 && rel.X < s.Width && rel.Y < s.Height
}
