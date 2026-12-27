package ui

import (
	"context"
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/update"
)

// updateState is the offer of a newer package, on the phone only: the desktop
// programs do not update themselves. The app looks on start and when it comes
// to the front, at most once an hour; a newer build shows a button at the
// bottom of the day's list that downloads and installs it.
type updateState struct {
	button  *widget.Button
	info    update.Info // the newer package; Build 0 while there is none
	checked time.Time   // the last look at version.json
	looking bool        // a look at version.json is under way
	loading bool        // a download is under way
}

// updateEvery keeps the look at version.json from running on every switch
// between apps.
const updateEvery = time.Hour

// newUpdateButton is the hidden button for the bottom of the list.
func (a *App) newUpdateButton() *widget.Button {
	b := widget.NewButton("", a.installUpdate)
	b.Importance = widget.HighImportance
	b.Hide()
	a.upd.button = b
	if a.upd.info.Build != 0 { // the window is rebuilt for another language
		a.paintUpdate()
		if a.upd.loading {
			b.Disable()
			b.SetText(lang.T("update.loading"))
		}
	}
	return b
}

// startUpdates removes the package an earlier update left in Downloads and
// takes the first look for a newer one.
func (a *App) startUpdates() {
	if !update.Supported {
		return
	}
	go func() {
		if err := update.Cleanup(); err != nil {
			a.ShowError(fmt.Errorf("%s: %w", lang.T("error.updateCleanup"), err))
		}
	}()
	a.checkUpdate()
}

// checkUpdate looks for a newer package unless it looked a short while ago.
// Errors stay quiet: without network there is simply no offer.
func (a *App) checkUpdate() {
	if !update.Supported || a.upd.looking || time.Since(a.upd.checked) < updateEvery {
		return
	}
	a.upd.looking = true
	go func() {
		info, err := latestUpdate()
		fyne.Do(func() {
			a.upd.looking = false
			if err != nil {
				return
			}
			a.upd.checked = time.Now()
			a.offerUpdate(info)
		})
	}()
}

func latestUpdate() (update.Info, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return update.Latest(ctx, update.Base)
}

// offerUpdate shows the button if info is newer than the running build.
func (a *App) offerUpdate(info update.Info) {
	if info.Build <= a.fapp.Metadata().Build {
		return
	}
	a.upd.info = info
	if !a.upd.loading {
		a.paintUpdate()
	}
}

func (a *App) paintUpdate() {
	b := a.upd.button
	b.SetText(lang.T("update.install", "Build", a.upd.info.Build))
	b.Enable()
	b.Show()
}

// installUpdate downloads the offered package and starts the system
// installer. Android ends the app when it replaces it, so everything is
// written to disk first.
func (a *App) installUpdate() {
	if a.upd.loading || a.upd.info.Build == 0 {
		return
	}
	if err := a.store.Flush(); err != nil {
		a.showError(fmt.Errorf("%s: %w", lang.T("error.saveBeforeUpdate"), err))
		return
	}
	a.upd.loading = true
	a.upd.button.Disable()
	a.upd.button.SetText(lang.T("update.loading"))
	info := a.upd.info
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		last := -1
		err := update.Install(ctx, info, update.Base, func(done, total int64) {
			if total <= 0 {
				return
			}
			// One redraw per percent, not one per network read.
			if p := int(done * 100 / total); p != last {
				last = p
				fyne.Do(func() { a.upd.button.SetText(lang.T("update.loadingPercent", "Percent", p)) })
			}
		})
		fyne.Do(func() {
			a.upd.loading = false
			a.paintUpdate()
			if err != nil {
				a.showError(fmt.Errorf("%s: %w", lang.T("error.update"), err))
			}
		})
	}()
}

// updateRows show the running version and look for a newer one at once,
// past the hourly limit.
func (a *App) updateRows() []fyne.CanvasObject {
	meta := a.fapp.Metadata()
	version := func(key string, info update.Info) string {
		return lang.T(key, "Version", info.Version, "Build", info.Build, "Current", meta.Build)
	}
	running := update.Info{Version: meta.Version, Build: meta.Build}
	status := widget.NewLabel(version("update.version", running))
	status.Wrapping = fyne.TextWrapWord
	var check *widget.Button
	check = widget.NewButton(lang.T("update.check"), func() {
		check.Disable()
		status.SetText(lang.T("update.checking"))
		go func() {
			info, err := latestUpdate()
			fyne.Do(func() {
				check.Enable()
				switch {
				case err != nil:
					status.SetText(lang.T("update.checkFailed", "Error", err))
				case info.Build <= meta.Build:
					a.upd.checked = time.Now()
					status.SetText(version("update.newest", running))
				default:
					a.upd.checked = time.Now()
					a.offerUpdate(info)
					status.SetText(version("update.available", info))
				}
			})
		}()
	})
	return []fyne.CanvasObject{status, container.NewHBox(check)}
}
