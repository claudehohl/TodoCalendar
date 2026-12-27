package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynelang "fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/update"
)

// prefLanguage holds the code of the chosen language, "" for the system's.
// It is a preference: losing it costs one click (see syncConfig for what
// must not get lost).
const prefLanguage = "language"

// LoadLanguage sets the language of the interface: the chosen one, or the
// system's. New calls it; the program calls it earlier if it has something
// to say before there is a window.
func LoadLanguage(fapp fyne.App) {
	code := fapp.Preferences().String(prefLanguage)
	if code == "" {
		code = fynelang.SystemLocale().String()
	}
	lang.Set(code)
}

// appSection is the part of the sync dialog about the app itself: the
// language, and on the phone the version and its updates. hide closes the
// dialog, which would stay in the old language.
func (a *App) appSection(hide func()) fyne.CanvasObject {
	langs := lang.Languages()
	names := []string{lang.T("settings.languageSystem")}
	chosen := 0
	for i, l := range langs {
		names = append(names, l.Name)
		if l.Code == a.fapp.Preferences().String(prefLanguage) {
			chosen = i + 1
		}
	}
	sel := widget.NewSelect(names, nil)
	sel.SetSelectedIndex(chosen)
	sel.OnChanged = func(string) { // set last: choosing the current one is no change
		code := ""
		if i := sel.SelectedIndex(); i > 0 {
			code = langs[i-1].Code
		}
		hide()
		a.setLanguage(code)
	}
	rows := []fyne.CanvasObject{
		widget.NewSeparator(),
		widget.NewLabelWithStyle(lang.T("settings.app"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewBorder(nil, nil, widget.NewLabel(lang.T("settings.language")), nil, sel),
	}
	if update.Supported {
		rows = append(rows, a.updateRows()...)
	}
	return container.NewVBox(rows...)
}

// setLanguage switches at once: the window is built anew around the same
// data. What was typed but not entered comes along.
func (a *App) setLanguage(code string) {
	a.fapp.Preferences().SetString(prefLanguage, code)
	LoadLanguage(a.fapp)
	if a.list.flick != nil {
		a.list.flick.halt()
	}
	typed := a.list.entry.Text
	a.build(a.split.Offset)
	a.list.entry.SetText(typed)
}
