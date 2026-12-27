package ui

// openWindow: a phone's app fills the screen.
func (a *App) openWindow() { a.win.Show() }

func (f *frame) now() (place, bool) { return place{}, false }
