package ui

import (
	"image/color"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
)

// dayList is the list of the selected day under the calendar: a heading, a
// field to add todos, and one row per todo.
//
// It is a plain box in a scroll container, rebuilt on every change. A day
// holds a few dozen todos at most, and a widget.List would add row recycling
// that dragging rows only complicates.
type dayList struct {
	app    *App
	sugg   *fyne.Container // what is already planned and matches the entry
	header *widget.Label
	hint   *widget.Label
	entry  *todoEntry
	rows   *fyne.Container
	scroll *container.Scroll
	flick  *flick // phone only: drag scrolling that coasts on

	// What the rows show, in order, for working out where a dragged todo
	// would land; dropAt is that place while one hovers over the list.
	items    []model.Item
	rowObjs  []fyne.CanvasObject
	dragRows []*dragRow
	dropAt   int

	// The marked todos, the day they belong to, and the row a range starts
	// from (see selectRange).
	sel    []model.Item
	selDay model.Day
	anchor *model.Item
	root   fyne.CanvasObject
}

// sameLine puts the hint beside the heading, both texts on one baseline. An
// HBox aligns them at the top, and the smaller text then hangs too high.
type sameLine struct{ header, hint *widget.Label }

// drop is how much lower the hint must sit: both labels have the same
// padding, so only the fonts' own heights differ.
func (s *sameLine) drop() float32 {
	baseline := func(size fyne.ThemeSizeName, style fyne.TextStyle) float32 {
		_, b := fyne.CurrentApp().Driver().RenderedTextSize("0", theme.Size(size), style, nil)
		return b
	}
	return baseline(s.header.SizeName, s.header.TextStyle) - baseline(theme.SizeNameText, s.hint.TextStyle)
}

func (s *sameLine) MinSize([]fyne.CanvasObject) fyne.Size {
	a, b := s.header.MinSize(), s.hint.MinSize()
	return fyne.NewSize(a.Width+theme.Padding()+b.Width, max(a.Height, s.drop()+b.Height))
}

func (s *sameLine) Layout([]fyne.CanvasObject, fyne.Size) {
	a := s.header.MinSize()
	s.header.Move(fyne.NewPos(0, 0))
	s.header.Resize(a)
	s.hint.Move(fyne.NewPos(a.Width+theme.Padding(), s.drop()))
	s.hint.Resize(s.hint.MinSize())
}

func newDayList(a *App) *dayList {
	l := &dayList{app: a}
	l.header = widget.NewLabel("")
	l.header.TextStyle.Bold = true
	l.header.SizeName = theme.SizeNameSubHeadingText
	l.hint = widget.NewLabel("")
	l.hint.Importance = widget.LowImportance

	l.entry = newTodoEntry()
	l.entry.SetPlaceHolder(lang.T("list.newTodo"))
	l.entry.OnSubmitted = func(string) { l.add() }
	l.entry.OnChanged = l.suggest
	l.sugg = container.NewVBox()
	add := widget.NewButtonWithIcon("", theme.ContentAddIcon(), l.add)
	series := widget.NewButtonWithIcon(lang.T("list.recurring"), theme.ViewRefreshIcon(), func() {
		title := strings.TrimSpace(l.entry.Text)
		l.entry.SetText("")
		a.newSeries(title)
	})
	input := container.NewBorder(nil, nil, nil, container.NewHBox(add, series), l.entry)

	l.rows = container.NewVBox()
	l.scroll = container.NewVScroll(l.rows)
	var list fyne.CanvasObject = l.scroll
	if fyne.CurrentDevice().IsMobile() {
		l.flick = newFlick(l.scroll)
		l.scroll.Content = container.NewStack(newCatcher(l.flick), l.rows)
		list = l.flick
	}
	top := container.NewVBox(container.New(&sameLine{l.header, l.hint}, l.header, l.hint), input, l.sugg)
	// The update offer (phone only) sits below the rows; hidden, it takes
	// no room.
	l.root = container.NewBorder(top, a.newUpdateButton(), nil, nil, list)
	return l
}

func (l *dayList) focusEntry() { l.app.win.Canvas().Focus(l.entry) }

func (l *dayList) add() {
	title := strings.TrimSpace(l.entry.Text)
	if title == "" {
		return
	}
	l.entry.SetText("")
	l.app.add(title)
	// The new todo is at the top; show it also when the list was scrolled.
	if l.flick != nil {
		l.flick.halt()
	}
	l.scroll.ScrollToTop()
	l.focusEntry() // for the next one, also after a tap on "+"
}

func (l *dayList) refresh() {
	a := l.app
	day := a.selected
	text := lang.LongDay(day, a.today)
	switch day {
	case a.today:
		text = lang.T("list.dayIsToday", "Day", text)
	case a.today.AddDays(1):
		text = lang.T("list.dayIsTomorrow", "Day", text)
	}
	l.header.SetText(text)

	items := a.data.On(day, a.today)
	open := 0
	for _, it := range items {
		if !it.Done() {
			open++
		}
	}
	switch {
	case day < a.today:
		l.hint.SetText(lang.N("list.done", len(items)-open))
	case len(items) == 0:
		l.hint.SetText(lang.T("list.empty"))
	default:
		l.hint.SetText(lang.T("list.counts", "Open", open, "Done", len(items)-open))
	}
	if day < a.today {
		l.entry.SetPlaceHolder(lang.T("list.newTodoToday"))
	} else {
		l.entry.SetPlaceHolder(lang.T("list.newTodo"))
	}

	// A selection belongs to its day; on the same day it outlives changes
	// (a tick, a new todo) as far as its todos are still shown.
	if day != l.selDay {
		l.clearSelection()
		l.selDay = day
		if l.flick != nil {
			l.flick.halt()
		}
	}
	l.sel = slices.DeleteFunc(l.sel, func(x model.Item) bool { return !containsItem(items, x) })
	if l.anchor != nil && !containsItem(items, *l.anchor) {
		l.anchor = nil
	}

	objs := make([]fyne.CanvasObject, 0, len(items))
	l.dragRows = l.dragRows[:0]
	for i, it := range items {
		objs = append(objs, l.row(i, it))
	}
	l.items, l.rowObjs = items, objs
	l.rows.Objects = objs
	l.rows.Refresh()
	l.paintSelection()
}

// row is one todo: the check box, by which it is also picked up and
// dragged, and beside it the todo itself.
func (l *dayList) row(i int, it model.Item) fyne.CanvasObject {
	a := l.app
	var body *dragRow
	check := widget.NewCheck("", nil)
	check.SetChecked(it.Done())
	check.OnChanged = func(on bool) {
		if on {
			a.ticked(check, body)
		}
		a.setDone(it, on)
	}

	title := widget.NewLabel(it.Title())
	title.Truncation = fyne.TextTruncateEllipsis
	if it.Virtual() {
		title.Importance = widget.LowImportance
		title.TextStyle.Italic = true
	}
	urgency := it.Urgency()
	if urgency == 1 {
		title.Importance = widget.DangerImportance
	}
	var right []fyne.CanvasObject
	if it.Series != nil {
		// An icon, not "⟳": Fyne's fonts lack that character (see cellLine).
		right = append(right, widget.NewIcon(theme.NewColoredResource(theme.ViewRefreshIcon(), theme.ColorNamePlaceHolder)))
	}
	if !it.Carried.IsZero() {
		since := widget.NewLabel(lang.T("list.since", "Day", lang.ShortDay(it.Carried)))
		since.Importance = widget.WarningImportance
		if urgency == 2 {
			since.Importance = widget.MediumImportance // black, like the title
		}
		right = append(right, since)
	}
	var content fyne.CanvasObject = container.NewBorder(nil, nil, nil, container.NewHBox(right...), title)
	if urgency == 2 {
		// Black on the red row in either theme variant; a label takes its
		// colour from the theme only, so the row gets a theme of its own.
		content = container.NewThemeOverride(content, textColor{newAppTheme(), color.Black})
	}
	body = newDragRow(l, i, it, title, content)
	l.dragRows = append(l.dragRows, body)
	return container.NewBorder(nil, nil, newGrip(l, it, check), nil, body)
}

// --- selection ------------------------------------------------------------
//
// Shift and a click marks a todo; shift and a click on another marks
// everything from the first to it. Shift and dragging marks the rows the
// pointer passes over. Dragging a marked todo without shift then carries all
// marked ones. A click on an unmarked todo, another day or Escape drops the
// selection, and so does every action done with it.

func (l *dayList) selected(it model.Item) bool { return containsItem(l.sel, it) }

func (l *dayList) clearSelection() { l.sel, l.anchor = nil, nil }

// selectRange marks the rows from the anchor to row i; without an anchor
// row i becomes it.
func (l *dayList) selectRange(i int) {
	if l.anchor == nil {
		it := l.items[i]
		l.anchor = &it
	}
	from := slices.IndexFunc(l.items, func(x model.Item) bool { return sameItem(x, *l.anchor) })
	lo, hi := min(from, i), max(from, i)
	l.sel = slices.Clone(l.items[lo : hi+1])
	l.paintSelection()
}

// rowAt is the row under a height on the window, the nearest one above or
// below the list's ends.
func (l *dayList) rowAt(abs fyne.Position) int {
	drv := fyne.CurrentApp().Driver()
	for i, o := range l.rowObjs {
		if abs.Y < drv.AbsolutePositionForObject(o).Y+o.Size().Height {
			return i
		}
	}
	return len(l.rowObjs) - 1
}

// carried is what a drag that picked up it carries: the whole selection
// in list order if it is part of it, else that one todo alone.
func (l *dayList) carried(it model.Item) []model.Item {
	if !l.selected(it) {
		return []model.Item{it}
	}
	var out []model.Item
	for _, it := range l.items {
		if l.selected(it) {
			out = append(out, it)
		}
	}
	return out
}

func (l *dayList) paintSelection() {
	for _, r := range l.dragRows {
		c := color.Color(color.Transparent)
		if r.item.Urgency() == 2 {
			c = theme.Color(theme.ColorNameError)
		}
		if l.selected(r.item) {
			c = theme.Color(theme.ColorNameSelection)
		}
		if r.bg.FillColor != c {
			r.bg.FillColor = c
			r.bg.Refresh()
		}
	}
}

func containsItem(items []model.Item, it model.Item) bool {
	return slices.ContainsFunc(items, func(x model.Item) bool { return sameItem(x, it) })
}

func sameItem(a, b model.Item) bool {
	if a.Todo != nil || b.Todo != nil {
		return a.Todo == b.Todo
	}
	return a.Series == b.Series && a.Occurrence == b.Occurrence
}

// grip is a todo's check box and the handle it is moved by: dragged onto
// a day, onto an action zone or to another place in the list. A tap still
// ticks the box: the check takes taps, the grip around it the drag.
//
// Only the box picks a todo up. When the text did, a scroll on the phone
// that began on a long title lifted the todo, opened the action zones, and
// letting go could move it to tomorrow or delete it.
type grip struct {
	widget.BaseWidget
	list    *dayList
	item    model.Item
	check   *widget.Check
	dragged bool
}

func newGrip(l *dayList, it model.Item, check *widget.Check) *grip {
	g := &grip{list: l, item: it, check: check}
	g.ExtendBaseWidget(g)
	return g
}

func (g *grip) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(g.check) }

func (g *grip) Dragged(e *fyne.DragEvent) {
	l := g.list
	abs := absolute(g, e)
	if !g.dragged {
		g.dragged = true
		if !l.selected(g.item) {
			// Picking up another todo drops the selection, as a click on
			// its text does.
			l.clearSelection()
			l.paintSelection()
		}
		l.app.drag.start(l.carried(g.item), abs)
		return
	}
	l.app.drag.move(abs)
}

func (g *grip) DragEnd() {
	if g.dragged {
		g.dragged = false
		g.list.app.drag.end()
	}
}

// dragRow is a todo's text: with shift, clicked or dragged to select; on
// the phone a drag over it scrolls the list. A double click edits it.
//
// It has no Tapped on purpose: a widget with both waits 300 ms after each
// click to tell a double click apart. Clicks are seen in MouseDown instead,
// which comes at once and carries the shift key.
type dragRow struct {
	widget.BaseWidget
	list    *dayList
	idx     int
	item    model.Item
	bg      *canvas.Rectangle
	title   *widget.Label
	content fyne.CanvasObject

	shift     bool // shift was held when the button went down
	dragged   bool // a drag is under way
	moved     bool // the press turned into a drag
	selecting bool // the drag marks rows
	scrolling bool // a touch drag: it scrolls the list
}

func newDragRow(l *dayList, i int, it model.Item, title *widget.Label, content fyne.CanvasObject) *dragRow {
	r := &dragRow{list: l, idx: i, item: it, title: title, content: content, bg: canvas.NewRectangle(color.Transparent)}
	r.bg.CornerRadius = 4
	r.ExtendBaseWidget(r)
	return r
}

func (r *dragRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.bg, r.content))
}

func (r *dragRow) MouseDown(e *desktop.MouseEvent) {
	if e.Button != desktop.MouseButtonPrimary {
		return
	}
	l := r.list
	r.shift = e.Modifier&fyne.KeyModifierShift != 0
	r.moved = false
	switch {
	case r.shift:
		l.selectRange(r.idx)
	case !l.selected(r.item):
		l.clearSelection()
		l.paintSelection()
	}
}

// MouseUp: a plain click on a marked todo, not a drag, drops the selection.
func (r *dragRow) MouseUp(e *desktop.MouseEvent) {
	if e.Button == desktop.MouseButtonPrimary && !r.shift && !r.moved && r.list.selected(r.item) {
		r.list.clearSelection()
		r.list.paintSelection()
	}
}

// Dragged without shift does nothing on the desktop: todos move by their
// check box (grip).
func (r *dragRow) Dragged(e *fyne.DragEvent) {
	if !r.dragged {
		r.dragged, r.moved = true, true
		r.selecting = r.shift
		r.scrolling = !r.selecting && fyne.CurrentDevice().IsMobile()
	}
	switch {
	case r.scrolling:
		r.list.flick.Dragged(e)
	case r.selecting:
		r.list.selectRange(r.list.rowAt(absolute(r, e)))
	}
}

// absolute is the pointer's place on the window. Fyne's touch driver
// leaves AbsolutePosition empty while the finger moves (it sets it only on
// the last event), so it is worked out from the dragged object's place.
func absolute(o fyne.CanvasObject, e *fyne.DragEvent) fyne.Position {
	if !e.AbsolutePosition.IsZero() {
		return e.AbsolutePosition
	}
	return fyne.CurrentApp().Driver().AbsolutePositionForObject(o).Add(e.Position)
}

func (r *dragRow) DragEnd() {
	r.dragged = false
	if r.scrolling {
		r.scrolling = false
		r.list.flick.DragEnd()
	}
	r.selecting = false
}

func (r *dragRow) DoubleTapped(*fyne.PointEvent) {
	if !r.shift {
		r.list.app.edit(r.item)
	}
}

// The list is a drop target too: todos dragged within it change their place
// among the open todos of the day. Done todos stay at the bottom in the
// order they were done, and future days of a series are not real todos yet,
// so neither takes part.

func (l *dayList) over(abs fyne.Position, items []model.Item) bool {
	if !anyOpen(items) || !inside(l.scroll, abs) {
		l.app.drag.hideLine()
		return false
	}
	drv := fyne.CurrentApp().Driver()
	at := drv.AbsolutePositionForObject(l.scroll)
	idx := 0
	lineY := at.Y + theme.Padding()
	found := false
	for i, x := range l.items {
		if x.Done() || x.Virtual() || containsItem(items, x) {
			continue
		}
		pos := drv.AbsolutePositionForObject(l.rowObjs[i])
		h := l.rowObjs[i].Size().Height
		if abs.Y < pos.Y+h/2 {
			lineY, found = pos.Y, true
			break
		}
		idx++
		lineY = pos.Y + h + theme.Padding()
	}
	if found && idx > 0 {
		lineY -= theme.Padding() / 2 // between two rows, not on the lower one
	}
	l.dropAt = idx
	w := l.scroll.Size().Width - l.app.drag.zoneWidth()
	l.app.drag.showLine(fyne.NewPos(at.X, lineY), w)
	return true
}

func (l *dayList) leave() { l.app.drag.hideLine() }

func (l *dayList) drop(items []model.Item) { l.app.reorder(items, l.dropAt) }

// suggestMin is how many letters it takes before suggestions show: one
// letter matches half the list.
const suggestMin = 2

// suggest shows, below the entry, what is already planned from today on
// and matches what is being typed, so a duplicate is noticed before it is
// made. Only open todos and running series: done ones are no duplicates.
// It sits in the layout rather than in a pop-up, so the entry keeps the
// focus (and the phone its keyboard). A tap goes to that day and drops
// what was typed: the todo is there already.
func (l *dayList) suggest(text string) {
	l.sugg.RemoveAll()
	if len([]rune(strings.TrimSpace(text))) >= suggestMin {
		a := l.app
		for _, m := range a.data.Matches(text, a.today, 5) {
			label := m.Title + "  ·  " + lang.ShortDay(m.Day)
			if m.Day == a.today {
				label = m.Title + "  ·  " + lang.T("list.matchToday")
			}
			icon := theme.NavigateNextIcon()
			if m.Series {
				icon = theme.ViewRefreshIcon()
			}
			b := widget.NewButtonWithIcon(label, icon, func() {
				l.entry.SetText("")
				a.selectDay(m.Day)
			})
			b.Alignment = widget.ButtonAlignLeading
			b.Importance = widget.LowImportance
			l.sugg.Add(b)
		}
	}
	l.sugg.Refresh()
}
