package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"local-tools/internal/docker/dockertest"

	"github.com/rs/zerolog"
)

var validS3 = map[string]string{
	"S3_ENDPOINT":          "http://127.0.0.1:1", // nothing answers there
	"S3_BUCKET":            "test",
	"S3_ACCESS_KEY_ID":     "the-access-key",
	"S3_SECRET_ACCESS_KEY": "the-secret-key",
}

func newTestApp(t *testing.T, env map[string]string) http.Handler {
	t.Helper()

	h, err := newHandler(t.Context(), zerolog.Nop(), func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}

	return h
}

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = "localhost:8084"

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func TestRootAndOldAddressesRedirect(t *testing.T) {
	h := newTestApp(t, validS3)

	for target, want := range map[string]string{
		"/":                         "/docker/",
		"/?prefix=reports/&q=jan":   "/s3/?prefix=reports/&q=jan",
		"/s3":                       "/s3/",
		"/s3?prefix=reports%2F2026": "/s3/?prefix=reports%2F2026",
	} {
		rec := get(h, target)
		if rec.Code/100 != 3 || rec.Header().Get("Location") != want {
			t.Errorf("%s: status %d to %q, want a redirect to %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

func TestBadS3SettingsDisableOnlyS3(t *testing.T) {
	for name, tc := range map[string]struct {
		change map[string]string
		want   []string
	}{
		"nothing set":            {map[string]string{"S3_ENDPOINT": "", "S3_BUCKET": "", "S3_ACCESS_KEY_ID": "", "S3_SECRET_ACCESS_KEY": ""}, []string{"S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"}},
		"secret missing":         {map[string]string{"S3_SECRET_ACCESS_KEY": ""}, []string{"S3_SECRET_ACCESS_KEY is missing"}},
		"bad endpoint":           {map[string]string{"S3_ENDPOINT": "host/with/path"}, []string{"S3_ENDPOINT"}},
		"bad protected prefixes": {map[string]string{"PROTECTED_PREFIXES": "a/../b"}, []string{"PROTECTED_PREFIXES"}},
		"bad numbers and flags":  {map[string]string{"MAX_UPLOAD_MB": "-1", "S3_USE_SSL": "maybe"}, []string{"MAX_UPLOAD_MB", "S3_USE_SSL"}},
	} {
		t.Run(name, func(t *testing.T) {
			env := maps.Clone(validS3)
			maps.Copy(env, tc.change)

			h := newTestApp(t, env)

			if rec := get(h, "/healthz"); rec.Code != http.StatusOK {
				t.Errorf("health check: status %d", rec.Code)
			}

			for _, target := range []string{"/s3/", "/s3/files?key=a.txt"} {
				rec := get(h, target)
				body := rec.Body.String()

				if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, `<a href="/s3/" class="current"`) {
					t.Errorf("%s: status %d, want 503 inside the shell:\n%s", target, rec.Code, body)
				}

				for _, want := range tc.want {
					if !strings.Contains(body, want) {
						t.Errorf("%s: page does not mention %q", target, want)
					}
				}

				if strings.Contains(body, "the-access-key") || strings.Contains(body, "the-secret-key") {
					t.Errorf("%s: page shows credentials", target)
				}
			}
		})
	}
}

func TestSharedAndSectionAssets(t *testing.T) {
	h := newTestApp(t, validS3)

	for _, target := range []string{"/static/ui.js", "/static/ui.css", "/static/favicon.svg", "/static/vendor/htmx-2.0.11.min.js", "/s3/static/s3.js", "/s3/static/s3.css"} {
		if rec := get(h, target); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%s: status %d, %d bytes", target, rec.Code, rec.Body.Len())
		}
	}
}

func TestDockerSection(t *testing.T) {
	d := dockertest.Default().Start(t)

	for name, env := range map[string]map[string]string{
		"without S3 settings": {"DOCKER_SOCKET": d.Socket},
		"Docker not running":  {"DOCKER_SOCKET": "/nonexistent/docker.sock"},
	} {
		h := newTestApp(t, env)

		for _, target := range []string{"/docker/", "/docker/images", "/docker/static/docker.js", "/docker/static/docker.css"} {
			if rec := get(h, target); rec.Code != http.StatusOK {
				t.Errorf("%s: %s: status %d", name, target, rec.Code)
			}
		}

		if body := get(h, "/docker/").Body.String(); !strings.Contains(body, `<a href="/s3/"`) || !strings.Contains(body, `<a href="/docker/" class="current"`) {
			t.Errorf("%s: navigation:\n%s", name, body)
		}
	}
}
