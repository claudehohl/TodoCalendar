package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"todocalendar/internal/model"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "todos.json")
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.Load()
	if err != nil || len(d.Todos) != 0 {
		t.Fatalf("missing file: %v %v", d, err)
	}
	now := time.Date(2026, 11, 28, 16, 5, 0, 0, time.UTC)
	d.Add("Zahnarzt anrufen", "2026-11-28", now)
	r, _ := model.ParseRule("FREQ=WEEKLY;BYDAY=MO,TH")
	d.AddSeries("Blumen giessen", r, "2026-11-01", "", now)
	d.Generate("2026-11-28", now)
	for i := 0; i < 20; i++ { // many saves in a row: only the last counts
		f.Save(d)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(path)
	for _, s := range []string{`"version": 1`, `"date": "2026-11-28"`, `"done": null`,
		`"rule": "FREQ=WEEKLY;BYDAY=MO,TH"`, `"until": null`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("file lacks %s:\n%s", s, b)
		}
	}

	f, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d2, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if string(Marshal(d2)) != string(b) {
		t.Errorf("reloaded data differs")
	}
	if len(d2.Todos) != 9 { // 1 + Mondays and Thursdays of November up to the 28th
		t.Errorf("%d todos", len(d2.Todos))
	}
}

func TestLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err != ErrLocked {
		t.Fatalf("second open: %v", err)
	}
	a.Close()
	b, err := Open(path)
	if err != nil {
		t.Fatalf("after close: %v", err)
	}
	b.Close()
}

func TestNewerVersionRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	os.WriteFile(path, []byte(`{"version": 7, "todos": [], "series": []}`), 0o644)
	f, _ := Open(path)
	defer f.Close()
	if _, err := f.Load(); err == nil {
		t.Fatal("newer version loaded")
	}
}

// A data file reached through a symbolic link is written where the link
// points; the link stays a link. Also when the target does not exist yet.
func TestSymlink(t *testing.T) {
	for _, exists := range []bool{true, false} {
		dir := t.TempDir()
		target := filepath.Join(dir, "elsewhere", "todos.json")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if exists {
			if err := os.WriteFile(target, []byte(`{"version":1,"todos":[],"series":[]}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		link := filepath.Join(dir, "todos.json")
		if err := os.Symlink("elsewhere/todos.json", link); err != nil {
			t.Fatal(err)
		}

		f, err := Open(link)
		if err != nil {
			t.Fatal(err)
		}
		d, err := f.Load()
		if err != nil {
			t.Fatal(err)
		}
		d.Add("Brot", "2026-12-01", time.Now())
		f.Save(d)
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}

		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("exists=%v: the link was replaced (%v)", exists, err)
		}
		b, err := os.ReadFile(target)
		if err != nil || !strings.Contains(string(b), "Brot") {
			t.Fatalf("exists=%v: the target was not written (%v)", exists, err)
		}
	}
}

func TestWriteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "sync.json")
	for _, want := range []string{"one\n", "two\n"} {
		if err := WriteFile(path, []byte(want)); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	// No temporary file stays behind.
	if ents, _ := os.ReadDir(filepath.Dir(path)); len(ents) != 1 {
		t.Fatalf("%d files in the folder", len(ents))
	}
}
