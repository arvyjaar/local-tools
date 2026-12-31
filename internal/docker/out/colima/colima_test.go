package colima

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestClient uses script in place of the colima command.
func newTestClient(t *testing.T, script string) *Client {
	t.Helper()

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "colima"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("COLIMA_HOME", home)
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))

	return New("")
}

func TestStatus(t *testing.T) {
	c := newTestClient(t, `[ "$*" = "list --json" ] || exit 1
echo '{"name":"other","status":"Stopped","cpus":2,"memory":1,"disk":1}'
echo '{"name":"default","status":"Running","cpus":4,"memory":100,"disk":200}'`)

	if s, err := c.Status(t.Context()); err != nil || !s.Exists || !s.Running || s.Size != (Size{4, 100, 200}) {
		t.Fatalf("status %+v, %v", s, err)
	}

	c.profile = "missing"
	if s, err := c.Status(t.Context()); err != nil || s.Exists {
		t.Fatalf("missing profile: %+v, %v", s, err)
	}
}

func TestConfiguredSize(t *testing.T) {
	c := newTestClient(t, "")
	if _, err := c.ConfiguredSize(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no file: %v", err)
	}

	_ = os.MkdirAll(filepath.Dir(c.ConfigFile()), 0o755)
	_ = os.WriteFile(c.ConfigFile(), []byte("# cpu: 9\ncpu: 6 # cores\ndisk: 150\nmemory: 1.5\nrootDisk: 20\nkubernetes:\n  cpu: 3\n"), 0o644)

	if s, err := c.ConfiguredSize(); err != nil || s != (Size{6, 3 << 29, 150 << 30}) {
		t.Fatalf("size %+v, %v", s, err)
	}
}

func TestUsage(t *testing.T) {
	c := newTestClient(t, `[ "$1 $2 $3" = "ssh --profile default" ] || exit 1
echo 'Mem:     1000 300 600 1 100 700'
echo '5000 2000'`)

	if u, err := c.Usage(t.Context()); err != nil || u != (Usage{300, 1000, 2000, 5000}) {
		t.Fatalf("usage %+v, %v", u, err)
	}
}

func TestRun(t *testing.T) {
	c := newTestClient(t, `[ "$*" = "start --profile default" ] && exit 0
for i in 1 2 3 4 5 6 7 8 9 10; do echo "line $i" >&2; done; exit 1`)

	if err := c.Run("start"); err != nil {
		t.Fatal(err)
	}

	if err := c.Run("stop"); err == nil || !strings.Contains(err.Error(), "line 10") || strings.Contains(err.Error(), "line 2\n") {
		t.Fatalf("a failure should end with the last lines: %v", err)
	}
}

// The test runs itself as the app, kills that while colima works, and expects colima to finish.
func TestRunSurvivesTheApp(t *testing.T) {
	if os.Getenv("ACT_AS_APP") != "" {
		_ = New("").Run("start")

		return
	}

	c := newTestClient(t, `echo begun; touch "$COLIMA_HOME/begun"
while [ ! -e "$COLIMA_HOME/killed" ]; do sleep 0.05; done
echo more; echo more >&2; touch "$COLIMA_HOME/finished"`)

	appears := func(name string) bool {
		for range 100 {
			if _, err := os.Stat(filepath.Join(c.home, name)); err == nil {
				return true
			}

			time.Sleep(50 * time.Millisecond)
		}

		return false
	}

	app := exec.Command(os.Args[0], "-test.run=^TestRunSurvivesTheApp$")
	app.Env = append(os.Environ(), "ACT_AS_APP=1")

	if err := app.Start(); err != nil {
		t.Fatal(err)
	}

	begun := appears("begun")
	_ = app.Process.Kill()
	_ = app.Wait()
	_ = os.WriteFile(filepath.Join(c.home, "killed"), nil, 0o644)

	if !begun || !appears("finished") {
		t.Fatalf("colima stopped along with the app (begun: %v)", begun)
	}
}

func TestFindsProgramsNextToColima(t *testing.T) {
	c := newTestClient(t, "limactl")
	if err := os.WriteFile(filepath.Join(c.home, "limactl"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "/usr/bin:/bin")

	if _, err := c.Status(t.Context()); err != nil {
		t.Error(err)
	}

	if err := c.Run("start"); err != nil {
		t.Error(err)
	}
}

func TestQueryEndsWithItsContext(t *testing.T) {
	c := newTestClient(t, "sleep 20 & wait") // the child keeps the output open

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	begin := time.Now()
	if _, err := c.Usage(ctx); err == nil || time.Since(begin) > 5*time.Second {
		t.Fatalf("returned %v after %v", err, time.Since(begin))
	}
}

func TestFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("COLIMA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")

	if got := folder(); got != "/xdg/colima" {
		t.Errorf("without ~/.colima: %q", got)
	}

	_ = os.Mkdir(filepath.Join(home, ".colima"), 0o755)

	if got := folder(); got != filepath.Join(home, ".colima") {
		t.Errorf("with ~/.colima: %q", got)
	}
}

func TestNotInstalled(t *testing.T) {
	c := &Client{profile: "default"}
	if _, err := c.Status(t.Context()); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}

	if err := c.Run("start"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
}
