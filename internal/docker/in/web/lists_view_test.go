package web

import (
	"slices"
	"testing"

	"local-tools/internal/docker/app"
)

func TestPortPresentation(t *testing.T) {
	ports := []app.Port{
		{PublicPort: 8080, PrivatePort: 80, Type: "tcp", IP: "::"},
		{PublicPort: 0, PrivatePort: 443, Type: "tcp"},
		{PublicPort: 8080, PrivatePort: 80, Type: "tcp", IP: "0.0.0.0"},
		{PublicPort: 5353, PrivatePort: 53, Type: "udp"}}
	before := slices.Clone(ports)
	got := containerView(app.Container{Ports: ports}).Ports
	if !slices.Equal(got, []string{"5353 → 53/udp", "8080 → 80"}) || !slices.Equal(ports, before) {
		t.Fatalf("got %v, input %v", got, ports)
	}
}
func TestProtectionDetails(t *testing.T) {
	images := buildImages([]app.Image{{Blocked: app.BlockInUse, UsedBy: []string{"web", "old"}}, {Blocked: app.BlockCluster, Cluster: "dev"}})
	if images.Removable || images.Items[0].Blocked != "it is used by web, old" || images.Items[1].Blocked != `it belongs to the k3d cluster "dev"` {
		t.Fatalf("unexpected protection %+v", images)
	}
}
