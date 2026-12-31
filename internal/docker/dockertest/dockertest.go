// Package dockertest stands in for Docker and Colima in tests: a small Docker API on a Unix socket,
// and a script as the colima command.
package dockertest

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// JSON is one object of Docker's API.
type JSON = map[string]any

// Docker answers from the lists below and records every request that changes something.
type Docker struct {
	Socket string

	mu         sync.Mutex
	Containers []JSON
	Images     []JSON
	Volumes    []JSON
	BuildCache int64
	Refuse     map[string]string // path suffix -> message of the refusal
	Changes    []string          // e.g. "DELETE /containers/c1"
	UsageDelay time.Duration     // before answering with the sizes
	usages     int
}

// Default is a Docker with a bit of everything:
//   - web runs, old has exited; both belong to compose project shop; db-data is used by old
//   - a stopped k3d cluster "dev": one node with an unnamed volume, and an images volume
//   - an unused image with two tags, an untagged one, and the unused volume spare
func Default() *Docker {
	project := JSON{"com.docker.compose.project": "shop"}
	k3d := JSON{"app": "k3d", "k3d.cluster": "dev", "k3d.role": "server"}

	return &Docker{
		Containers: []JSON{
			{"Id": "c-node", "Names": []string{"/k3d-dev-server-0"}, "Image": "rancher/k3s:v1", "ImageID": "sha256:k3s", "State": "exited", "Status": "Exited (0)", "Labels": k3d,
				"Mounts": []JSON{{"Type": "volume", "Name": "0123abcd"}, {"Type": "volume", "Name": "k3d-dev-images"}}, "SizeRw": 10},
			{"Id": "c-web", "Names": []string{"/web"}, "Image": "web:1", "ImageID": "sha256:web", "State": "running", "Status": "Up 2 hours", "Labels": project, "SizeRw": 2048,
				"Ports": []JSON{{"IP": "0.0.0.0", "PrivatePort": 80, "PublicPort": 8080, "Type": "tcp"}, {"IP": "::", "PrivatePort": 80, "PublicPort": 8080, "Type": "tcp"}, {"PrivatePort": 443, "Type": "tcp"}}},
			{"Id": "c-old", "Names": []string{"/old"}, "Image": "web:1", "ImageID": "sha256:web", "State": "exited", "Status": "Exited (1) 3 days ago", "Labels": project,
				"Mounts": []JSON{{"Type": "volume", "Name": "db-data"}, {"Type": "bind"}}, "SizeRw": 1024},
		},
		Images: []JSON{
			{"Id": "sha256:k3s", "RepoTags": []string{"rancher/k3s:v1"}, "Size": 500, "SharedSize": 0},
			{"Id": "sha256:tools", "RepoTags": []string{"ghcr.io/k3d-io/k3d-tools:5"}, "Size": 20, "SharedSize": 0},
			{"Id": "sha256:web", "RepoTags": []string{"web:1"}, "Size": 100, "SharedSize": 0},
			{"Id": "sha256:two", "RepoTags": []string{"two:1", "two:latest"}, "Size": 5 << 20, "SharedSize": 1 << 20},
			{"Id": "sha256:untagged", "RepoTags": []string{}, "Size": 3 << 20, "SharedSize": -1},
		},
		Volumes: []JSON{
			{"Name": "0123abcd", "Size": 9000},
			{"Name": "k3d-dev-images", "Labels": JSON{"app": "k3d", "k3d.cluster": "dev"}, "Size": 9000},
			{"Name": "db-data", "Labels": project, "Size": 7000},
			{"Name": "spare", "Size": 6 << 20},
		},
		BuildCache: 1 << 20,
	}
}

// Start serves d until the test ends.
func (d *Docker) Start(t *testing.T) *Docker {
	t.Helper()

	dir, err := os.MkdirTemp("", "docker") // t.TempDir is too long for a socket path on macOS
	if err != nil {
		t.Fatal(err)
	}

	d.Socket = filepath.Join(dir, "d.sock")

	l, err := net.Listen("unix", d.Socket)
	if err != nil {
		t.Fatal(err)
	}

	srv := &http.Server{Handler: d}
	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() { _ = srv.Close(); _ = os.RemoveAll(dir) })

	return d
}

// Changed returns the recorded changes.
func (d *Docker) Changed() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return slices.Clone(d.Changes)
}

// UsageRequests returns how often the sizes were asked for.
func (d *Docker) UsageRequests() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.usages
}

func (d *Docker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if r.URL.Path == "/_ping" {
		w.Header().Set("API-Version", "1.57")
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/v1.57/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	path = "/" + path

	for suffix, message := range d.Refuse {
		if strings.HasSuffix(path, suffix) {
			w.WriteHeader(http.StatusConflict)
			reply(w, JSON{"message": message})

			return
		}
	}

	if r.Method != http.MethodGet {
		d.Changes = append(d.Changes, r.Method+" "+path)
	}

	switch {
	case path == "/version":
		reply(w, JSON{"Version": "29.10.2", "ApiVersion": "1.57", "MinAPIVersion": "1.40", "Os": "linux", "Arch": "arm64"})
	case path == "/containers/json":
		reply(w, d.Containers)
	case path == "/images/json":
		reply(w, d.Images)
	case path == "/volumes":
		reply(w, JSON{"Volumes": d.Volumes})
	case path == "/system/df":
		d.usages++
		time.Sleep(d.UsageDelay)

		volumes := []JSON{}
		for _, v := range d.Volumes {
			volumes = append(volumes, JSON{"Name": v["Name"], "UsageData": JSON{"Size": v["Size"]}})
		}

		reply(w, JSON{
			"ContainerUsage":  JSON{"Items": d.Containers},
			"VolumeUsage":     JSON{"Items": volumes},
			"BuildCacheUsage": JSON{"Items": []JSON{{"Size": d.BuildCache}}},
		})
	case path == "/build/prune":
		reply(w, JSON{"SpaceReclaimed": d.BuildCache})
	case strings.HasSuffix(path, "/logs"):
		_, _ = io.WriteString(w, "\x1b[31mfailed\x1b[0m: <no config>\r\n")
	case strings.HasPrefix(path, "/containers/") && r.Method == http.MethodGet:
		reply(w, JSON{"Config": JSON{"Tty": true}})
	}
}

func reply(w http.ResponseWriter, value any) { _ = json.NewEncoder(w).Encode(value) }

// Colima makes script the colima command, with an own folder for its files, whose path it returns.
func Colima(t *testing.T, script string) string {
	t.Helper()

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "colima"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("COLIMA_HOME", home)
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))

	return home
}
