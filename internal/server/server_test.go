package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParsePort(t *testing.T) {
	for raw, want := range map[string]int{"": 8084, "9090": 9090, "1": 1, "65535": 65535} {
		if got, err := ParsePort(raw); err != nil || got != want {
			t.Errorf("ParsePort(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}

	for _, raw := range []string{"abc", "0", "-1", "65536", "80 80", ":8084"} {
		if _, err := ParsePort(raw); err == nil || !strings.Contains(err.Error(), "HTTP_PORT") {
			t.Errorf("ParsePort(%q): error %v should name HTTP_PORT", raw, err)
		}
	}
}

func TestListenOnLoopbackOnly(t *testing.T) {
	listener, err := Listen(freePort(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	if !listener.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatalf("listening on %v", listener.Addr())
	}
}

func TestListenRefusesUsedPort(t *testing.T) {
	for _, address := range []string{":0", "0.0.0.0:0", "127.0.0.1:0"} { // ":0" is how containers get published
		other, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatal(err)
		}

		port := other.Addr().(*net.TCPAddr).Port

		listener, err := Listen(port)
		if err == nil {
			_ = listener.Close()
			t.Errorf("%s: listening although the port is taken", address)
		} else if !strings.Contains(err.Error(), strconv.Itoa(port)) || !strings.Contains(err.Error(), "HTTP_PORT") {
			t.Errorf("%s: error %q should name the port and HTTP_PORT", address, err)
		}

		_ = other.Close()
	}
}

func TestServeFinishesRunningRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	started, release, served := make(chan struct{}), make(chan struct{}), make(chan error, 1)

	go func() {
		served <- Serve(ctx, listener, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release

			_, _ = io.WriteString(w, "done")
		}))
	}()

	body := make(chan string, 1)

	go func() {
		res, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			body <- err.Error()

			return
		}
		defer func() { _ = res.Body.Close() }()

		text, _ := io.ReadAll(res.Body)
		body <- string(text)
	}()

	<-started
	stop()

	select {
	case err := <-served:
		t.Fatalf("stopped while a request was running: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	if got := <-body; got != "done" {
		t.Errorf("the running request got %q", got)
	}

	if err := <-served; err != nil {
		t.Error(err)
	}
}

func freePort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()

	return l.Addr().(*net.TCPAddr).Port
}

func TestProtect(t *testing.T) {
	for _, tc := range []struct {
		name    string
		method  string
		host    string
		headers map[string]string
		want    int
	}{
		{"page on localhost", http.MethodGet, "localhost:8084", nil, http.StatusOK},
		{"page on 127.0.0.1", http.MethodGet, "127.0.0.1:8084", nil, http.StatusOK},
		{"page on ::1", http.MethodGet, "[::1]:8084", nil, http.StatusOK},
		{"host without port", http.MethodGet, "[::1]", nil, http.StatusOK},
		{"foreign host", http.MethodGet, "example.com", nil, http.StatusForbidden},
		{"foreign host with our port", http.MethodGet, "example.com:8084", nil, http.StatusForbidden},
		{"lookalike host", http.MethodGet, "localhost.example.com:8084", nil, http.StatusForbidden},
		{"own page posts", http.MethodPost, "localhost:8084",
			map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://localhost:8084"}, http.StatusOK},
		{"own page posts, older browser", http.MethodPost, "localhost:8084",
			map[string]string{"Origin": "http://localhost:8084"}, http.StatusOK},
		{"other website posts", http.MethodPost, "localhost:8084",
			map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://example.com"}, http.StatusForbidden},
		{"other website deletes", http.MethodDelete, "localhost:8084",
			map[string]string{"Origin": "https://example.com"}, http.StatusForbidden},
		{"other localhost port posts", http.MethodPost, "localhost:8084",
			map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://localhost:3000"}, http.StatusForbidden},
	} {
		reached := false
		h := Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))

		r := httptest.NewRequest(tc.method, "/", nil)
		r.Host = tc.host

		for k, v := range tc.headers {
			r.Header.Set(k, v)
		}

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)

		if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s: other websites may put the app in a frame: %q", tc.name, got)
		}

		if rec.Code != tc.want || reached != (tc.want == http.StatusOK) {
			t.Errorf("%s: status %d (handled: %v), want %d", tc.name, rec.Code, reached, tc.want)
		}
	}
}
