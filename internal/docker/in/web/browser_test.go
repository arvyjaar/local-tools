package web

import (
	_ "embed"
	"net/http"
	"os"
	"testing"

	"local-tools/internal/docker/dockertest"
	"local-tools/internal/ui"
	"local-tools/internal/uitest"

	"github.com/rs/zerolog"
)

//go:embed testdata/browser.js
var browserChecks []byte

func TestBrowser(t *testing.T) {
	if os.Getenv("TEST_CHROME") == "" {
		t.Skip("set TEST_CHROME to the Chrome executable")
	}
	d := dockertest.Default().Start(t)
	mux := http.NewServeMux()
	ui.NewShell(zerolog.Nop(), Section).Mount(mux, Section)
	mux.Handle(Section.Path, newTestHandler(t, d.Socket))
	uitest.Run(t, mux, Section.Path, browserChecks)
	if changes := d.Changed(); len(changes) != 0 {
		t.Errorf("unexpected operations: %v", changes)
	}
}
