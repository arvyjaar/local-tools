package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestBrokenFragmentDoesNotCommitPartialResponse(t *testing.T) {
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set(hxRequest, "true")
	w := httptest.NewRecorder()
	Notify(w, LevelSuccess, "Deleted file.")
	ReplaceURL(w, "/old")
	WriteHTML(w, req, zerolog.Nop(), http.StatusOK, []byte("partial markup"), errors.New("private template error"))
	h := w.Result().Header
	if w.Code != 500 || w.Body.String() != "Deleted file. Could not refresh the view. Reload to see the current state.\n" || h.Get(hxReplaceURL) != "" || !strings.Contains(h.Get(hxTrigger), "Deleted file. Could not refresh") || strings.Contains(h.Get(hxTrigger), "success") {
		t.Fatalf("unexpected response %d %v %q", w.Code, h, w.Body.String())
	}
}

func TestWriteHTMLPreservesStatusAndHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	VaryByHTMX(w)
	WriteHTML(w, req, zerolog.Nop(), http.StatusServiceUnavailable, []byte("<p>Unavailable</p>"), nil)
	h := w.Result().Header
	if w.Code != http.StatusServiceUnavailable || h.Get("Content-Type") != "text/html; charset=utf-8" || h.Get("Vary") != hxRequest || w.Body.String() != "<p>Unavailable</p>" {
		t.Fatalf("unexpected response %d %v %q", w.Code, h, w.Body.String())
	}
}
