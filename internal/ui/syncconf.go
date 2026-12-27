package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"todocalendar/internal/lang"
	"todocalendar/internal/store"
)

// syncConfig is what pairing stores: this server's key on the PC, the
// partner's addresses and key on the phone.
//
// It lives in a file of its own (sync.json in the app's storage) rather
// than in Fyne's preferences. Fyne writes preferences.json by truncating
// it and then writing; on Android that save also runs when the activity is
// destroyed, and a process killed in between (swiped away) left an empty
// file, which Fyne then reads as no preferences at all: the pairing was
// gone. This file is written beside-and-rename, like the data.
type syncConfig struct {
	ServerKey string `json:"serverKey,omitempty"`
	PeerAddr  string `json:"peerAddr,omitempty"`
	PeerKey   string `json:"peerKey,omitempty"`
}

func (a *App) syncConfigPath() string {
	return filepath.Join(a.fapp.Storage().RootURI().Path(), "sync.json")
}

// loadSyncConfig reads sync.json; without one this device is not paired yet.
// An unreadable file (written atomically, so not from a crash) is reported
// and left alone: the user may still repair it, and with it the key that the
// phone knows (see Serve).
func (a *App) loadSyncConfig() {
	path := a.syncConfigPath()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		var cfg syncConfig
		if err = json.Unmarshal(b, &cfg); err == nil {
			a.sync.cfg = cfg
			return
		}
		err = fmt.Errorf("%s: %w", path, err)
	}
	a.sync.cfgUnreadable = true
	a.ShowError(fmt.Errorf("%s: %w", lang.T("error.syncSettingsRead"), err))
}

func (a *App) saveSyncConfig() {
	b, err := json.MarshalIndent(a.sync.cfg, "", "  ")
	if err == nil {
		err = store.WriteFile(a.syncConfigPath(), append(b, '\n'))
	}
	if err != nil {
		a.ShowError(fmt.Errorf("%s: %w", lang.T("error.syncSettingsSave"), err))
	}
}
