package ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
)

// edit changes a todo's title. For a day of a series it changes the
// series: title, rule, end.
func (a *App) edit(it model.Item) {
	if it.Series != nil {
		a.editSeries(it.Series)
		return
	}
	title := widget.NewEntry()
	title.SetText(it.Title())
	cursorToEnd(title)
	var d *dialog.CustomDialog
	save := func() {
		if t := strings.TrimSpace(title.Text); t != "" && t != it.Todo.Title {
			a.remember([]*model.Todo{it.Todo}, nil)
			it.Todo.Edit(t, a.now())
			a.changed()
		}
		d.Hide()
	}
	title.OnSubmitted = func(string) { save() }
	ok := widget.NewButton(lang.T("button.save"), save)
	ok.Importance = widget.HighImportance
	cancel := widget.NewButton(lang.T("button.cancel"), func() { d.Hide() })
	d = dialog.NewCustomWithoutButtons(lang.T("todo.edit"), title, a.win)
	d.SetButtons([]fyne.CanvasObject{cancel, ok})
	d.Resize(fyne.NewSize(480, 0))
	d.Show()
	a.win.Canvas().Focus(title)
}

func (a *App) newSeries(title string) {
	start := a.selected
	if start < a.today {
		start = a.today
	}
	a.seriesDialog(nil, title, start)
}

func (a *App) editSeries(s *model.Series) { a.seriesDialog(s, s.Title, s.Start) }

// seriesDialog makes a new series (s nil) or changes one.
func (a *App) seriesDialog(s *model.Series, title string, start model.Day) {
	// In the order of model.Freq.
	freqLabels := []string{lang.T("series.daily"), lang.T("series.weekly"), lang.T("series.monthly"), lang.T("series.yearly")}
	units := []string{lang.T("series.unitDays"), lang.T("series.unitWeeks"), lang.T("series.unitMonths"), lang.T("series.unitYears")}
	rule := model.Rule{Freq: model.Weekly, Interval: 1, ByDay: []time.Weekday{start.Weekday()}}
	untilText := ""
	if s != nil {
		rule = s.ParsedRule()
		if !s.Until.IsZero() {
			untilText = lang.NumericDay(s.Until)
		}
	}

	titleE := widget.NewEntry()
	titleE.SetText(title)
	cursorToEnd(titleE)
	startE := widget.NewEntry()
	startE.SetText(lang.NumericDay(start))
	untilE := widget.NewEntry()
	untilE.SetText(untilText)
	untilE.SetPlaceHolder(lang.T("series.noEnd"))

	interval := widget.NewEntry()
	interval.SetText(strconv.Itoa(max(rule.Interval, 1)))
	unit := widget.NewLabel("")

	dayLabels := make([]string, 7)
	for i, w := range lang.WeekOrder {
		dayLabels[i] = lang.WeekdayShort(w)
	}
	days := widget.NewCheckGroup(dayLabels, nil)
	days.Horizontal = true
	for _, w := range rule.ByDay {
		days.Selected = append(days.Selected, lang.WeekdayShort(w))
	}
	if len(rule.ByDay) == 0 {
		days.Selected = []string{lang.WeekdayShort(start.Weekday())}
	}

	monthMode := widget.NewRadioGroup([]string{lang.T("series.onStartDay"), lang.T("series.onLastDay")}, nil)
	monthMode.Horizontal = true
	monthMode.Selected = monthMode.Options[0]
	if rule.ByMonthDay == -1 {
		monthMode.Selected = monthMode.Options[1]
	}

	daysRow := widget.NewFormItem(lang.T("series.on"), days)
	monthRow := widget.NewFormItem(lang.T("series.when"), monthMode)
	form := widget.NewForm(widget.NewFormItem(lang.T("series.title"), titleE))
	freq := widget.NewSelect(freqLabels, nil)
	form.Append(lang.T("series.repeat"), freq)
	form.Append(lang.T("series.every"), container.NewBorder(nil, nil, nil, unit, interval))
	form.AppendItem(daysRow)
	form.AppendItem(monthRow)
	form.Append(lang.T("series.start"), startE)
	form.Append(lang.T("series.end"), untilE)

	summary := widget.NewLabel("")
	summary.Importance = widget.LowImportance
	errL := widget.NewLabel("")
	errL.Importance = widget.DangerImportance
	errL.Wrapping = fyne.TextWrapWord

	// read turns the fields into a rule and days, or says what is wrong.
	read := func() (model.Rule, model.Day, model.Day, error) {
		r := model.Rule{Freq: model.Freq(slices.Index(freqLabels, freq.Selected))}
		n, err := strconv.Atoi(strings.TrimSpace(interval.Text))
		if err != nil || n < 1 {
			return r, "", "", errors.New(lang.T("series.badInterval"))
		}
		r.Interval = n
		st, err := lang.ParseDay(startE.Text)
		if err != nil {
			return r, "", "", err
		}
		var until model.Day
		if strings.TrimSpace(untilE.Text) != "" {
			if until, err = lang.ParseDay(untilE.Text); err != nil {
				return r, "", "", err
			}
			if until < st {
				return r, "", "", errors.New(lang.T("series.endBeforeStart"))
			}
		}
		switch r.Freq {
		case model.Weekly:
			for i, w := range lang.WeekOrder {
				if slices.Contains(days.Selected, dayLabels[i]) {
					r.ByDay = append(r.ByDay, w)
				}
			}
			if len(r.ByDay) == 0 {
				return r, "", "", errors.New(lang.T("series.noWeekday"))
			}
		case model.Monthly:
			if monthMode.Selected == monthMode.Options[1] {
				r.ByMonthDay = -1
			}
		}
		// Through the text form and back, so only what can be stored is used.
		r, err = model.ParseRule(r.String())
		return r, st, until, err
	}

	update := func() {
		f := model.Freq(slices.Index(freqLabels, freq.Selected))
		unit.SetText(units[f])
		// A form cannot hide a row, so the row stays and loses its label.
		showRow(daysRow, lang.T("series.on"), f == model.Weekly)
		showRow(monthRow, lang.T("series.when"), f == model.Monthly)
		form.Refresh()
		r, st, until, err := read()
		if err != nil {
			summary.SetText("")
			errL.SetText(err.Error())
			return
		}
		errL.SetText("")
		text := lang.T("rule.from", "Rule", lang.DescribeRule(r, st), "Start", lang.NumericDay(st))
		if !until.IsZero() {
			text = lang.T("rule.fromUntil", "Rule", lang.DescribeRule(r, st), "Start", lang.NumericDay(st), "End", lang.NumericDay(until))
		}
		if next := r.Between(st, max(st, a.today), a.today.AddDays(400)); len(next) > 0 {
			text += "\n" + lang.T("rule.next", "Day", lang.ShortDay(next[0]))
		}
		summary.SetText(text)
	}
	freq.OnChanged = func(string) { update() }
	days.OnChanged = func([]string) { update() }
	monthMode.OnChanged = func(string) { update() }
	for _, e := range []*widget.Entry{interval, startE, untilE} {
		e.OnChanged = func(string) { update() }
	}
	freq.SetSelectedIndex(int(rule.Freq)) // runs update once

	heading := lang.T("series.new")
	if s != nil {
		heading = lang.T("series.edit")
	}
	var d *dialog.CustomDialog
	save := widget.NewButton(lang.T("button.save"), func() {
		r, st, until, err := read()
		t := strings.TrimSpace(titleE.Text)
		if err == nil && t == "" {
			err = errors.New(lang.T("series.noTitle"))
		}
		if err != nil {
			errL.SetText(err.Error())
			return
		}
		d.Hide()
		if s == nil {
			a.data.AddSeries(t, r, st, until, a.now())
		} else {
			a.remember(a.instances(s), []*model.Series{s})
			a.data.EditSeries(s, t, r, st, until, a.now())
		}
		a.data.Generate(a.today, a.now())
		a.changed()
	})
	save.Importance = widget.HighImportance
	cancel := widget.NewButton(lang.T("button.cancel"), func() { d.Hide() })
	content := container.NewVBox(form, summary, errL)
	d = dialog.NewCustomWithoutButtons(heading, content, a.win)
	buttons := []fyne.CanvasObject{cancel}
	if s != nil {
		// What the row menu used to offer, now that rows have no menu.
		if n := a.openOfSeries(s); n > 1 {
			buttons = append(buttons, widget.NewButton(lang.N("series.tickAll", n), func() {
				d.Hide()
				a.doneAll(s)
			}))
		}
		if s.Until.IsZero() || s.Until > a.today {
			end := widget.NewButton(lang.T("series.stop"), func() {
				d.Hide()
				a.endSeries(s)
			})
			end.Importance = widget.DangerImportance
			buttons = append(buttons, end)
		}
	}
	d.SetButtons(append(buttons, save))
	d.Resize(fyne.NewSize(620, 0))
	d.Show()
	a.win.Canvas().Focus(titleE)
}

func showRow(it *widget.FormItem, label string, on bool) {
	if on {
		it.Text = label
		it.Widget.Show()
	} else {
		it.Text = ""
		it.Widget.Hide()
	}
}

// showError and showInfo stand in for dialog.ShowError and
// dialog.ShowInformation, whose texts follow the system's language and not
// the one chosen here.
func (a *App) showError(err error) {
	// Errors begin in lower case, to be wrapped in others.
	text := []rune(err.Error())
	if len(text) > 0 {
		text[0] = unicode.ToUpper(text[0])
	}
	a.showInfo(lang.T("error.title"), string(text))
}

func (a *App) showInfo(title, text string) {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(title, lang.T("button.ok"), l, a.win)
	d.Resize(fyne.NewSize(max(280, min(480, a.win.Canvas().Size().Width*0.9)), 0))
	d.Show()
}
