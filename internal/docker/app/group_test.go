package app

import (
	"slices"
	"strings"
	"testing"

	"local-tools/internal/docker/dockertest"
)

func groupDocker(state string) *dockertest.Docker {
	compose := func(name, dependsOn string) dockertest.JSON {
		return dockertest.JSON{"Id": name, "Names": []string{"/" + name}, "State": state, "Labels": dockertest.JSON{
			labelProject: "shop", labelService: name, labelDependsOn: dependsOn}}
	}
	k3d := func(name, role string) dockertest.JSON {
		return dockertest.JSON{"Id": name, "Names": []string{"/" + name}, "State": state, "Labels": dockertest.JSON{
			"app": "k3d", labelCluster: "dev", labelRole: role}}
	}
	oneOff := compose("a-run", "")
	oneOff["Labels"].(dockertest.JSON)[labelOneOff] = "True"

	return &dockertest.Docker{Containers: []dockertest.JSON{
		compose("api", "db:service_healthy:false"), compose("db", ""), compose("web", "api:service_started:false,db:service_started:false"),
		oneOff,
		k3d("agent", "agent"), k3d("lb", "loadbalancer"), k3d("registry", "registry"), k3d("server", "server"),
		{"Id": "alone", "Names": []string{"/alone"}, "State": state},
	}}
}

func TestActGroup(t *testing.T) {
	for _, tc := range []struct {
		name, state, project, cluster, action string
		want                                  []string
	}{
		{"start project", "exited", "shop", "", "start", []string{"db", "api", "web"}},
		{"start cluster", "exited", "", "dev", "start", []string{"registry", "server", "agent", "lb"}},
		{"stop cluster", "running", "", "dev", "stop", []string{"lb", "agent", "server", "registry"}},
		{"already running", "running", "shop", "", "start", nil},
		{"already stopped", "exited", "shop", "", "stop", nil},
	} {
		d := groupDocker(tc.state)

		n, err := newTestApplication(t, d).Containers.ActGroup(t.Context(), tc.project, tc.cluster, tc.action)
		if err != nil || n != len(tc.want) {
			t.Errorf("%s: %d, %v", tc.name, n, err)
		}

		var want []string
		for _, id := range tc.want {
			want = append(want, "POST /containers/"+id+"/"+tc.action)
		}

		if !slices.Equal(d.Changed(), want) {
			t.Errorf("%s: changes %v, want %v", tc.name, d.Changed(), want)
		}
	}
}

func TestActGroupRefusals(t *testing.T) {
	d := groupDocker("exited")
	s := newTestApplication(t, d)

	for _, bad := range [][3]string{{"", "", "stop"}, {"gone", "", "start"}, {"shop", "", "kill"}} {
		if _, err := s.Containers.ActGroup(t.Context(), bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%v should fail", bad)
		}
	}

	if len(d.Changed()) != 0 {
		t.Errorf("changes %v", d.Changed())
	}
}

func TestActGroupStopsAtFailure(t *testing.T) {
	d := groupDocker("exited")
	d.Refuse = map[string]string{"/api/start": "port is taken"}

	n, err := newTestApplication(t, d).Containers.ActGroup(t.Context(), "shop", "", "start")
	if n != 1 || err == nil || !strings.Contains(err.Error(), "api: POST /v1.57/containers/api/start: Docker: port is taken") {
		t.Fatalf("%d, %v", n, err)
	}

	if want := []string{"POST /containers/db/start"}; !slices.Equal(d.Changed(), want) {
		t.Errorf("changes %v", d.Changed())
	}
}

func TestStartOrderWithCircle(t *testing.T) {
	a := Container{labels: map[string]string{labelService: "a", labelDependsOn: "b:x:false"}}
	b := Container{labels: map[string]string{labelService: "b", labelDependsOn: "a:x:false"}}

	n := 0
	for _, step := range startOrder([]Container{a, b}) {
		n += len(step)
	}

	if n != 2 {
		t.Fatalf("%d containers, want 2", n)
	}
}
