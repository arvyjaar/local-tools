// Package uitest runs browser checks against disposable HTTP fixtures.
package uitest

import (
	"context"
	_ "embed"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"
)

//go:embed checks.js
var checks []byte

// Run serves the section and injects its checks only on the initial page.
func Run(t *testing.T, mux *http.ServeMux, path string, script []byte) {
	t.Helper()
	chrome := os.Getenv("TEST_CHROME")
	if chrome == "" {
		t.Skip("set TEST_CHROME to the Chrome executable")
	}
	result := make(chan string, 1)
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		select {
		case result <- string(b):
		default:
		}
	})
	serve := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || r.Header.Get("HX-Request") != "" || r.URL.RawQuery != "" {
			mux.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		w.Header().Set("Content-Type", "text/html")
		for _, part := range [][]byte{rec.Body.Bytes(), []byte("<script>"), checks, script, []byte("</script>")} {
			if _, err := w.Write(part); err != nil {
				t.Errorf("serve browser checks: %v", err)
				return
			}
		}
	})
	srv := httptest.NewServer(serve)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--window-size=1280,860", "--disable-background-networking", "--no-first-run", "--no-default-browser-check", "--user-data-dir="+t.TempDir(), srv.URL+path)

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	defer func() {
		cancel()
		<-exited
	}()
	select {
	case <-exited:
		t.Fatalf("Chrome exited before completion: %v", waitErr)
	case msg := <-result:
		if msg != "ok" {
			t.Fatal(msg)
		}
	case <-ctx.Done():
		t.Fatal("browser timeout")
	}
}
