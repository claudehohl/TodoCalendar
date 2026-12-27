package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
)

// undoKeep is how long the undo button stays after a change.
const undoKeep = 30 * time.Second

// undoState is the last change that can be taken back: deleting, editing,
// moving, and the changes to a series. One step only, and only until the
// next change of any kind: taking back an older change past a newer one
// would surprise more than it helps.
type undoState struct {
	last   *model.Undo
	armed  bool // remember was called; the next changed() offers it
	gen    int  // invalidates the timer of an older offer
	button *widget.Button
}

func (a *App) newUndoButton() *widget.Button {
	label := lang.T("bar.undo")
	if fyne.CurrentDevice().IsMobile() {
		label = "" // the bar is narrow on a phone; the arrow says it
	}
	a.undo.button = widget.NewButtonWithIcon(label, theme.ContentUndoIcon(), a.undoLast)
	if a.undo.last == nil { // else the window is rebuilt for another language
		a.undo.button.Hide()
	}
	return a.undo.button
}

// remember is called by an action just before it changes these records.
func (a *App) remember(todos []*model.Todo, series []*model.Series) {
	a.undo.last = model.Remember(todos, series)
	a.undo.armed = true
}

// offerUndo runs on every change: after a remembered action it shows the
// button, after any other change it takes the button away.
func (a *App) offerUndo() {
	a.undo.gen++
	if !a.undo.armed {
		a.undo.last = nil
		a.undo.button.Hide()
		return
	}
	a.undo.armed = false
	a.undo.button.Show()
	gen := a.undo.gen
	time.AfterFunc(undoKeep, func() {
		fyne.Do(func() {
			if a.undo.gen == gen {
				a.undo.last = nil
				a.undo.button.Hide()
			}
		})
	})
}

func (a *App) undoLast() {
	if a.undo.last == nil {
		return
	}
	a.data.Revert(a.undo.last, a.now())
	a.undo.last = nil
	a.list.clearSelection()
	a.changed() // takes the button away: the undo is used up
}

// instances are the stored todos of a series, the ones a change to the
// series may touch.
func (a *App) instances(s *model.Series) []*model.Todo {
	var out []*model.Todo
	for _, t := range a.data.Todos {
		if t.Series != nil && *t.Series == s.ID {
			out = append(out, t)
		}
	}
	return out
}
