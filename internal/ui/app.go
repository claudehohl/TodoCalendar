// Package ui is the Fyne window: a calendar (week or month) above the list
// of the selected day.
package ui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
	"todocalendar/internal/store"
)

type App struct {
	fapp  fyne.App
	win   fyne.Window
	store store.Store
	data  *model.Data

	// fixedToday pins "today" for trying the app (-today); empty means the
	// real day, followed across midnight.
	fixedToday model.Day
	today      model.Day

	selected model.Day // the day the list shows
	anchor   model.Day // a day in the week or month the calendar shows
	month    bool

	cal    *calendar
	list   *dayList
	drag   *dragLayer
	juice  *juiceLayer
	period *widget.Label
	weekB  *widget.Button
	monthB *widget.Button
	split  *container.Split
	frame  *frame // nil on a phone

	sync syncState
	undo undoState
	upd  updateState
	// stale is set when data came from the other device during a drag:
	// the list is rebuilt once the drag ends.
	stale bool
}

// New builds the window. fixedToday may be empty.
func New(fapp fyne.App, st store.Store, data *model.Data, fixedToday model.Day) *App {
	LoadLanguage(fapp)
	fapp.Settings().SetTheme(newAppTheme())
	a := &App{fapp: fapp, store: st, data: data, fixedToday: fixedToday}
	a.today = a.currentDay()
	a.selected, a.anchor = a.today, a.today
	a.month = fapp.Preferences().Bool("month")
	if a.data.Generate(a.today, a.now()) > 0 {
		a.store.Save(a.data)
	}

	a.win = fapp.NewWindow("")
	a.loadSyncConfig() // after the window: it may have an error to show
	a.build(fapp.Preferences().FloatWithFallback("split", 0.5))
	if fyne.CurrentDevice().IsMobile() {
		// The phone is used for the day's list; the calendar is for
		// picking a day and needs little room.
		a.split.SetOffset(0.2)
		keepKeyboard(a.win.Canvas())
	}

	a.win.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) {
		switch e.Name {
		case fyne.KeyEscape:
			a.list.clearSelection()
			a.list.paintSelection()
		case fyne.KeyLeft:
			a.selectDay(a.selected.AddDays(-1))
		case fyne.KeyRight:
			a.selectDay(a.selected.AddDays(1))
		case fyne.KeyUp:
			a.selectDay(a.selected.AddDays(-7))
		case fyne.KeyDown:
			a.selectDay(a.selected.AddDays(7))
		}
	})
	a.win.SetCloseIntercept(func() {
		a.fapp.Preferences().SetFloat("split", a.split.Offset)
		a.quit()
	})

	a.list.focusEntry()
	go a.watchDay()
	a.startSyncClient()
	a.startUpdates()
	return a
}

// build makes everything inside the window, with the calendar taking the
// share offset of the height. It runs at the start and again when the user
// picks another language: texts are set when a widget is made, and making
// all of them anew leaves none behind in the old language.
func (a *App) build(offset float64) {
	a.win.SetTitle(lang.T("app.name"))
	a.cal = newCalendar(a)
	a.list = newDayList(a)
	a.drag = newDragLayer(func() []dropTarget { return append([]dropTarget{a.list}, a.cal.targets()...) }, func() fyne.CanvasObject { return a.list.scroll },
		// Editing is a double click on the todo, not a zone.
		newZone(lang.T("drag.tomorrow"), false, anyOpen,
			func(items []model.Item) { a.move(items, a.today.AddDays(1)) }),
		newZone(lang.T("drag.delete"), true, func([]model.Item) bool { return true }, a.remove),
	)
	a.juice = newJuiceLayer()
	a.drag.afterEnd = func() {
		if a.stale {
			a.refresh()
		}
	}

	a.period = widget.NewLabel("")
	a.period.TextStyle.Bold = true
	a.weekB = widget.NewButton(lang.T("bar.week"), func() { a.setMonth(false) })
	a.monthB = widget.NewButton(lang.T("bar.month"), func() { a.setMonth(true) })
	prev := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { a.shift(-1) })
	next := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() { a.shift(1) })
	todayB := widget.NewButton(lang.T("bar.today"), func() {
		a.selected, a.anchor = a.today, a.today
		a.refresh()
	})
	bar := container.NewBorder(nil, nil,
		container.NewHBox(todayB, a.weekB, a.monthB),
		container.NewHBox(a.newUndoButton(), a.newSyncButton()),
		container.NewCenter(container.NewHBox(prev, a.period, next)))

	a.split = container.NewVSplit(a.cal.wheel, a.list.root)
	a.split.Offset = offset
	main := container.NewBorder(container.NewVBox(bar, widget.NewSeparator()), nil, nil, nil, a.split)
	a.win.SetContent(container.NewStack(main, a.juice.root, a.drag.root))
	a.refresh()
}

func (a *App) Run() {
	a.openWindow()
	a.fapp.Run()
}

// quit writes what is pending before the program ends.
func (a *App) quit() {
	a.frame.closing()
	if err := a.store.Close(); err != nil {
		a.showError(fmt.Errorf("%s: %w", lang.T("error.save"), err))
		return
	}
	a.fapp.Quit()
}

// Quit is quit for callers outside the UI goroutine (signals).
func (a *App) Quit() { fyne.Do(a.quit) }

// ShowError shows an error from another goroutine.
func (a *App) ShowError(err error) { fyne.Do(func() { a.showError(err) }) }

func (a *App) now() time.Time { return time.Now() }

func (a *App) currentDay() model.Day {
	if a.fixedToday != "" {
		return a.fixedToday
	}
	return model.Today()
}

// watchDay notices midnight (or a machine waking up on another day): then
// series make their new instances and open todos move on to the new today.
func (a *App) watchDay() {
	if a.fixedToday != "" {
		return
	}
	for range time.Tick(20 * time.Second) {
		day := model.Today()
		fyne.Do(func() {
			if day == a.today {
				return
			}
			old := a.today
			a.today = day
			if a.selected == old {
				a.selected = day
			}
			if a.anchor == old {
				a.anchor = day
			}
			a.data.Generate(day, a.now())
			a.changed()
		})
	}
}

// changed saves and redraws after any change to the data.
func (a *App) changed() {
	a.store.Save(a.data)
	a.offerUndo()
	a.refresh()
	a.bumpRev()
	a.syncSoon()
}

func (a *App) refresh() {
	a.stale = false
	a.weekB.Importance, a.monthB.Importance = widget.MediumImportance, widget.MediumImportance
	if a.month {
		a.monthB.Importance = widget.HighImportance
	} else {
		a.weekB.Importance = widget.HighImportance
	}
	a.weekB.Refresh()
	a.monthB.Refresh()
	a.cal.refresh()
	a.period.SetText(a.cal.period())
	a.list.refresh()
}

func (a *App) setMonth(m bool) {
	a.month = m
	a.anchor = a.selected
	a.fapp.Preferences().SetBool("month", m)
	a.refresh()
}

// shift goes a week or a month back or forward. The selection follows, so
// the list below always belongs to what is shown.
func (a *App) shift(dir int) {
	if a.month {
		t := a.anchor.Time()
		first := t.AddDate(0, dir, 1-t.Day())
		a.anchor = model.DayOf(first)
		a.selected = a.anchor
		if a.today.Time().Year() == first.Year() && a.today.Time().Month() == first.Month() {
			a.selected = a.today
		}
	} else {
		a.anchor = a.anchor.AddDays(7 * dir)
		a.selected = a.selected.AddDays(7 * dir)
	}
	a.refresh()
}

// turn is the scroll wheel over the calendar. While a todo is dragged only
// the calendar turns: the list keeps its day, and with it the row being
// dragged.
func (a *App) turn(dir int) {
	if !a.drag.active {
		a.shift(dir)
		return
	}
	if a.month {
		t := a.anchor.Time()
		a.anchor = model.DayOf(t.AddDate(0, dir, 1-t.Day()))
	} else {
		a.anchor = a.anchor.AddDays(7 * dir)
	}
	a.cal.refresh()
	a.period.SetText(a.cal.period())
	a.drag.again()
}

func (a *App) selectDay(d model.Day) {
	a.list.clearSelection()
	a.selected = d
	first, last := a.cal.days()
	inMonth := a.month && d.Time().Month() == a.anchor.Time().Month()
	if (a.month && !inMonth) || (!a.month && (d < first || d > last)) {
		a.anchor = d
	}
	a.refresh()
}

// --- actions --------------------------------------------------------------

// add puts a new todo on the selected day; on a past day it goes to today,
// where it would show anyway.
func (a *App) add(title string) {
	day := a.selected
	if day < a.today {
		day = a.today
	}
	a.data.Add(title, day, a.now())
	a.changed()
}

// setDone ticks a todo off or opens it again. Ticked off, the todo slides
// to its new place (juice.go) instead of jumping there.
func (a *App) setDone(it model.Item, done bool) {
	t := a.data.Real(it, a.now())
	t.SetDone(done, a.today, a.now())
	if !done {
		a.changed()
		return
	}
	// Before the rebuild: Fyne knows where an object is only once it has
	// been drawn, and the new cells and rows start where the old ones are.
	a.dayDone()
	old := a.list.places()
	a.changed()
	a.list.slide(old, slideWait)
}

// anyOpen says whether there is something to move among the items: done
// todos stay on the day they were done.
func anyOpen(items []model.Item) bool {
	for _, it := range items {
		if !it.Done() {
			return true
		}
	}
	return false
}

// move plans the open ones among the items for another day.
func (a *App) move(items []model.Item, to model.Day) {
	if to < a.today {
		a.showInfo(lang.T("move.title"), lang.T("move.past"))
		return
	}
	var moving []*model.Todo
	for _, it := range items {
		if it.Done() || (it.Todo != nil && it.Todo.Date == to) {
			continue
		}
		moving = append(moving, a.data.Real(it, a.now()))
	}
	a.remember(moving, nil)
	for _, t := range moving {
		if err := t.Move(to, a.today, a.now()); err != nil {
			a.showError(err)
			break
		}
	}
	a.list.clearSelection()
	a.changed()
}

// reorder moves the open ones among the items to another place in the
// selected day's list, keeping their order.
func (a *App) reorder(items []model.Item, to int) {
	var moved []*model.Todo
	for _, it := range items {
		if !it.Done() {
			moved = append(moved, a.data.Real(it, a.now()))
		}
	}
	a.data.Reorder(a.selected, a.today, moved, to, a.now())
	a.list.clearSelection()
	a.changed()
}

// remove deletes todos without asking: dropping them on the zone is the
// decision. Of a series only that one day goes; the series stays.
func (a *App) remove(items []model.Item) {
	var todos []*model.Todo
	for _, it := range items {
		todos = append(todos, a.data.Real(it, a.now()))
	}
	a.remember(todos, nil)
	for _, t := range todos {
		t.Delete(a.now())
	}
	a.list.clearSelection()
	a.changed()
}

func (a *App) openOfSeries(s *model.Series) int {
	n := 0
	for _, t := range a.data.Todos {
		if t.Series != nil && *t.Series == s.ID && !t.IsDone() && !t.Deleted && t.Date <= a.today {
			n++
		}
	}
	return n
}

func (a *App) doneAll(s *model.Series) {
	a.remember(a.instances(s), []*model.Series{s})
	a.data.DoneAll(s, a.today, a.now())
	a.changed()
}

func (a *App) endSeries(s *model.Series) {
	d := dialog.NewConfirm(lang.T("series.stop"), lang.T("series.stopQuestion", "Title", s.Title), func(ok bool) {
		if ok {
			a.remember(nil, []*model.Series{s})
			s.End(a.today, a.now())
			a.changed()
		}
	}, a.win)
	d.SetConfirmText(lang.T("series.stop"))
	d.SetDismissText(lang.T("button.cancel"))
	d.Show()
}
