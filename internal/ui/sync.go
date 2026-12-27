package ui

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/skip2/go-qrcode"

	"todocalendar/internal/lang"
	"todocalendar/internal/model"
	"todocalendar/internal/peer"
	"todocalendar/internal/store"
)

// syncState is the sync part of the App: the server on the desktop, the
// client on the phone (or anywhere a peer is set).
type syncState struct {
	listening string // address the server listens on, "" if none
	serverKey string
	cfg       syncConfig // what is stored in sync.json
	// cfgUnreadable: sync.json is there but cannot be read (loadSyncConfig).
	cfgUnreadable bool

	trigger chan struct{}
	timer   *time.Timer // pending sync after a change

	// overrideAddr and overrideKey come from flags (-peer, -key) and are
	// not stored, so trying things out leaves the preferences alone.
	overrideAddr, overrideKey string

	lastGood string // the peer address that answered last

	// notify counts this server's changes for the phone's /watch; nil
	// when no server runs.
	notify *peer.Notifier
	// The client side of /watch: rev is the server's change count the
	// last sync brought, wake tells watchLoop that a sync worked or the
	// app came back, paused is set while the phone app is in the
	// background, cancelWatch ends the /watch in flight.
	rev         uint64
	wake        chan struct{}
	paused      bool
	cancelWatch context.CancelFunc

	button *widget.Button
	// status makes the text for the last outcome, shown in the dialog; nil
	// before the first. A function, so it follows a change of language.
	status func() string
	ok     bool // whether the last sync worked
}

// Serve starts the sync server on addr (":8765") with the stored key, or
// with key if it is not empty (for trying things out). Errors come back at
// once: a port in use should be seen, not silently skipped.
func (a *App) Serve(addr, key string) error {
	if key != "" {
		a.sync.serverKey = key
	} else if key = a.sync.cfg.ServerKey; key == "" {
		key = peer.NewKey()
		a.sync.cfg.ServerKey = key
		// An unreadable sync.json holds the key that the phone knows. This run
		// gets a key of its own, but the file must survive.
		if !a.sync.cfgUnreadable {
			a.saveSyncConfig()
		}
	}
	if a.sync.serverKey == "" {
		a.sync.serverKey = key
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	a.sync.listening = ln.Addr().String()
	a.sync.notify = peer.NewNotifier()
	srv := &http.Server{Handler: peer.Handler(key, a.sync.notify, a.mergeFromPeer), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	a.paintSync()
	return nil
}

// SetPeer makes this run sync with addr using key, without storing them.
func (a *App) SetPeer(addr, key string) {
	a.sync.overrideAddr, a.sync.overrideKey = addr, key
	a.requestSync()
}

func (a *App) peerAddr() (string, string) {
	if a.sync.overrideAddr != "" {
		return a.sync.overrideAddr, a.sync.overrideKey
	}
	return a.sync.cfg.PeerAddr, a.sync.cfg.PeerKey
}

// mergeFromPeer runs on the server's goroutine for each request; the data
// belongs to the UI goroutine, so the work happens there.
func (a *App) mergeFromPeer(d *model.Data) ([]byte, uint64, error) {
	var out []byte
	var rev uint64
	var err error
	fyne.DoAndWait(func() {
		var changed bool
		if changed, err = a.data.Merge(d); err != nil {
			return
		}
		if changed {
			a.mergedChanges()
		}
		a.sync.status = syncedAt(time.Now())
		a.sync.ok = true
		a.paintSync()
		out = store.Marshal(a.data)
		rev = a.sync.notify.Rev()
	})
	return out, rev, err
}

// bumpRev tells the phones waiting on /watch that the data changed.
func (a *App) bumpRev() {
	if a.sync.notify != nil {
		a.sync.notify.Bump()
	}
}

// mergedChanges saves and shows what came from the other device. Not
// changed(): that would start another sync for changes the other side has.
func (a *App) mergedChanges() {
	a.data.Generate(a.today, a.now())
	a.store.Save(a.data)
	// A change from one phone is news for any other device watching.
	a.bumpRev()
	if a.drag.active {
		// Rebuilding the list now would drop the row being dragged; the
		// end of the drag catches up.
		a.stale = true
		a.cal.refresh()
		return
	}
	a.list.clearSelection()
	a.refresh()
}

// --- client ---------------------------------------------------------------

func (a *App) startSyncClient() {
	a.sync.trigger = make(chan struct{}, 1)
	a.sync.wake = make(chan struct{}, 1)
	// Fyne keeps one handler; the update check shares it.
	a.fapp.Lifecycle().SetOnEnteredForeground(func() {
		a.sync.paused = false
		a.wakeWatch()
		a.requestSync()
		a.checkUpdate()
	})
	if fyne.CurrentDevice().IsMobile() {
		// In the background Android freezes the app anyway; a /watch
		// held open then only costs battery. The desktop gets these
		// events on every change of focus, so it keeps watching.
		a.fapp.Lifecycle().SetOnExitedForeground(func() {
			a.sync.paused = true
			if a.sync.cancelWatch != nil {
				a.sync.cancelWatch()
			}
		})
	}
	go a.syncLoop()
	go a.watchLoop()
	a.requestSync()
}

// wakeWatch tells watchLoop to look again (a sync worked, the app came
// back); any goroutine may call it.
func (a *App) wakeWatch() {
	select {
	case a.sync.wake <- struct{}{}:
	default:
	}
}

// watchLoop keeps a /watch open at the server that answered last and
// syncs as soon as it reports a change, so a change on the PC shows on
// the phone at once. Without a peer, before the first good sync and in
// the background it sleeps until woken.
func (a *App) watchLoop() {
	var backoff time.Duration
	for {
		var addr, key string
		var since uint64
		var ctx context.Context
		fyne.DoAndWait(func() {
			var peerAddrs string
			peerAddrs, key = a.peerAddr()
			if a.sync.paused || !slices.Contains(peer.Addrs(peerAddrs), a.sync.lastGood) {
				return
			}
			addr, since = a.sync.lastGood, a.sync.rev
			ctx, a.sync.cancelWatch = context.WithCancel(context.Background())
		})
		if ctx == nil {
			<-a.sync.wake
			continue
		}
		rev, err := peer.Watch(ctx, addr, key, since)
		if ctx.Err() != nil {
			continue // paused; the next round sleeps
		}
		if err != nil {
			// The PC is off or another network is in use. The minute's
			// sync tries the other addresses; a good one wakes us.
			backoff = min(max(2*time.Second, 2*backoff), time.Minute)
			select {
			case <-time.After(backoff):
			case <-a.sync.wake:
				backoff = 0
			}
			continue
		}
		backoff = 0
		if rev == since {
			continue // held without a change; ask again
		}
		// The phone's own change bumps the count too; its sync may
		// already have brought it.
		var known uint64
		fyne.DoAndWait(func() { known = a.sync.rev })
		if rev == known {
			continue
		}
		// Wait for the sync before the next /watch: until it brings the
		// new count, a /watch would answer at once, again and again.
		select {
		case <-a.sync.wake:
		default:
		}
		a.requestSync()
		select {
		case <-a.sync.wake:
		case <-time.After(35 * time.Second):
		}
	}
}

// requestSync asks for a sync soon; requests while one runs fold into one.
func (a *App) requestSync() {
	select {
	case a.sync.trigger <- struct{}{}:
	default:
	}
}

// syncSoon is for local changes: a burst of them (dragging several todos,
// typing a few in a row) makes one sync, half a second after the last;
// short enough that the PC shows the change at once.
func (a *App) syncSoon() {
	if a.sync.timer == nil {
		a.sync.timer = time.AfterFunc(syncDelay, a.requestSync)
		return
	}
	a.sync.timer.Reset(syncDelay)
}

const syncDelay = 500 * time.Millisecond

// syncLoop syncs when asked and once a minute. With no peer set it does
// nothing. Only the network part runs here; data is read and merged on the
// UI goroutine.
func (a *App) syncLoop() {
	tick := time.NewTicker(time.Minute)
	for {
		select {
		case <-a.sync.trigger:
		case <-tick.C:
		}
		var addr, key string
		var body []byte
		fyne.DoAndWait(func() {
			if addr, key = a.peerAddr(); addr != "" {
				body = store.Marshal(a.data)
			}
		})
		if addr == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		got, rev, used, err := peer.SyncAny(ctx, a.ordered(peer.Addrs(addr)), key, body)
		cancel()
		fyne.Do(func() {
			if used != "" {
				a.sync.lastGood = used
			}
			a.synced(got, rev, err)
		})
	}
}

// ordered puts the address that worked last first: at home that is the
// LAN, away the VPN, and the other one would cost a timeout each time.
func (a *App) ordered(addrs []string) []string {
	for i, x := range addrs {
		if x == a.sync.lastGood && i > 0 {
			return append([]string{x}, append(addrs[:i:i], addrs[i+1:]...)...)
		}
	}
	return addrs
}

func (a *App) synced(got *model.Data, rev uint64, err error) {
	if err == nil {
		a.sync.rev = rev
		var changed bool
		if changed, err = a.data.Merge(got); err == nil && changed {
			a.mergedChanges()
		}
	}
	switch {
	case errors.Is(err, peer.ErrKey):
		a.sync.status = func() string { return lang.T("sync.wrongKey") }
	case err != nil:
		a.sync.status = func() string { return lang.T("sync.unreachable", "Error", err) }
	default:
		a.sync.status = syncedAt(time.Now())
	}
	a.sync.ok = err == nil
	a.paintSync()
	if err == nil {
		a.wakeWatch()
	}
}

// paintSync colours the sync button: green after a good sync, plain
// otherwise. A failure stays plain on purpose: the PC being off is the
// normal case away from home, not an alarm; the dialog says what happened.
func (a *App) paintSync() {
	b := a.sync.button
	if b == nil {
		return
	}
	b.Importance = widget.MediumImportance
	if a.sync.ok {
		b.Importance = widget.SuccessImportance
	}
	b.Refresh()
}

// --- dialog ---------------------------------------------------------------

func (a *App) newSyncButton() *widget.Button {
	a.sync.button = widget.NewButtonWithIcon("", theme.ComputerIcon(), a.syncDialog)
	a.paintSync()
	return a.sync.button
}

// syncDialog shows what the other device needs (on the desktop: address
// and key), where this one syncs to (on the phone), and the few settings
// there are (appSection).
func (a *App) syncDialog() {
	var items []fyne.CanvasObject

	if a.sync.listening != "" {
		// Listening on all interfaces, the phone may use any of them;
		// bound to one address, only that one.
		addrs := []string{a.sync.listening}
		if host, port, _ := net.SplitHostPort(a.sync.listening); net.ParseIP(host).IsUnspecified() {
			if l := localAddrs(port); len(l) > 0 {
				addrs = l
			}
		}
		text := peer.Pairing(addrs, a.sync.serverKey)
		textL := widget.NewLabel(text)
		textL.Selectable = true
		textL.Wrapping = fyne.TextWrapBreak
		items = append(items,
			widget.NewLabelWithStyle(lang.T("sync.accepts"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			widget.NewLabel(lang.T("sync.howTo")))
		if q := qrImage(text); q != nil {
			items = append(items, container.NewCenter(q))
		}
		items = append(items, textL, widget.NewSeparator())
	}

	addr, key := a.peerAddr()
	var save *widget.Button
	var d dialog.Dialog
	if a.sync.listening != "" && addr == "" {
		// The PC that others sync with needs no partner of its own.
		cancel := widget.NewButton(lang.T("button.close"), func() { d.Hide() })
		d = dialog.NewCustomWithoutButtons(lang.T("sync.title"), container.NewVBox(append(items, a.statusLabel(), a.appSection(func() { d.Hide() }), cancel)...), a.win)
		d.Resize(fyne.NewSize(520, 0))
		d.Show()
		return
	}
	addrE := widget.NewEntry()
	addrE.SetText(addr)
	addrE.SetPlaceHolder(lang.T("sync.addressHint", "Port", peer.Port))
	keyE := widget.NewEntry()
	keyE.SetText(key)
	// The text from the PC's QR code holds addresses and key; pasted into
	// the address field, it fills both.
	addrE.OnChanged = func(s string) {
		if addrs, k, ok := peer.ParsePairing(s); ok {
			addrE.SetText(strings.Join(addrs, ", "))
			keyE.SetText(k)
		}
	}
	keyE.SetPlaceHolder(lang.T("sync.keyHint"))
	items = append(items,
		widget.NewLabelWithStyle(lang.T("sync.with"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel(lang.T("sync.address")), addrE,
		widget.NewLabel(lang.T("sync.key")), keyE,
		a.statusLabel())

	save = widget.NewButton(lang.T("sync.save"), func() {
		a.sync.cfg.PeerAddr = strings.TrimSpace(addrE.Text)
		a.sync.cfg.PeerKey = strings.TrimSpace(keyE.Text)
		a.saveSyncConfig()
		a.sync.overrideAddr, a.sync.overrideKey = "", ""
		a.sync.status = nil
		a.paintSync()
		a.requestSync()
		d.Hide()
	})
	save.Importance = widget.HighImportance
	cancel := widget.NewButton(lang.T("button.close"), func() { d.Hide() })
	items = append(items, container.NewHBox(save, cancel), a.appSection(func() { d.Hide() }))
	content := container.NewVBox(items...)
	d = dialog.NewCustomWithoutButtons(lang.T("sync.title"), content, a.win)
	if !fyne.CurrentDevice().IsMobile() {
		d.Resize(fyne.NewSize(520, 0))
	}
	d.Show()
}

func syncedAt(t time.Time) func() string {
	return func() string { return lang.T("sync.last", "Time", t.Format("15:04")) }
}

func (a *App) statusLabel() *widget.Label {
	text := lang.T("sync.never")
	if a.sync.status != nil {
		text = a.sync.status()
	}
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// qrImage draws text as a QR code, nil if it does not fit one.
func qrImage(text string) fyne.CanvasObject {
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return nil
	}
	img := canvas.NewImageFromImage(q.Image(-6)) // 6 pixels per module
	img.FillMode = canvas.ImageFillOriginal
	img.ScaleMode = canvas.ImageScalePixels
	return img
}

// localAddrs lists the IPv4 addresses a phone may reach this machine at
// (LAN, VPN), with the port. IPv6 is left out: the VPNs have an IPv4
// address too, and the QR code stays small.
func localAddrs(port string) []string {
	ifaces, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, x := range ifaces {
		n, ok := x.(*net.IPNet)
		if !ok || n.IP.To4() == nil || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
			continue
		}
		out = append(out, net.JoinHostPort(n.IP.String(), port))
	}
	return out
}
