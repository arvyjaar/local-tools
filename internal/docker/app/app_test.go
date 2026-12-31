package app

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"local-tools/internal/docker/dockertest"
	"local-tools/internal/docker/out/colima"
	"local-tools/internal/docker/out/engine"
)

func newTestApplication(t *testing.T, d *dockertest.Docker) *Application {
	t.Helper()

	return NewApplication(engine.New(d.Start(t).Socket), colima.New(""))
}

func TestWhatCanBeRemoved(t *testing.T) {
	snap, err := readSnapshot(t.Context(), engine.New(dockertest.Default().Start(t).Socket), "")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]RemovalBlock{}
	for _, kind := range []Kind{KindContainer, KindImage, KindVolume} {
		for _, r := range snap.removables(kind) {
			got[r.id] = r.blocked
		}
	}
	want := map[string]RemovalBlock{
		"c-web": BlockRunning, "c-old": "", "c-node": BlockCluster,
		"sha256:web": BlockInUse, "sha256:two": "", "sha256:untagged": "",
		"sha256:k3s": BlockCluster, "sha256:tools": BlockCluster,
		"db-data": BlockInUse, "spare": "", "0123abcd": BlockCluster, "k3d-dev-images": BlockCluster,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("removal restrictions %v, want %v", got, want)
	}
}

func TestK3dWithoutLabels(t *testing.T) {
	d := dockertest.Default()
	d.Containers = nil // the cluster's containers are gone, its volume lost the labels
	d.Volumes = []dockertest.JSON{{"Name": "k3d-dev-images", "Size": 1}}

	snap, err := readSnapshot(t.Context(), engine.New(d.Start(t).Socket), "")
	if err != nil || snap.Volumes[0].Blocked == "" {
		t.Fatalf("volume %+v, %v", snap.Volumes, err)
	}

	for _, i := range snap.Images {
		if i.Blocked != "" {
			t.Errorf("without any cluster, %s can go, but: %s", i.Name(), i.Blocked)
		}
	}
}

func TestContainersInOrder(t *testing.T) {
	list, err := newTestApplication(t, dockertest.Default()).Inventory.Containers(t.Context())
	if err != nil || len(list) != 3 || list[0].Name != "old" || list[1].Name != "web" || list[2].Name != "k3d-dev-server-0" {
		t.Fatalf("containers %+v, %v", list, err)
	}

	if len(list[1].Ports) != 3 || list[1].Ports[0].PublicPort != 8080 || list[1].Ports[1].IP != "::" {
		t.Fatalf("ports %v", list[1].Ports)
	}
}

func TestActAndLogs(t *testing.T) {
	d := dockertest.Default()
	s := newTestApplication(t, d)

	for _, action := range []string{"start", "stop", "restart"} {
		if name, err := s.Containers.Act(t.Context(), "c-web", action); err != nil || name != "web" {
			t.Fatalf("%s: %q, %v", action, name, err)
		}
	}

	for _, bad := range [][2]string{{"c-web", "kill"}, {"gone", "start"}} {
		if _, err := s.Containers.Act(t.Context(), bad[0], bad[1]); err == nil {
			t.Fatalf("%v should fail", bad)
		}
	}

	if want := []string{"POST /containers/c-web/start", "POST /containers/c-web/stop", "POST /containers/c-web/restart"}; !slices.Equal(d.Changed(), want) {
		t.Fatalf("changes %v", d.Changed())
	}

	if c, text, err := s.Containers.Logs(t.Context(), "c-old"); err != nil || c.Name != "old" || text != "\x1b[31mfailed\x1b[0m: <no config>\r\n" {
		t.Fatalf("logs %q, %v", text, err)
	}
}

func TestRemove(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   Kind
		ids    []string
		typed  string
		want   []string // changes in Docker; none means a refusal
		reason RemovalBlock
		err    error
	}{
		{"stopped container", KindContainer, []string{"c-old"}, "", []string{"DELETE /containers/c-old"}, "", nil},
		{"running container", KindContainer, []string{"c-web"}, "", nil, BlockRunning, nil},
		{"one of two is running", KindContainer, []string{"c-old", "c-web"}, "", nil, BlockRunning, nil},
		{"cluster node", KindContainer, []string{"c-node"}, "", nil, BlockCluster, nil},
		{"unknown container", KindContainer, []string{"nope"}, "", nil, "", ErrResourceMissing},
		{"all tags of an image", KindImage, []string{"sha256:two"}, "", []string{"DELETE /images/two:1", "DELETE /images/two:latest"}, "", nil},
		{"untagged image", KindImage, []string{"sha256:untagged"}, "", []string{"DELETE /images/sha256:untagged"}, "", nil},
		{"used image", KindImage, []string{"sha256:web"}, "", nil, BlockInUse, nil},
		{"cluster image", KindImage, []string{"sha256:k3s"}, "", nil, BlockCluster, nil},
		{"volume with its name", KindVolume, []string{"spare"}, "spare", []string{"DELETE /volumes/spare"}, "", nil},
		{"used volume", KindVolume, []string{"db-data"}, "db-data", nil, BlockInUse, nil},
		{"cluster data", KindVolume, []string{"0123abcd"}, "0123abcd", nil, BlockCluster, nil},
		{"nothing", KindVolume, nil, "", nil, "", ErrEmptySelection},
	} {
		d := dockertest.Default()

		_, err := newTestApplication(t, d).Removal.Remove(t.Context(), tc.kind, tc.ids, tc.typed)
		var denied RemovalDenied
		if tc.reason != "" {
			if !errors.As(err, &denied) || denied.Reason != tc.reason {
				t.Errorf("%s: got %v, want %v", tc.name, err, tc.reason)
			}
		} else if !errors.Is(err, tc.err) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.err)
		}

		if !slices.Equal(d.Changed(), tc.want) {
			t.Errorf("%s: changes %v, want %v", tc.name, d.Changed(), tc.want)
		}
	}
}

func TestVolumesNeedTheirName(t *testing.T) {
	d := dockertest.Default()
	d.Volumes = append(d.Volumes, dockertest.JSON{"Name": "spare2", "Size": 1})
	s := newTestApplication(t, d)

	for _, tc := range []struct {
		ids  []string
		want string
	}{{[]string{"spare"}, "spare"}, {[]string{"spare", "spare2"}, "2 items"}} {
		for _, typed := range []string{"", "wrong"} {
			var confirm ConfirmRequired
			if _, err := s.Removal.Remove(t.Context(), KindVolume, tc.ids, typed); !errors.As(err, &confirm) || confirm.Name != tc.want {
				t.Fatalf("%v typed %q: %v", tc.ids, typed, err)
			}
		}
	}

	if len(d.Changed()) != 0 {
		t.Fatalf("changes %v", d.Changed())
	}
}

func TestSizesShareOneRequest(t *testing.T) {
	d := dockertest.Default()
	application := newTestApplication(t, d)
	ctx := t.Context()
	check := func(wantRequests int) {
		t.Helper()
		size, ok, err := application.Usage.Size(ctx, KindVolume, "db-data")
		if err != nil || !ok || size != 7000 {
			t.Fatalf("volume: %d, %v, %v", size, ok, err)
		}
		if got := d.UsageRequests(); got != wantRequests {
			t.Fatalf("got %d usage requests, want %d", got, wantRequests)
		}
	}
	check(1)
	check(1)
	if _, err := application.Removal.Remove(ctx, KindVolume, []string{"spare"}, "spare"); err != nil {
		t.Fatal(err)
	}
	check(2)
	if _, err := application.Cleanup.Preview(ctx); err != nil {
		t.Fatal(err)
	}
	check(3)
}

func TestSizesTimeOutOnce(t *testing.T) {
	d := dockertest.Default()
	d.UsageDelay = 200 * time.Millisecond
	usage := NewUsageService(engine.New(d.Start(t).Socket))
	usage.timeout = 50 * time.Millisecond

	for range 3 {
		if _, _, err := usage.Size(t.Context(), KindVolume, "any"); err == nil {
			t.Fatal("no answer should be an error")
		}
	}

	if n := d.UsageRequests(); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

func TestCleanupPreview(t *testing.T) {
	p, err := newTestApplication(t, dockertest.Default()).Cleanup.Preview(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(p.Stopped) != 1 || p.Stopped[0].ID != "c-old" ||
		len(p.Untagged) != 1 || p.Untagged[0].ID != "sha256:untagged" ||
		len(p.Unused) != 1 || p.Unused[0].ID != "sha256:two" ||
		len(p.Volumes) != 1 || p.Volumes[0].Name != "spare" {
		t.Fatalf("unexpected cleanup candidates: %+v", p)
	}
	if p.BuildCache != 1<<20 || !slices.Equal(p.Clusters, []string{"dev"}) {
		t.Errorf("cache %d, clusters %v", p.BuildCache, p.Clusters)
	}
	if size := p.Unused[0].Freed; size != 4<<20 {
		t.Errorf("an image counts without its shared part, got %d", size)
	}
}

func TestCleanup(t *testing.T) {
	d := dockertest.Default()
	d.Refuse = map[string]string{"/images/sha256:untagged": "image is busy"}
	s := newTestApplication(t, d)

	// c-web runs again, c-node and k3d-dev-images belong to the cluster, one image is refused.
	sel := Selection{
		Containers: []string{"c-old", "c-web", "c-node"}, Images: []string{"sha256:untagged", "sha256:two"},
		Volumes: []string{"spare", "k3d-dev-images"}, BuildCache: true,
	}

	var confirm ConfirmRequired
	if _, err := s.Cleanup.Execute(t.Context(), sel, "2 items"); !errors.As(err, &confirm) || confirm.Name != "2 volumes" || len(d.Changed()) != 0 {
		t.Fatalf("without the count: %v, changes %v", err, d.Changed())
	}

	r, err := s.Cleanup.Execute(t.Context(), sel, "2 volumes")
	if err != nil {
		t.Fatal(err)
	}

	if want := int64(1024 + 4<<20 + 6<<20 + 1<<20); r.Removed != 3 || r.Skipped != 3 || r.Freed != want {
		t.Errorf("result %+v, want 3 removed, 3 skipped, %d freed", r, want)
	}

	if len(r.Failed) != 1 || !strings.Contains(r.Failed[0].Err.Error(), "image is busy") {
		t.Errorf("failed %v", r.Failed)
	}

	want := []string{"DELETE /containers/c-old", "DELETE /images/two:1", "DELETE /images/two:latest", "DELETE /volumes/spare", "POST /build/prune"}
	if !slices.Equal(d.Changed(), want) {
		t.Errorf("changes %v\nwant    %v", d.Changed(), want)
	}
}

const colimaScript = `case "$1" in
list) echo '{"name":"default","status":"Running","cpus":4,"memory":12884901888,"disk":64424509440}' ;;
start) while [ ! -e "$COLIMA_HOME/go" ]; do sleep 0.02; done ;;
stop) echo "cannot stop" >&2; exit 1 ;;
esac`

func waitUntil(t *testing.T, s *Application) Machine {
	t.Helper()

	for range 200 {
		m, err := s.Machine.Status(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if m.Doing == "" {
			return m
		}

		time.Sleep(20 * time.Millisecond)
	}

	t.Fatal("the action does not end")

	return Machine{}
}

func TestMachine(t *testing.T) {
	home := dockertest.Colima(t, colimaScript)
	_ = os.MkdirAll(filepath.Join(home, "default"), 0o755)
	config := filepath.Join(home, "default", "colima.yaml")
	_ = os.WriteFile(config, []byte("cpu: 6\nmemory: 12\ndisk: 60\n"), 0o644)

	d := dockertest.Default()
	d.Containers[0]["State"] = "running" // the cluster's node
	s := newTestApplication(t, d)

	m, err := s.Machine.Status(t.Context())
	if err != nil || !m.Running || !m.Outdated || m.Configured.CPUs != 6 || m.Active != 2 || !slices.Equal(m.Clusters, []string{"dev"}) {
		t.Fatalf("machine %+v, %v", m, err)
	}

	_ = os.WriteFile(config, []byte("cpu: 4\nmemory: 12\n"), 0o644)

	if m, _ = s.Machine.Status(t.Context()); m.Outdated {
		t.Fatal("the same size, with disk not configured, is up to date")
	}

	for disk, want := range map[string]bool{"40": false, "80": true} { // Colima ignores a smaller disk
		_ = os.WriteFile(config, []byte("cpu: 4\nmemory: 12\ndisk: "+disk+"\n"), 0o644)

		if m, _ = s.Machine.Status(t.Context()); m.Outdated != want {
			t.Errorf("disk %s instead of 60: outdated %v", disk, m.Outdated)
		}
	}
}

func TestControlMachine(t *testing.T) {
	home := dockertest.Colima(t, colimaScript)
	s := newTestApplication(t, dockertest.Default())

	if _, err := s.Machine.Control("delete"); err == nil {
		t.Fatal("only start, stop and restart are allowed")
	}

	started, err := s.Machine.Control("start")
	if err != nil {
		t.Fatal(err)
	}

	if m, err := s.Machine.Status(t.Context()); err != nil || m.Doing != "start" {
		t.Fatalf("machine %+v, %v", m, err)
	}

	var busy MachineBusy
	if _, err := s.Machine.Control("stop"); !errors.As(err, &busy) || busy.Action != "start" {
		t.Fatalf("second action: %v", err)
	}

	_ = os.WriteFile(filepath.Join(home, "go"), nil, 0o644)

	if m := waitUntil(t, s); m.Failed {
		t.Fatal("start failed")
	}

	if err := <-started; err != nil {
		t.Fatal(err)
	}
	stopped, err := s.Machine.Control("stop")
	if err != nil {
		t.Fatal(err)
	}

	if m := waitUntil(t, s); !m.Failed {
		t.Fatal("missing failure state")
	}
	var exit *exec.ExitError
	if err := <-stopped; !errors.As(err, &exit) || !strings.Contains(err.Error(), "stop machine: colima stop failed") {
		t.Fatalf("missing action context or command cause: %v", err)
	}
}

func TestIndependentResourceFailures(t *testing.T) {
	for _, failed := range []string{"/volumes", "/images/json"} {
		t.Run(failed, func(t *testing.T) {
			d := dockertest.Default()
			d.Refuse = map[string]string{failed: "unavailable"}
			s := newTestApplication(t, d)
			ctx := t.Context()
			if _, err := s.Inventory.Containers(ctx); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.Containers.Logs(ctx, "c-old"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Containers.Act(ctx, "c-old", "start"); err != nil {
				t.Fatal(err)
			}
			_, imagesErr := s.Inventory.Images(ctx)
			_, volumesErr := s.Inventory.Volumes(ctx)
			if (imagesErr != nil) != (failed == "/images/json") || (volumesErr != nil) != (failed == "/volumes") {
				t.Fatalf("images %v, volumes %v", imagesErr, volumesErr)
			}
			if _, err := s.Cleanup.Preview(ctx); err == nil {
				t.Fatal("cleanup requires complete inventory")
			}
		})
	}
}
