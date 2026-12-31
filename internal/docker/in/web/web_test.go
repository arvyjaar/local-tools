package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"local-tools/internal/docker/app"
	"local-tools/internal/docker/dockertest"
	"local-tools/internal/docker/out/colima"
	"local-tools/internal/docker/out/engine"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

const colimaRunning = `case "$1" in
--version) echo 'colima version 0.10.3' ;;
list) echo '{"name":"default","status":"Running","cpus":4,"memory":12884901888,"disk":64424509440}' ;;
ssh) echo 'Mem: 1073741824 536870912 1'; echo '10737418240 2147483648' ;;
start) sleep 0.3 ;;
esac`

func newTestHandler(t *testing.T, socket string) http.Handler {
	t.Helper()

	return testHandlerWithLogger(t, socket, zerolog.Nop())
}

func testHandlerWithLogger(t *testing.T, socket string, log zerolog.Logger) http.Handler {
	t.Helper()

	h, err := New(app.NewApplication(engine.New(socket), colima.New("")), ui.NewShell(log, Section), log)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	h.Mount(mux)

	return mux
}

func do(h http.Handler, method, target, form string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(form))
	r.Header.Set("HX-Request", "true")

	if form != "" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func events(t *testing.T, rec *httptest.ResponseRecorder) map[string]map[string]string {
	t.Helper()

	got := map[string]map[string]string{}
	if err := json.Unmarshal([]byte(rec.Header().Get("HX-Trigger")), &got); err != nil {
		t.Fatalf("HX-Trigger %q: %v", rec.Header().Get("HX-Trigger"), err)
	}

	return got
}

// row returns the table row containing text.
func row(body, text string) string {
	for part := range strings.SplitSeq(body, "<tr>") {
		if part, _, _ = strings.Cut(part, "</tr>"); strings.Contains(part, text) {
			return part
		}
	}

	return ""
}

func expect(t *testing.T, what, body string, want, unwanted []string) {
	t.Helper()

	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("%s: missing %q in\n%s", what, s, body)
		}
	}

	for _, s := range unwanted {
		if strings.Contains(body, s) {
			t.Errorf("%s: unexpected %q in\n%s", what, s, body)
		}
	}
}

func TestLists(t *testing.T) {
	h := newTestHandler(t, dockertest.Default().Start(t).Socket)

	body := do(h, http.MethodGet, "/docker/", "").Body.String()
	expect(t, "web", row(body, ">web<"), []string{"badge-ok", "Up 2 hours", "8080 → 80", ">Stop<", ">Restart<", ">Logs<"}, []string{">Remove<", "data-select", ">Start<"})
	expect(t, "old", row(body, ">old<"), []string{"badge-off", ">Start<", ">Remove<", "data-select"}, []string{">Stop<"})
	expect(t, "node", row(body, ">k3d-dev-server-0<"), []string{">Start<"}, []string{">Remove<", "data-select"})

	body = do(h, http.MethodGet, "/docker/images", "").Body.String()
	expect(t, "two tags", row(body, "two:1"), []string{"two:latest", "unused", "5.0 MiB", "frees 4.0 MiB", ">Remove<"}, nil)
	expect(t, "used", row(body, "web:1"), []string{"web, old"}, []string{">Remove<", "data-select"})
	expect(t, "k3s", row(body, "rancher/k3s"), []string{"k3d · dev"}, []string{">Remove<", "data-select"})

	body = do(h, http.MethodGet, "/docker/volumes", "").Body.String()
	expect(t, "spare", row(body, ">spare"), []string{`data-confirm-name="spare"`, "data-protected"}, nil)
	expect(t, "used volume", row(body, "db-data"), []string{"old", "shop"}, []string{">Remove<"})
}

func TestContainerGroups(t *testing.T) {
	d := dockertest.Default()
	d.Containers = append(d.Containers, dockertest.JSON{"Id": "c-alone", "Names": []string{"/alone"}, "State": "running"})
	h := newTestHandler(t, d.Start(t).Socket)

	body := do(h, http.MethodGet, "/docker/", "").Body.String()
	at := 0

	for _, s := range []string{
		"shop <span", "compose", "1 of 2 running", ">old<", ">web<",
		`icons.svg#lock`, " dev", "k3d", "0 of 1 running", ">k3d-dev-server-0<",
		"Other containers", "1 of 1 running", ">alone<",
	} {
		i := strings.Index(body[at:], s)
		if i < 0 {
			t.Fatalf("missing %q, or in the wrong order, in\n%s", s, body)
		}

		at += i
	}

	if n := strings.Count(body, "<tbody>"); n != 3 {
		t.Errorf("%d groups, want 3", n)
	}
}

func TestGroupActions(t *testing.T) {
	d := dockertest.Default()
	d.Containers = append(d.Containers, dockertest.JSON{"Id": "c-alone", "Names": []string{"/alone"}, "State": "running"})
	h := newTestHandler(t, d.Start(t).Socket)

	body := do(h, http.MethodGet, "/docker/", "").Body.String()
	if start, stop := strings.Count(body, ">Start all<"), strings.Count(body, ">Stop all<"); start != 2 || stop != 1 {
		t.Errorf("%d start and %d stop buttons, want 2 (shop, dev) and 1 (shop)", start, stop)
	}

	rec := do(h, http.MethodPost, "/docker/containers/act-group?project=shop&cluster=&action=stop", "")
	if rec.Code != http.StatusOK || events(t, rec)["notify"]["message"] != `Stopped 1 container of "shop".` || !slices.Equal(d.Changed(), []string{"POST /containers/c-web/stop"}) {
		t.Errorf("status %d, events %v, changes %v", rec.Code, events(t, rec), d.Changed())
	}
}

func TestFullPageAndFragment(t *testing.T) {
	h := newTestHandler(t, dockertest.Default().Start(t).Socket)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docker/images", nil))
	expect(t, "page", rec.Body.String(), []string{"<html", "<title>Images · Docker</title>", `<a href="/docker/images" class="current"`, "Docker is running"}, []string{"hx-swap-oob"})

	expect(t, "fragment", do(h, http.MethodGet, "/docker/images", "").Body.String(),
		[]string{"<title>Images · Docker</title>", `hx-swap-oob="true"`, `<a href="/docker/images" class="current"`}, []string{"<html"})
}

func TestActions(t *testing.T) {
	d := dockertest.Default()
	h := newTestHandler(t, d.Start(t).Socket)

	rec := do(h, http.MethodPost, "/docker/containers/act?id=c-web&action=restart", "")
	if rec.Code != http.StatusOK || events(t, rec)["notify"]["message"] != `Restarted "web".` || !slices.Equal(d.Changed(), []string{"POST /containers/c-web/restart"}) {
		t.Fatalf("status %d, events %v, changes %v", rec.Code, events(t, rec), d.Changed())
	}

	rec = do(h, http.MethodGet, "/docker/containers/logs?id=c-old", "")
	expect(t, "logs", rec.Body.String(), []string{"<h2>old</h2>", `class="dialog-error"`, "failed: &lt;no config&gt;"}, []string{"\x1b"})

	rec = do(h, http.MethodGet, "/docker/size?kind=volume&id=spare", "")
	expect(t, "size", rec.Body.String(), []string{`data-size="6291456"`, "6.0 MiB"}, nil)
}

func TestRemovals(t *testing.T) {
	d := dockertest.Default()
	h := newTestHandler(t, d.Start(t).Socket)

	for _, tc := range []struct{ target, form string }{
		{"/docker/containers/remove?id=c-web", ""},
		{"/docker/containers/remove", "id=c-old&id=c-node"},
		{"/docker/images/remove?id=sha256:web", ""},
		{"/docker/volumes/remove?id=db-data", "confirm=db-data"},
	} {
		if rec := do(h, http.MethodPost, tc.target, tc.form); rec.Code != http.StatusUnprocessableEntity || events(t, rec)["notify"]["level"] != "error" {
			t.Errorf("%s: status %d", tc.target, rec.Code)
		}
	}

	rec := do(h, http.MethodPost, "/docker/volumes/remove?id=spare", "")
	if rec.Code != http.StatusUnprocessableEntity || events(t, rec)["confirm-required"]["name"] != "spare" {
		t.Errorf("volume without name: status %d, events %v", rec.Code, events(t, rec))
	}

	if len(d.Changed()) != 0 {
		t.Fatalf("nothing should be removed yet: %v", d.Changed())
	}

	rec = do(h, http.MethodPost, "/docker/volumes/remove?id=spare", "confirm=spare")
	if rec.Code != http.StatusOK || events(t, rec)["notify"]["message"] != `Removed volume "spare".` {
		t.Errorf("volume: status %d, events %v", rec.Code, events(t, rec))
	}
}

func TestCleanupPage(t *testing.T) {
	d := dockertest.Default()
	h := newTestHandler(t, d.Start(t).Socket)

	expect(t, "preview", do(h, http.MethodGet, "/docker/cleanup", "").Body.String(),
		[]string{`value="c-old"`, `value="sha256:untagged" data-bytes="3145728" checked`, `value="spare"`, `data-to-type="1 volume"`, "Build cache", "k3d cluster dev", "14.0 MiB reclaimable</span>"},
		[]string{"c-web", "c-node", "k3d-dev-images", "0123abcd", "rancher/k3s", "k3d-tools"})

	rec := do(h, http.MethodPost, "/docker/cleanup", "container=c-old&container=c-web&cache=all")
	if got := events(t, rec)["notify"]; got["level"] != "success" || got["message"] != "Removed 1 item and the build cache, freed about 1.0 MiB. Skipped 1 that cannot be removed anymore." {
		t.Errorf("result %v", got)
	}

	rec = do(h, http.MethodPost, "/docker/cleanup", "volume=spare")
	if rec.Code != http.StatusUnprocessableEntity || events(t, rec)["confirm-required"]["name"] != "1 volume" {
		t.Errorf("volumes: status %d, events %v", rec.Code, events(t, rec))
	}
}

func TestDockerNotRunning(t *testing.T) {
	dockertest.Colima(t, colimaRunning)
	h := newTestHandler(t, "/nonexistent/docker.sock")

	for _, target := range []string{"/docker/", "/docker/images", "/docker/volumes", "/docker/cleanup"} {
		rec := do(h, http.MethodGet, target, "")
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", target, rec.Code)
		}

		expect(t, target, rec.Body.String(), []string{"Docker is not running", "Start Colima", "/docker/colima/act?action=start"}, nil)
	}
}

func TestColimaPage(t *testing.T) {
	dockertest.Colima(t, colimaRunning)

	d := dockertest.Default()
	d.Containers[0]["State"] = "running"
	h := newTestHandler(t, d.Start(t).Socket)

	expect(t, "running", do(h, http.MethodGet, "/docker/colima", "").Body.String(),
		[]string{"Running", "0.10.3", "29.10.2", "API in use</dt><dd>1.57", "1.40–1.57", "linux/arm64", "4 CPUs, 12.0 GiB memory, 60.0 GiB disk", "2 running containers will stop, including the k3d cluster dev.", "/docker/colima/usage"}, []string{"not applied yet", "load delay"})
	expect(t, "usage", do(h, http.MethodGet, "/docker/colima/usage", "").Body.String(), []string{"512.0 MiB of 1.0 GiB", "2.0 GiB of 10.0 GiB"}, nil)

	rec := do(h, http.MethodPost, "/docker/colima/act?action=start", "")
	expect(t, "starting", rec.Body.String(), []string{"Starting…", `hx-trigger="load delay`}, []string{">Stop<"})

	if got := rec.Header().Get("HX-Replace-Url"); got != "/docker/colima" {
		t.Errorf("HX-Replace-Url %q", got)
	}

	if rec = do(h, http.MethodPost, "/docker/colima/act?action=stop", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("second action: status %d", rec.Code)
	}

	expect(t, "poll", do(h, http.MethodGet, "/docker/colima/state", "").Body.String(), []string{`id="machine"`, `id="docker-state" hx-swap-oob="true"`}, []string{"docker-pages"})
}

func TestStoppedColimaVersion(t *testing.T) {
	dockertest.Colima(t, strings.Replace(colimaRunning, "Running", "Stopped", 1))
	h := newTestHandler(t, "/nonexistent/docker.sock")
	expect(t, "stopped", do(h, http.MethodGet, "/docker/colima", "").Body.String(),
		[]string{"Stopped", "0.10.3", ">Start<"}, []string{"Docker Engine", "API in use", "/docker/colima/usage"})
}

func TestColimaWithoutAnswerFromDocker(t *testing.T) {
	dockertest.Colima(t, colimaRunning)
	h := newTestHandler(t, "/nonexistent/docker.sock")

	expect(t, "warning", do(h, http.MethodGet, "/docker/colima", "").Body.String(), []string{"unknown which containers run", "0.10.3", "Docker Engine</dt><dd>Unavailable"}, []string{"No containers are running"})
}

func TestColimaStatusFailsDuringAction(t *testing.T) {
	dockertest.Colima(t, `[ "$1" = start ] && exec sleep 0.5
echo "machine is being created" >&2; exit 1`)
	h := newTestHandler(t, "/nonexistent/docker.sock")

	do(h, http.MethodPost, "/docker/colima/act?action=start", "")
	expect(t, "poll", do(h, http.MethodGet, "/docker/colima/state", "").Body.String(),
		[]string{"Starting…", `hx-trigger="load delay`}, []string{"being created", ">Start<"})
}

type logLines chan string

func (lines logLines) Write(b []byte) (int, error) {
	lines <- string(b)
	return len(b), nil
}

func TestColimaFailureAfterResponse(t *testing.T) {
	home := dockertest.Colima(t, colimaRunning+`
if [ "$1" = stop ]; then
	i=0
	while [ "$i" -lt 250 ]; do
		i=$((i+1))
		[ -f "$COLIMA_HOME/release" ] && break
		sleep 0.02
	done
	echo private-colima-error >&2
	exit 1
fi`)
	lines := make(logLines, 4)
	log := zerolog.New(lines).Level(zerolog.ErrorLevel)
	h := testHandlerWithLogger(t, dockertest.Default().Start(t).Socket, log)
	rec := do(h, http.MethodPost, "/docker/colima/act?action=stop", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("start action: %d", rec.Code)
	}
	if err := os.WriteFile(filepath.Join(home, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case line := <-lines:
		expect(t, "job log", line, []string{`"action":"stop"`, "stop machine: colima stop failed", "private-colima-error"}, nil)
	case <-time.After(5 * time.Second):
		t.Fatal("no failure logged after the request ended")
	}
	state := do(h, http.MethodGet, "/docker/colima/state", "")
	expect(t, "job state", state.Body.String(), nil, []string{"private-colima-error"})
}

func TestColimaMissing(t *testing.T) {
	dockertest.Colima(t, `echo "no such profile" >&2; exit 1`)
	h := newTestHandler(t, "/nonexistent/docker.sock")

	expect(t, "broken", do(h, http.MethodGet, "/docker/colima", "").Body.String(), []string{"Could not read Colima status"}, []string{"no such profile", ">Start<", ">Stop<"})
}

func TestMacUsage(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS")
	}

	h := newTestHandler(t, "/nonexistent/docker.sock") // also without Docker

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docker/", nil))
	expect(t, "page", rec.Body.String(), []string{`hx-get="/docker/mac"`}, nil)

	expect(t, "fragment of a page", do(h, http.MethodGet, "/docker/images", "").Body.String(), nil, []string{"/docker/mac"})
	expect(t, "usage", do(h, http.MethodGet, "/docker/mac", "").Body.String(), []string{"Memory", "CPU", "Disk", "% used</span>", "B left"}, []string{"Could not read"})
}

func TestRegisteredPages(t *testing.T) {
	dockertest.Colima(t, colimaRunning)
	h := newTestHandler(t, dockertest.Default().Start(t).Socket)
	for _, p := range pages {
		for _, fragment := range []bool{false, true} {
			r := httptest.NewRequest(http.MethodGet, link(p.Path), nil)
			if fragment {
				r.Header.Set("HX-Request", "true")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			body := w.Body.String()
			if w.Code != 200 || !strings.Contains(body, "<title>"+p.Title+" · Docker</title>") || strings.Contains(body, "<!doctype html>") == fragment || !strings.Contains(body, `aria-current="page"`) {
				t.Errorf("%s fragment=%t: status %d, unexpected page", p.Name, fragment, w.Code)
			}
		}
	}
}

func TestPartialRemovalKeepsCausePrivate(t *testing.T) {
	d := dockertest.Default()
	d.Refuse = map[string]string{"/images/sha256:untagged": "private-engine-error"}
	h := newTestHandler(t, d.Start(t).Socket)
	rec := do(h, http.MethodPost, "/docker/images/remove", "id=sha256:two&id=sha256:untagged")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d", rec.Code)
	}
	for _, text := range []string{rec.Body.String(), rec.Header().Get("HX-Trigger")} {
		expect(t, "partial removal", text, []string{"Removed 1 item"}, []string{"private-engine-error"})
	}
}

func TestCleanupFailureKeepsCausePrivate(t *testing.T) {
	d := dockertest.Default()
	d.Refuse = map[string]string{"/images/sha256:untagged": "private-engine-error"}
	var logs strings.Builder
	h := testHandlerWithLogger(t, d.Start(t).Socket, zerolog.New(&logs))
	rec := do(h, http.MethodPost, "/docker/cleanup", "image=sha256:untagged")
	var event map[string]any
	if err := json.Unmarshal([]byte(logs.String()), &event); err != nil {
		t.Fatal(err)
	}
	if event["build_cache"] != false {
		t.Fatalf("expected build_cache=false for image cleanup, got %v", event)
	}
	if strings.Count(logs.String(), "private-engine-error") != 1 || !strings.Contains(logs.String(), "DELETE /v1.57/images/sha256:untagged") {
		t.Fatalf("want one contextual cleanup failure, got %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), "private-engine-error") {
		t.Fatal("response contains backend cause")
	}
	expect(t, "cleanup", rec.Header().Get("HX-Trigger"), []string{"Failed: untagged"}, []string{"private-engine-error"})
}
