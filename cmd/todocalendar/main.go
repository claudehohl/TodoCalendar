// Command todocalendar is a todo list that lives in a calendar: open todos are
// carried to today until they are done, done ones stay on the day they were
// done.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/widget"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
	"todocalendar/internal/peer"
	"todocalendar/internal/store"
	"todocalendar/internal/ui"
)

func main() {
	// The app comes first: on a phone the data file lives in the app's own
	// storage, and only the app knows where that is.
	fapp := app.NewWithID("ch.todocalendar")
	ui.LoadLanguage(fapp)
	mobile := fyne.CurrentDevice().IsMobile()
	if mobile || runtime.GOOS == "windows" {
		// Nobody sees stderr on a phone, and the Windows program has none:
		// show the error in a window.
		fail = func(err error) {
			w := fapp.NewWindow(lang.T("app.name"))
			w.SetContent(widget.NewLabel(lang.T("error.title") + ": " + err.Error()))
			w.ShowAndRun()
			os.Exit(1)
		}
	}

	def := defaultPath()
	if mobile {
		def = filepath.Join(fapp.Storage().RootURI().Path(), "todos.json")
	}
	dataPath := flag.String("data", def, "the data file (JSON)")
	todayFlag := flag.String("today", "", "pretend today is this day (YYYY-MM-DD), for trying things out")
	listenDef := fmt.Sprintf(":%d", peer.Port)
	if mobile {
		listenDef = "" // the phone is the client
	}
	listen := flag.String("listen", listenDef, `address to accept syncs on, "" for none`)
	peerAddr := flag.String("peer", "", "sync with this server (host[:port]) instead of the stored one, for trying things out")
	key := flag.String("key", "", "sync key instead of the stored one: this server's, or with -peer the other's")
	flag.Parse()

	var fixed model.Day
	if *todayFlag != "" {
		d, err := model.ParseDay(*todayFlag)
		if err != nil {
			fail(err)
		}
		fixed = d
	}

	st, err := store.Open(*dataPath)
	if errors.Is(err, store.ErrLocked) {
		fail(errors.New(lang.T("error.locked", "Path", *dataPath)))
	}
	if err != nil {
		fail(err)
	}
	data, err := st.Load()
	if err != nil {
		fail(err)
	}

	a := ui.New(fapp, st, data, fixed)
	st.OnError = func(err error) { a.ShowError(fmt.Errorf("%s: %w", lang.T("error.save"), err)) }
	if *listen != "" {
		// A failed server is no reason not to start: the todos still work.
		if err := a.Serve(*listen, *key); err != nil {
			a.ShowError(fmt.Errorf("%s: %w", lang.T("error.sync"), err))
		}
	}
	if *peerAddr != "" {
		a.SetPeer(*peerAddr, *key)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		a.Quit()
	}()

	a.Run()
	// Closing the window the normal way has written everything already;
	// this covers the app ending any other way.
	if err := st.Close(); err != nil {
		fail(err)
	}
}

// defaultPath follows XDG: $XDG_DATA_HOME/todocalendar/todos.json, or
// ~/.local/share/... when it is not set. On Windows it is
// %LOCALAPPDATA%\todocalendar\todos.json.
func defaultPath() string {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" && runtime.GOOS == "windows" {
		dir = os.Getenv("LOCALAPPDATA")
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "todocalendar", "todos.json")
}

var fail = func(err error) {
	fmt.Fprintln(os.Stderr, "todocalendar:", err)
	os.Exit(1)
}
