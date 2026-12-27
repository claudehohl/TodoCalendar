package update

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"testing"
)

func TestLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/todocalendar/version.json" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"version":"0.1.0","build":7,"apk":"TodoCalendar.apk"}`))
	}))
	defer srv.Close()

	info, err := Latest(context.Background(), srv.URL+"/todocalendar/")
	if err != nil {
		t.Fatal(err)
	}
	if info.Build != 7 || info.APK != "TodoCalendar.apk" {
		t.Fatalf("got %+v", info)
	}
	u, err := info.URL(srv.URL + "/todocalendar/")
	if err != nil || u.String() != srv.URL+"/todocalendar/TodoCalendar.apk?b=7" {
		t.Fatalf("URL = %v, %v", u, err)
	}

	if _, err := Latest(context.Background(), srv.URL+"/nothing/"); err == nil {
		t.Fatal("a missing version.json was no error")
	}
}

// GitHub answers the address of the latest release with redirects to the
// release itself and from there to its download servers.
func TestRedirect(t *testing.T) {
	pkg := []byte("PK\x03\x04 and the rest")
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/store/version.json":
			w.Write([]byte(`{"version":"1.0.0","build":20,"apk":"TodoCalendar.apk"}`))
		case "/store/TodoCalendar.apk":
			w.Write(pkg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer files.Close()
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, files.URL+"/store/"+path.Base(r.URL.Path), http.StatusFound)
	}))
	defer hub.Close()

	base := hub.URL + "/releases/latest/download/"
	info, err := Latest(context.Background(), base)
	if err != nil || info.Build != 20 {
		t.Fatalf("got %+v, %v", info, err)
	}
	u, err := info.URL(base)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Download(context.Background(), u.String(), &buf, nil); err != nil || !bytes.Equal(buf.Bytes(), pkg) {
		t.Fatalf("got %q, %v", buf.Bytes(), err)
	}
}

func TestDownload(t *testing.T) {
	pkg := append([]byte("PK\x03\x04"), make([]byte, 100000)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.apk":
			w.Header().Set("Content-Length", strconv.Itoa(len(pkg)))
			w.Write(pkg)
		case "/page.apk":
			// What a misconfigured server sends for a missing file.
			w.Write([]byte("<html>not here</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var buf bytes.Buffer
	var last, total int64
	err := Download(context.Background(), srv.URL+"/ok.apk", &buf, func(d, t int64) { last, total = d, t })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), pkg) {
		t.Fatalf("got %d bytes, want %d", buf.Len(), len(pkg))
	}
	if last != int64(len(pkg)) || total != int64(len(pkg)) {
		t.Fatalf("progress ended at %d of %d", last, total)
	}

	for _, p := range []string{"/page.apk", "/missing.apk"} {
		if err := Download(context.Background(), srv.URL+p, io.Discard, nil); err == nil {
			t.Errorf("%s: no error", p)
		}
	}
}
