package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"local-tools/internal/docker/out/engine"
)

// Port retains the complete Docker binding, including its address and protocol.
type Port = engine.Port

// Container tracks membership and the current removal restriction.
type Container struct {
	ID      string
	Name    string
	Image   string
	State   string // as Docker calls it: running, exited, ...
	Status  string // e.g. "Up 2 hours"
	Ports   []Port
	Project string // of docker compose
	Cluster string
	Created time.Time
	Blocked RemovalBlock
	labels  map[string]string
}

// Grouped reports whether the container belongs to a compose project or a k3d cluster.
func (c Container) Grouped() bool { return c.Project != "" || c.Cluster != "" }

// Active reports whether the container has running processes, so it can be stopped.
func (c Container) Active() bool {
	return c.State == "running" || c.State == "paused" || c.State == "restarting"
}

// Startable reports whether starting its whole group starts the container too. Those left behind by
// "docker compose run" did their one job already.
func (c Container) Startable() bool {
	return (c.State == "exited" || c.State == "created") && c.labels[labelOneOff] != "True"
}

type Image struct {
	ID      string
	Tags    []string // none: left over from a build or an update of the tag
	Size    int64
	Freed   int64 // by removing it: its size without what other images share
	Created time.Time
	UsedBy  []string // containers
	Cluster string
	Blocked RemovalBlock
}

// Name is the first tag, or the short ID.
func (i Image) Name() string {
	if len(i.Tags) > 0 {
		return i.Tags[0]
	}

	return shortID(i.ID)
}

type Volume struct {
	Name    string
	Project string
	Created time.Time
	UsedBy  []string // containers
	Cluster string
	Blocked RemovalBlock
}

const labelProject = "com.docker.compose.project"

// snapshot is the state of Docker at one moment, with everything derived from it.
type snapshot struct {
	Containers []Container
	Images     []Image
	Volumes    []Volume
}

// All resource checks depend on containers for usage and cluster protection.
// Only cleanup needs both image and volume inventories (empty kind).
func readSnapshot(ctx context.Context, e *engine.Client, kind Kind) (snapshot, error) {
	var (
		containers []engine.Container
		images     []engine.Image
		volumes    []engine.Volume
		errs       [3]error
		wg         sync.WaitGroup
	)

	wg.Go(func() { containers, errs[0] = e.Containers(ctx) })
	if kind == "" || kind == KindImage {
		wg.Go(func() { images, errs[1] = e.Images(ctx) })
	}
	if kind == "" || kind == KindVolume {
		wg.Go(func() { volumes, errs[2] = e.Volumes(ctx) })
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			resource := [...]string{"containers", "images", "volumes"}[i]
			return snapshot{}, fmt.Errorf("list %s for Docker snapshot: %w", resource, err)
		}
	}

	return derive(containers, images, volumes), nil
}
