package web

import (
	_ "embed"
	"io"
	"net/http"

	"os"

	"testing"
	"time"

	"local-tools/internal/ui"
	"local-tools/internal/uitest"

	"github.com/rs/zerolog"
)

//go:embed testdata/browser.js
var browserChecks []byte

// TestBrowser runs the actual embedded assets against an isolated, in-memory bucket.
func TestBrowser(t *testing.T) {
	chrome := os.Getenv("TEST_CHROME")
	if chrome == "" {
		t.Skip("set TEST_CHROME to the Chrome executable")
	}
	h := newProtectedTestServer(t, newFakeStore("a/file", "b/other", "small", "longer"), "a/")
	mux := http.NewServeMux()
	ui.NewShell(zerolog.Nop(), Section).Mount(mux, Section)
	// Hold both a navigation and a change until the browser has opened another folder.
	release := make(chan struct{})
	mux.HandleFunc("POST /release", func(w http.ResponseWriter, r *http.Request) { close(release) })
	mux.HandleFunc("POST /change", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Second):
			return
		}
		ui.Notify(w, ui.LevelSuccess, "Change finished")
		ui.ReplaceURL(w, "/s3/")
		_, _ = io.WriteString(w, "stale change")
	})
	mux.HandleFunc("/s3/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/s3/" && r.URL.Query().Get("prefix") == "a/" {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Second):
				return
			}
		}
		h.ServeHTTP(w, r)
	})
	uitest.Run(t, mux, Section.Path, browserChecks)
}
