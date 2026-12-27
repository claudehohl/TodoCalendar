// Package peer syncs the data between two devices over HTTP.
//
// The desktop app is the server; the phone is the client. The client sends
// all of its data, the server merges it into its own (model.Data.Merge),
// saves and answers with the result, which the client merges into its copy
// again. The whole file goes each time: it is small, and sending everything
// needs no record of what the other side has seen.
//
// The phone also keeps a GET /watch open (a long poll): the server answers
// it as soon as its data changes, and the phone syncs at once. The server
// cannot reach the phone itself (no server there, often behind NAT), so
// the phone has to ask.
//
// There is no TLS. The key keeps strangers out; the connection itself is
// meant for the home network or a VPN such as Tailscale or WireGuard, which
// encrypt on their own.
package peer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"todocalendar/internal/model"
)

// Port is where the desktop app listens unless told otherwise.
const Port = 8765

// maxBody bounds what the server reads: years of todos are well below it.
const maxBody = 32 << 20

// NewKey makes a random key for a new pairing.
func NewKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// WatchHold is how long the server holds a /watch open without a change.
// Short enough that no NAT or mobile network drops the idle connection.
const WatchHold = 25 * time.Second

// revHeader carries the server's change count with the merged data, so the
// client knows which state it holds: its own change, merged in, must not
// wake its /watch again.
const revHeader = "Todocalendar-Rev"

// Notifier counts the server's changes and wakes the waiting /watch
// requests. The count starts at 0 on each start of the server; clients
// compare only for equality, so a restart costs one extra sync, no more.
type Notifier struct {
	mu   sync.Mutex
	rev  uint64
	wake chan struct{} // closed and replaced on each change
}

func NewNotifier() *Notifier { return &Notifier{wake: make(chan struct{})} }

// Bump records a change and wakes the waiting requests.
func (n *Notifier) Bump() {
	n.mu.Lock()
	n.rev++
	close(n.wake)
	n.wake = make(chan struct{})
	n.mu.Unlock()
}

func (n *Notifier) Rev() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.rev
}

// Wait returns the count once it differs from since, or when ctx ends or
// WatchHold passes, whichever is first.
func (n *Notifier) Wait(ctx context.Context, since uint64) uint64 {
	n.mu.Lock()
	rev, wake := n.rev, n.wake
	n.mu.Unlock()
	if rev != since {
		return rev
	}
	t := time.NewTimer(WatchHold)
	defer t.Stop()
	select {
	case <-wake:
	case <-ctx.Done():
	case <-t.C:
	}
	return n.Rev()
}

// Handler serves POST /sync and GET /watch. merge is called with the
// client's data and returns the merged data as JSON with the change count
// it belongs to; the desktop app runs it on its UI goroutine, where its
// data lives.
func Handler(key string, n *Notifier, merge func(*model.Data) ([]byte, uint64, error)) http.Handler {
	authorized := func(w http.ResponseWriter, r *http.Request) bool {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key == "" || subtle.ConstantTimeCompare([]byte(got), []byte(key)) != 1 {
			http.Error(w, "wrong key", http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sync", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}
		d := model.New()
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(d); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := d.Check(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out, rev, err := merge(d)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(revHeader, strconv.FormatUint(rev, 10))
		w.Write(out)
	})
	mux.HandleFunc("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}
		since, err := strconv.ParseUint(r.URL.Query().Get("since"), 10, 64)
		if err != nil {
			http.Error(w, "since: "+err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, n.Wait(r.Context(), since))
	})
	return mux
}

var ErrKey = errors.New("the key is wrong")

// client gives up on connecting soon: of several addresses, those of
// another network (home LAN while away) never answer, and the next one
// should get its turn.
var client = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
	},
}

// watchClient has no overall timeout: a /watch is meant to hang for
// WatchHold. Watch bounds it with its context instead.
var watchClient = &http.Client{
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
	},
}

// Addrs splits what the user typed (or pasted from the QR code) into the
// server's addresses: separated by commas or spaces.
func Addrs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
}

// SyncAny tries the addresses in order and returns the data and change
// count from the first that answers, with that address. A wrong key ends
// the search: the server was found, and the others are the same server.
func SyncAny(ctx context.Context, addrs []string, key string, data []byte) (*model.Data, uint64, string, error) {
	err := errors.New("no address")
	for _, addr := range addrs {
		var d *model.Data
		var rev uint64
		if d, rev, err = Sync(ctx, addr, key, data); err == nil {
			return d, rev, addr, nil
		}
		if errors.Is(err, ErrKey) || ctx.Err() != nil {
			break
		}
	}
	return nil, 0, "", err
}

// Sync sends data (JSON, as store.Marshal makes it) to the server at addr
// ("host:port", or a URL) and returns the server's merged data and its
// change count.
func Sync(ctx context.Context, addr, key string, data []byte) (*model.Data, uint64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(addr, "/sync"), bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if err := status(resp); err != nil {
		return nil, 0, err
	}
	d := model.New()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(d); err != nil {
		return nil, 0, err
	}
	if err := d.Check(); err != nil {
		return nil, 0, err
	}
	// A server from before /watch sends no count; 0 then is as good as any.
	rev, _ := strconv.ParseUint(resp.Header.Get(revHeader), 10, 64)
	return d, rev, nil
}

// Watch waits at addr until the server's change count differs from since
// (or WatchHold passes) and returns the count.
func Watch(ctx context.Context, addr, key string, since uint64) (uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, WatchHold+15*time.Second)
	defer cancel()
	url := endpoint(addr, "/watch") + "?since=" + strconv.FormatUint(since, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := watchClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if err := status(resp); err != nil {
		return 0, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 100))
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
}

func status(resp *http.Response) error {
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrKey
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1000))
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

// endpoint makes the URL of path (/sync, /watch) from what the user typed:
// a host name or address, with or without port and scheme.
func endpoint(addr, path string) string {
	addr = strings.TrimSuffix(strings.TrimSpace(addr), "/")
	scheme := "http://"
	if i := strings.Index(addr, "://"); i >= 0 {
		scheme, addr = addr[:i+3], addr[i+3:]
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), strconv.Itoa(Port))
	}
	return scheme + addr + path
}

// The pairing text is what the desktop's QR code holds: a word that marks
// it, the addresses, the key. Plain text, not a link: a camera app shows it
// for copying instead of trying to open it.
const pairingWord = "todocalendar"

func Pairing(addrs []string, key string) string {
	return pairingWord + " " + strings.Join(addrs, ",") + " " + key
}

// ParsePairing reads a pairing text; ok is false for anything else (an
// address typed by hand).
func ParsePairing(s string) (addrs []string, key string, ok bool) {
	f := strings.Fields(s)
	if len(f) != 3 || f[0] != pairingWord {
		return nil, "", false
	}
	return Addrs(f[1]), f[2], true
}
