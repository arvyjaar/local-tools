package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"local-tools/internal/docker/out/engine"
)

// derive works out what uses what, what belongs to a k3d cluster, and what cannot be removed.
func derive(containers []engine.Container, images []engine.Image, volumes []engine.Volume) snapshot {
	var (
		snap          snapshot
		imageUsers    = map[string][]string{} // image ID -> container names
		volumeUsers   = map[string][]string{}
		imageCluster  = map[string]string{}
		volumeCluster = map[string]string{}
		anyCluster    = false
	)

	for _, c := range containers {
		item := Container{
			ID: c.ID, Name: shortID(c.ID), Image: c.Image, State: c.State, Status: c.Status, Ports: c.Ports,
			Project: c.Labels[labelProject], Cluster: clusterOf(c.Labels), Created: time.Unix(c.Created, 0),
			labels: c.Labels,
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], "/")
		}

		item.Blocked = containerBlock(item)
		imageUsers[c.ImageID] = append(imageUsers[c.ImageID], item.Name)

		if item.Cluster != "" {
			anyCluster = true
			imageCluster[c.ImageID] = item.Cluster
		}

		for _, m := range c.Mounts {
			if m.Type != "volume" {
				continue
			}

			volumeUsers[m.Name] = append(volumeUsers[m.Name], item.Name)

			if item.Cluster != "" { // the cluster's data is in unnamed volumes without labels
				volumeCluster[m.Name] = item.Cluster
			}
		}

		snap.Containers = append(snap.Containers, item)
	}

	for _, i := range images {
		item := Image{
			ID: i.ID, Size: i.Size, Freed: i.Size - max(i.SharedSize, 0), Created: time.Unix(i.Created, 0),
			UsedBy: imageUsers[i.ID], Cluster: imageCluster[i.ID],
		}

		for _, tag := range i.RepoTags {
			if tag != "<none>:<none>" {
				item.Tags = append(item.Tags, tag)
			}
		}

		// While there is a cluster, also keep k3d's helper images, which run only now and then.
		if item.Cluster == "" && anyCluster && slices.ContainsFunc(item.Tags, isK3dImage) {
			item.Cluster = "k3d"
		}

		item.Blocked = resourceBlock(item.Cluster, item.UsedBy)
		snap.Images = append(snap.Images, item)
	}

	for _, v := range volumes {
		item := Volume{
			Name: v.Name, Project: v.Labels[labelProject], Created: v.CreatedAt,
			UsedBy: volumeUsers[v.Name], Cluster: cmp.Or(clusterOf(v.Labels), volumeCluster[v.Name]),
		}

		if item.Cluster == "" && strings.HasPrefix(v.Name, "k3d-") {
			item.Cluster = "k3d"
		}

		item.Blocked = resourceBlock(item.Cluster, item.UsedBy)
		snap.Volumes = append(snap.Volumes, item)
	}

	// Things that belong together stand together: compose projects, k3d clusters, then the rest.
	slices.SortFunc(snap.Containers, func(a, b Container) int {
		if a.Grouped() != b.Grouped() {
			if a.Grouped() {
				return -1
			}

			return 1
		}

		return cmp.Or(cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Name, b.Name))
	})
	slices.SortFunc(snap.Images, func(a, b Image) int {
		return cmp.Or(cmp.Compare(min(len(b.Tags), 1), min(len(a.Tags), 1)), cmp.Compare(a.Name(), b.Name()))
	})
	slices.SortFunc(snap.Volumes, func(a, b Volume) int { return cmp.Compare(a.Name, b.Name) })

	return snap
}

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")

	return id[:min(len(id), 12)]
}
