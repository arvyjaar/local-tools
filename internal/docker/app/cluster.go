package app

import (
	"maps"
	"slices"
	"strings"
)

const labelCluster = "k3d.cluster"

// clusterOf returns the k3d cluster in labels, "k3d" for things shared by clusters, or "".
func clusterOf(labels map[string]string) string {
	if name := labels[labelCluster]; name != "" {
		return name
	}

	if labels["app"] == "k3d" {
		return "k3d"
	}

	return ""
}

func isK3dImage(tag string) bool {
	return strings.HasPrefix(tag, "rancher/k3s:") || strings.HasPrefix(tag, "ghcr.io/k3d-io/")
}

// clusters names the k3d clusters among the containers that keep accepts.
func (s snapshot) clusters(keep func(Container) bool) []string {
	names := map[string]bool{}

	for _, c := range s.Containers {
		if c.Cluster != "" && keep(c) {
			names[c.Cluster] = true
		}
	}

	return slices.Sorted(maps.Keys(names))
}
