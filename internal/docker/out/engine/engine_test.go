package engine

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// serve answers on a Unix socket with the given handler, like Docker does.
func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	return serveRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ping" {
			w.Header().Set("API-Version", "1.57")
			return
		}
		h(w, r)
	})
}

func serveRaw(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()

	dir, err := os.MkdirTemp("", "engine") // t.TempDir is too long for a socket path on macOS
	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(dir, "d.sock")

	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() { _ = srv.Close(); _ = os.RemoveAll(dir) })

	return New(socket)
}

func TestUsage(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1.57/system/df" || r.URL.Query().Get("verbose") != "1" {
			t.Errorf("request %s", r.URL)
		}

		_, _ = io.WriteString(w, `{"ContainerUsage":{"Items":[{"Id":"c1","SizeRw":5}]},
			"VolumeUsage":{"Items":[{"Name":"v1","UsageData":{"Size":7,"RefCount":1}},{"Name":"unknown","UsageData":{"Size":-1}},{"Name":"none"}]},
			"BuildCacheUsage":{"Items":[{"Size":10},{"Size":20,"InUse":true},{"Size":30,"Shared":true},{"Size":40}]}}`)
	})

	u, err := c.Usage(t.Context())
	if err != nil || u.Containers["c1"] != 5 || u.Volumes["v1"] != 7 || len(u.Volumes) != 1 || u.BuildCache != 50 {
		t.Fatalf("usage %+v, %v", u, err)
	}
}

func TestRemoveImageByTag(t *testing.T) {
	c := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/v1.57/images/ghcr.io/me/app:1.0" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
	})

	if err := c.RemoveImage(t.Context(), "ghcr.io/me/app:1.0"); err != nil {
		t.Fatal(err)
	}
}

func TestRefusal(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"message":"volume is in use"}`)
	})

	var refusal *Error
	if err := c.RemoveVolume(t.Context(), "v"); !errors.As(err, &refusal) || refusal.Status != http.StatusConflict || refusal.Message != "volume is in use" {
		t.Fatalf("error %v", err)
	}
}

func TestUnreachable(t *testing.T) {
	c := New("/nonexistent/docker.sock")
	if err := c.Ping(t.Context()); !errors.Is(err, ErrUnreachable) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no socket: %v", err)
	}

	c = serveRaw(t, func(w http.ResponseWriter, _ *http.Request) { // accepts, then hangs up
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	})
	if err := c.Ping(t.Context()); !errors.Is(err, ErrUnreachable) || !errors.Is(err, io.EOF) {
		t.Fatalf("hang-up: %v", err)
	}
}

func TestLogs(t *testing.T) {
	piece := func(stream byte, text string) string {
		return string([]byte{stream, 0, 0, 0, 0, 0, byte(len(text) >> 8), byte(len(text))}) + text
	}

	for name, tc := range map[string]struct{ inspect, body, want string }{
		"two streams": {`{"Config":{"Tty":false}}`, piece(1, "out\n") + piece(2, "err\n") + piece(1, "more\n"), "out\nerr\nmore\n"},
		"cut off":     {`{"Config":{"Tty":false}}`, piece(1, "out\n") + piece(1, "half")[:10], "out\nha"},
		"terminal":    {`{"Config":{"Tty":true}}`, "plain\r\n", "plain\r\n"},
		"empty":       {`{"Config":{"Tty":false}}`, "", ""},
	} {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1.57/containers/abc/json":
				_, _ = io.WriteString(w, tc.inspect)
			case "/v1.57/containers/abc/logs":
				if r.URL.Query().Get("tail") != "100" || r.URL.Query().Get("stderr") != "1" {
					t.Errorf("query %s", r.URL.RawQuery)
				}

				_, _ = io.WriteString(w, tc.body)
			}
		})

		if got, err := c.Logs(t.Context(), "abc", 100); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, tc.want)
		}
	}
}

func TestLongLogsKeepTheEnd(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/json") {
			_, _ = io.WriteString(w, `{"Config":{"Tty":true}}`)

			return
		}

		_, _ = io.WriteString(w, "first"+strings.Repeat("x", 3*maxLogBytes)+"latest")
	})

	got, err := c.Logs(t.Context(), "abc", 100)
	if err != nil || len(got) != maxLogBytes || !strings.HasSuffix(got, "xlatest") {
		t.Fatalf("%d bytes, %v", len(got), err)
	}
}

func TestVersionNegotiation(t *testing.T) {
	var pings atomic.Int32
	c := serveRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ping" {
			if r.Method != http.MethodHead {
				t.Errorf("ping method %s", r.Method)
			}
			switch pings.Add(1) {
			case 1:
				w.Header().Set("API-Version", "invalid")
			case 2:
				w.Header().Set("API-Version", "1.54")
			case 3:
				w.Header().Set("API-Version", "1.100")
			default:
				t.Error("unexpected ping")
			}
			return
		}
		want := "/v1.54/containers/json"
		if pings.Load() == 3 {
			want = "/v1.57/containers/json"
		}
		if r.URL.Path != want {
			t.Errorf("path %s, want %s", r.URL.Path, want)
		}
		_, _ = io.WriteString(w, "[]")
	})
	ctx := t.Context()
	if _, err := c.Containers(ctx); err == nil {
		t.Fatal("accepted invalid version")
	}
	for range 2 {
		if _, err := c.Containers(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Containers(ctx); err != nil {
		t.Fatal(err)
	}
	if pings.Load() != 3 {
		t.Fatalf("got %d pings", pings.Load())
	}
}

func TestLegacyUsage(t *testing.T) {
	c := serveRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ping" {
			w.Header().Set("API-Version", "1.51")
			return
		}
		if r.URL.Path != "/v1.51/system/df" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"Containers":[{"Id":"c","SizeRw":8}],"Volumes":[{"Name":"v","UsageData":{"Size":9}}],"BuildCache":[{"Size":10}]}`)
	})
	u, err := c.Usage(t.Context())
	if err != nil || u.Containers["c"] != 8 || u.Volumes["v"] != 9 || u.BuildCache != 10 {
		t.Fatalf("usage %+v, %v", u, err)
	}
}

func TestUnknownUsageFormat(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"Unknown":{}}`) })
	if _, err := c.Usage(t.Context()); err == nil {
		t.Fatal("accepted unknown disk usage format")
	}
}
