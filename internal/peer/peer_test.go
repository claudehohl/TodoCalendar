package peer

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"todocalendar/internal/model"
	"todocalendar/internal/store"
)

func TestEndpoint(t *testing.T) {
	for in, want := range map[string]string{
		"pc":                       "http://pc:8765/sync",
		"192.168.1.5":              "http://192.168.1.5:8765/sync",
		"192.168.1.5:9000":         "http://192.168.1.5:9000/sync",
		"pc.tail1234.ts.net/":      "http://pc.tail1234.ts.net:8765/sync",
		"https://pc:443":           "https://pc:443/sync",
		"fd7a:115c::1":             "http://[fd7a:115c::1]:8765/sync",
		"[fd7a:115c::1]:8765":      "http://[fd7a:115c::1]:8765/sync",
		" http://192.168.1.5:8765": "http://192.168.1.5:8765/sync",
	} {
		if got := endpoint(in, "/sync"); got != want {
			t.Errorf("endpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSync(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	pc := model.New()
	pc.Add("vom PC", "2026-11-28", now)
	srv := httptest.NewServer(Handler("geheim", NewNotifier(), func(d *model.Data) ([]byte, uint64, error) {
		if _, err := pc.Merge(d); err != nil {
			return nil, 0, err
		}
		return store.Marshal(pc), 7, nil
	}))
	defer srv.Close()

	phone := model.New()
	phone.Add("vom Handy", "2026-11-29", now)
	got, rev, err := Sync(context.Background(), srv.URL, "geheim", store.Marshal(phone))
	if err != nil {
		t.Fatal(err)
	}
	if rev != 7 {
		t.Errorf("rev = %d, want 7", rev)
	}
	if len(got.Todos) != 2 || len(pc.Todos) != 2 {
		t.Fatalf("phone got %d todos, pc has %d; want 2 each", len(got.Todos), len(pc.Todos))
	}

	if _, _, err := Sync(context.Background(), srv.URL, "falsch", store.Marshal(phone)); !errors.Is(err, ErrKey) {
		t.Fatalf("wrong key: err = %v, want ErrKey", err)
	}
	if _, _, err := Sync(context.Background(), srv.URL, "", store.Marshal(phone)); !errors.Is(err, ErrKey) {
		t.Fatalf("no key: err = %v, want ErrKey", err)
	}
}

func TestPairing(t *testing.T) {
	text := Pairing([]string{"192.168.1.23:8765", "100.64.0.7:8765"}, "abc")
	addrs, key, ok := ParsePairing("  " + text + "\n")
	if !ok || key != "abc" || len(addrs) != 2 || addrs[1] != "100.64.0.7:8765" {
		t.Fatalf("ParsePairing(%q) = %v %q %v", text, addrs, key, ok)
	}
	if _, _, ok := ParsePairing("192.168.1.23"); ok {
		t.Fatal("a plain address was taken for a pairing text")
	}
}

// The first address does not answer (nothing listens there); the second
// does.
func TestSyncAny(t *testing.T) {
	srv := httptest.NewServer(Handler("k", NewNotifier(), func(d *model.Data) ([]byte, uint64, error) { return store.Marshal(d), 0, nil }))
	defer srv.Close()
	dead := httptest.NewServer(nil)
	deadAddr := dead.URL
	dead.Close()

	_, _, used, err := SyncAny(context.Background(), []string{deadAddr, srv.URL}, "k", store.Marshal(model.New()))
	if err != nil || used != srv.URL {
		t.Fatalf("used %q, err %v; want %q", used, err, srv.URL)
	}
	if _, _, _, err := SyncAny(context.Background(), []string{srv.URL, deadAddr}, "x", store.Marshal(model.New())); !errors.Is(err, ErrKey) {
		t.Fatalf("err = %v, want ErrKey", err)
	}
}

// A /watch with the current count hangs until a change; one with an old
// count answers at once.
func TestWatch(t *testing.T) {
	n := NewNotifier()
	srv := httptest.NewServer(Handler("k", n, nil))
	defer srv.Close()
	ctx := context.Background()

	if rev, err := Watch(ctx, srv.URL, "k", 5); err != nil || rev != 0 {
		t.Fatalf("old count: rev %d, err %v; want 0 at once", rev, err)
	}

	type result struct {
		rev uint64
		err error
	}
	done := make(chan result)
	go func() {
		rev, err := Watch(ctx, srv.URL, "k", 0)
		done <- result{rev, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("returned without a change: %+v", r)
	case <-time.After(200 * time.Millisecond):
	}
	n.Bump()
	select {
	case r := <-done:
		if r.err != nil || r.rev != 1 {
			t.Fatalf("after Bump: %+v, want rev 1", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Bump did not wake the watch")
	}

	if _, err := Watch(ctx, srv.URL, "x", 1); !errors.Is(err, ErrKey) {
		t.Fatalf("wrong key: err = %v, want ErrKey", err)
	}
}
