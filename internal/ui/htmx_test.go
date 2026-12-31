package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTriggerKeepsEarlierEvents(t *testing.T) {
	rec := httptest.NewRecorder()

	Trigger(rec, "folders-changed", map[string]string{"prefix": "a/"})
	Notify(rec, LevelSuccess, `Created "x".`)

	want := `{"folders-changed":{"prefix":"a/"},"notify":{"level":"success","message":"Created \"x\"."}}`
	if got := rec.Header().Get("HX-Trigger"); got != want {
		t.Fatalf("HX-Trigger = %s\nwant          %s", got, want)
	}
}

func TestPartial(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers map[string]string
		want    bool
	}{
		{"plain page load", nil, false},
		{"htmx request", map[string]string{"HX-Request": "true"}, true},
		{"history restore", map[string]string{"HX-Request": "true", "HX-History-Restore-Request": "true"}, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for k, v := range tc.headers {
			r.Header.Set(k, v)
		}

		if got := Partial(r); got != tc.want {
			t.Errorf("%s: partial = %v, want %v", tc.name, got, tc.want)
		}
	}
}
