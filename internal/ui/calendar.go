package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
)

// calendar shows a week or a month of days, each with its todos. A click
// selects the day for the list below; a todo dragged onto a day is moved
// there.
type calendar struct {
	app    *App
	root   *fyne.Container
	cells  []*dayCell
	wheel  *wheelArea
	scroll float32    // wheel movement not yet turned into a page
	swipe  fyne.Delta // finger movement of the swipe going on
	swiped bool       // this swipe has turned its page
}

func newCalendar(a *App) *calendar {
	c := &calendar{app: a, root: container.NewStack()}
	c.wheel = &wheelArea{cal: c}
	c.wheel.ExtendBaseWidget(c.wheel)
	return c
}

// wheelArea is the calendar as the scroll wheel sees it: each notch turns a
// week or a month. It works while a todo is dragged as well, so a todo can be
// carried to a day that is not on the page it was picked up on.
type wheelArea struct {
	widget.BaseWidget
	cal *calendar
}

func (w *wheelArea) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(w.cal.root) }

// wheelStep is how much wheel movement turns one page. A mouse wheel notch
// is 25 in Fyne's driver on Linux and Windows (10 on macOS); a touchpad sends
// many small steps that add up. Each turn drops the rest, so one notch is
// always exactly one page.
const wheelStep = 20

func (w *wheelArea) Scrolled(e *fyne.ScrollEvent) {
	c := w.cal
	dy := e.Scrolled.DY
	if (c.scroll > 0 && dy < 0) || (c.scroll < 0 && dy > 0) {
		c.scroll = 0 // a change of direction starts afresh
	}
	c.scroll += dy
	switch {
	case c.scroll >= wheelStep:
		c.scroll = 0
		c.app.turn(-1)
	case c.scroll <= -wheelStep:
		c.scroll = 0
		c.app.turn(1)
	}
}

// A swipe to the left or right turns a week or a month, the phone's
// counterpart to the wheel. It turns as soon as the finger has gone far
// enough sideways, once per swipe; a mostly upright movement turns nothing.
// Day cells only take taps, so a drag that starts on one comes here.
func (w *wheelArea) Dragged(e *fyne.DragEvent) {
	c := w.cal
	c.swipe.DX += e.Dragged.DX
	c.swipe.DY += e.Dragged.DY
	dx, dy := c.swipe.DX, c.swipe.DY
	if c.swiped || abs32(dx) < swipeStep(w.Size().Width) || abs32(dx) < 2*abs32(dy) {
		return
	}
	c.swiped = true
	if dx < 0 {
		c.app.turn(1) // the finger pulls the next page in from the right
	} else {
		c.app.turn(-1)
	}
}

func (w *wheelArea) DragEnd() {
	w.cal.swipe = fyne.Delta{}
	w.cal.swiped = false
}

// swipeStep is how far a finger goes sideways to turn a page: a sixth of the
// calendar's width, at least 40.
func swipeStep(width float32) float32 {
	return max(40, width/6)
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// days is the range shown: the week of the anchor, or every week touching
// the anchor's month, Monday to Sunday.
func (c *calendar) days() (first, last model.Day) {
	a := c.app.anchor
	if !c.app.month {
		first = a.Monday()
		return first, first.AddDays(6)
	}
	t := a.Time()
	start := model.DayOf(t.AddDate(0, 0, 1-t.Day()))
	end := model.DayOf(start.Time().AddDate(0, 1, -1))
	return start.Monday(), end.Monday().AddDays(6)
}

func (c *calendar) refresh() {
	first, last := c.days()
	c.cells = c.cells[:0]
	var objs []fyne.CanvasObject
	if c.app.month {
		for _, w := range lang.WeekOrder {
			l := widget.NewLabelWithStyle(lang.WeekdayShort(w), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
			objs = append(objs, l)
		}
	}
	for d := first; d <= last; d = d.AddDays(1) {
		cell := newDayCell(c.app, d)
		c.cells = append(c.cells, cell)
		objs = append(objs, cell)
	}
	var grid *fyne.Container
	if c.app.month {
		// The header row stays as high as its labels; the weeks share the rest.
		header := container.NewGridWithColumns(7, objs[:7]...)
		weeks := container.NewGridWithColumns(7, objs[7:]...)
		grid = container.NewBorder(header, nil, nil, nil, weeks)
	} else {
		grid = container.NewGridWithColumns(7, objs...)
	}
	c.root.Objects = []fyne.CanvasObject{grid}
	c.root.Refresh()
}

func (c *calendar) targets() []dropTarget {
	out := make([]dropTarget, len(c.cells))
	for i, cell := range c.cells {
		out[i] = cell
	}
	return out
}

// period is the heading above the calendar: "23–29 November 2026" or
// "November 2026".
func (c *calendar) period() string {
	if c.app.month {
		return lang.MonthAndYear(c.app.anchor)
	}
	return lang.Week(c.days())
}

// dayCell is one day in the calendar.
//
// Its lines are plain canvas texts, not labels: a label carries padding
// meant for a form, and with it only the day number fitted into a month
// cell. Plain texts need their colours and their shortening done by hand
// (paint, fitLines).
type dayCell struct {
	widget.BaseWidget
	app     *App
	day     model.Day
	bg      *canvas.Rectangle
	frame   *canvas.Rectangle
	lines   []cellLine // the day's heading first, "+n more" last
	content *fyne.Container
	hovered bool
}

type lineKind int

const (
	lineHead lineKind = iota
	lineOpen
	lineCarried
	lineDone
	lineVirtual
	lineMore
)

type cellLine struct {
	text *canvas.Text
	full string
	kind lineKind
	// icon marks a series or a done todo. An image, not a character such
	// as ⟳ or ✓: Fyne's own fonts have neither, and on a phone no system
	// font steps in, so the line showed a replacement character instead.
	icon fyne.Resource
	img  *canvas.Image
	// urgency of the todo (Item.Urgency): 1 red text, 2 black text on a
	// red band (bg).
	urgency int
	bg      *canvas.Rectangle
}

func newDayCell(a *App, d model.Day) *dayCell {
	c := &dayCell{app: a, day: d, bg: canvas.NewRectangle(nil), frame: canvas.NewRectangle(color.Transparent)}
	c.bg.CornerRadius = 4
	c.frame.CornerRadius = 4
	c.fill()
	c.ExtendBaseWidget(c)
	return c
}

func (c *dayCell) fill() {
	a := c.app
	head := fmt.Sprint(c.day.Time().Day())
	if !a.month {
		head = lang.ShortDay(c.day)
	}
	c.lines = []cellLine{{full: head, kind: lineHead}}
	for _, it := range a.data.On(c.day, a.today) {
		l := cellLine{full: "• " + it.Title(), kind: lineOpen}
		if it.Series != nil {
			l.full, l.icon = it.Title(), theme.ViewRefreshIcon()
		}
		switch {
		case it.Done():
			l.full, l.icon, l.kind = it.Title(), theme.ConfirmIcon(), lineDone
		case it.Virtual():
			l.kind = lineVirtual
		case !it.Carried.IsZero():
			l.kind = lineCarried
		}
		l.urgency = it.Urgency()
		c.lines = append(c.lines, l)
	}
	c.lines = append(c.lines, cellLine{kind: lineMore})

	var objs []fyne.CanvasObject
	for i := range c.lines {
		if c.lines[i].urgency == 2 {
			bg := canvas.NewRectangle(color.Transparent)
			bg.CornerRadius = 2
			c.lines[i].bg = bg
			objs = append(objs, bg) // before the text: drawn beneath it
		}
		if c.lines[i].icon != nil {
			img := canvas.NewImageFromResource(c.lines[i].icon)
			img.FillMode = canvas.ImageFillContain
			c.lines[i].img = img
			objs = append(objs, img)
		}
		t := canvas.NewText(c.lines[i].full, nil)
		t.TextSize = theme.CaptionTextSize() + 1
		switch c.lines[i].kind {
		case lineHead:
			t.TextSize = theme.TextSize()
			t.TextStyle.Bold = c.day == a.today
		case lineVirtual:
			t.TextStyle.Italic = true
		}
		c.lines[i].text = t
		objs = append(objs, t)
	}
	c.content = container.New(&fitLines{cell: c}, objs...)
	c.paint()
}

// paint sets the colours: the selected day highlighted, today framed, days
// outside the shown month faded, a day under a dragged todo lit up. Colours
// are fetched on every refresh (cellRenderer): taken once they could belong
// to the wrong theme variant, as the cells are made before the window knows
// whether the desktop is light or dark.
func (c *dayCell) paint() {
	a := c.app
	outside := a.month && c.day.Time().Month() != a.anchor.Time().Month()
	bg := theme.Color(theme.ColorNameInputBackground)
	if outside {
		bg = theme.Color(theme.ColorNameBackground)
	}
	if c.day == a.selected {
		bg = theme.Color(theme.ColorNameSelection)
	}
	if c.hovered {
		r, g, b, _ := theme.Color(theme.ColorNamePrimary).RGBA()
		bg = color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0x80}
	}
	c.bg.FillColor = bg
	c.frame.StrokeWidth = 0
	if c.day == a.today {
		c.frame.StrokeColor = theme.Color(theme.ColorNamePrimary)
		c.frame.StrokeWidth = 2
	}
	for _, l := range c.lines {
		name := theme.ColorNameForeground
		switch l.kind {
		case lineHead:
			if c.day == a.today {
				name = theme.ColorNamePrimary
			} else if outside {
				name = theme.ColorNamePlaceHolder
			}
		case lineCarried:
			name = theme.ColorNameWarning
		case lineVirtual, lineMore:
			name = theme.ColorNamePlaceHolder
		}
		switch l.urgency {
		case 1:
			name = theme.ColorNameError
		case 2:
			name = colorBlack
			l.bg.FillColor = theme.Color(theme.ColorNameError)
			l.bg.Refresh()
		}
		l.text.Color = theme.Color(name)
		l.text.Refresh()
		if l.img != nil {
			l.img.Resource = theme.NewColoredResource(l.icon, name)
			l.img.Refresh()
		}
	}
	c.bg.Refresh()
	c.frame.Refresh()
}

func (c *dayCell) CreateRenderer() fyne.WidgetRenderer {
	return &cellRenderer{WidgetRenderer: widget.NewSimpleRenderer(container.NewStack(c.bg, c.frame, c.content)), cell: c}
}

type cellRenderer struct {
	fyne.WidgetRenderer
	cell *dayCell
}

func (r *cellRenderer) Refresh() {
	r.cell.paint()
	r.WidgetRenderer.Refresh()
}

// Tapped selects the day. The cell has no DoubleTapped on purpose: with it,
// Fyne holds every single click back for 300 ms to see whether a second one
// follows, and selecting a day must be immediate.
func (c *dayCell) Tapped(*fyne.PointEvent) { c.app.selectDay(c.day) }

func (c *dayCell) over(abs fyne.Position, items []model.Item) bool {
	ok := c.day >= c.app.today && anyOpen(items) && inside(c, abs)
	if ok != c.hovered {
		c.hovered = ok
		c.paint()
	}
	return ok
}

func (c *dayCell) leave() {
	if c.hovered {
		c.hovered = false
		c.paint()
	}
}

func (c *dayCell) drop(items []model.Item) { c.app.move(items, c.day) }

// fitLines stacks a cell's lines from the top, shortens each to the width,
// and shows only as many as fit; the last line then says how many are
// hidden. Fyne does not clip, so lines that do not fit must be hidden, or
// they would spill into the next row. The minimum size is small on purpose:
// a full day must not make the whole calendar taller.
type fitLines struct{ cell *dayCell }

const cellPad = 4

func (*fitLines) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(40, 40) }

func (f *fitLines) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	lines := f.cell.lines
	more := lines[len(lines)-1]
	items := lines[1 : len(lines)-1]
	w := size.Width - 2*cellPad
	lineH := func(l cellLine) float32 { return l.text.MinSize().Height }

	place := func(l cellLine, y float32) float32 {
		x, tw := float32(cellPad), w
		if l.bg != nil {
			l.bg.Move(fyne.NewPos(cellPad-2, y))
			l.bg.Resize(fyne.NewSize(w+4, lineH(l)))
			l.bg.Show()
		}
		if l.img != nil {
			// The icon takes the place a "• " takes on other lines.
			s := lineH(l) * 0.75
			l.img.Move(fyne.NewPos(x, y+(lineH(l)-s)/2))
			l.img.Resize(fyne.NewSize(s, s))
			l.img.Show()
			x += s + 3
			tw -= s + 3
		}
		l.text.Text = shorten(l.full, l.text.TextSize, l.text.TextStyle, tw)
		l.text.Move(fyne.NewPos(x, y))
		l.text.Resize(fyne.NewSize(tw, lineH(l)))
		l.text.Show()
		l.text.Refresh()
		return y + lineH(l)
	}

	y := place(lines[0], cellPad) + 2
	bottom := size.Height - cellPad
	shown := 0
	for i, l := range items {
		need := lineH(l)
		if i < len(items)-1 {
			need += lineH(more) // keep room for "+n more"
		}
		if y+need > bottom {
			break
		}
		y = place(l, y)
		shown++
	}
	for _, l := range items[shown:] {
		l.text.Hide()
		if l.img != nil {
			l.img.Hide()
		}
		if l.bg != nil {
			l.bg.Hide()
		}
	}
	if hidden := len(items) - shown; hidden > 0 {
		more.full = lang.N("calendar.more", hidden)
		f.cell.lines[len(lines)-1].full = more.full
		place(more, y)
	} else {
		more.text.Hide()
	}
}

// shorten cuts text to a width, ending it with "…".
func shorten(s string, size float32, style fyne.TextStyle, w float32) string {
	if fyne.MeasureText(s, size, style).Width <= w {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi { // the longest prefix that fits with the ellipsis
		mid := (lo + hi + 1) / 2
		if fyne.MeasureText(string(r[:mid])+"…", size, style).Width <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}
