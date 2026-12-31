package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

const (
	labelService   = "com.docker.compose.service"
	labelDependsOn = "com.docker.compose.depends_on" // "db:service_healthy:false,cache:service_started:false"
	labelOneOff    = "com.docker.compose.oneoff"     // "True" for what "docker compose run" leaves behind
	labelRole      = "k3d.role"
)

// ActGroup starts or stops all containers of a k3d cluster or, when cluster is "", of a compose
// project, and returns how many it changed. What others depend on starts first and stops last.
func (s *ContainerService) ActGroup(ctx context.Context, project, cluster, action string) (int, error) {
	if project == "" && cluster == "" {
		return 0, ErrMissingGroup
	}

	act, wanted := s.engine.Start, Container.Startable

	switch action {
	case "start":
	case "stop":
		act, wanted = s.engine.Stop, Container.Active
	default:
		return 0, ErrUnknownAction
	}

	snap, err := readSnapshot(ctx, s.engine, KindContainer)
	if err != nil {
		return 0, err
	}

	var group []Container

	for _, c := range snap.Containers {
		if c.Cluster == cluster && (cluster != "" || c.Project == project) {
			group = append(group, c)
		}
	}

	if len(group) == 0 {
		return 0, ErrResourceMissing
	}

	steps := startOrder(group)
	if action == "stop" {
		slices.Reverse(steps)
	}

	ctx = context.WithoutCancel(ctx) // finish also when the page is closed
	done := 0

	for _, step := range steps {
		step = slices.DeleteFunc(step, func(c Container) bool { return !wanted(c) })
		errs := make([]error, len(step))

		var wg sync.WaitGroup

		for i, c := range step {
			wg.Go(func() {
				if err := act(ctx, c.ID); err != nil {
					errs[i] = fmt.Errorf("%s: %w", c.Name, err)
				}
			})
		}

		wg.Wait()

		for _, err := range errs {
			if err == nil {
				done++
			}
		}

		if err = errors.Join(errs...); err != nil {
			return done, fmt.Errorf("could not %s all containers, only %d: %w", action, done, err)
		}
	}

	return done, nil
}

// startOrder splits the containers of one group into steps. Each step needs only the ones before it.
func startOrder(group []Container) [][]Container {
	needs := map[string][]string{} // compose service -> services

	for _, c := range group {
		for dependency := range strings.SplitSeq(c.labels[labelDependsOn], ",") {
			if name, _, _ := strings.Cut(dependency, ":"); name != "" {
				needs[c.labels[labelService]] = append(needs[c.labels[labelService]], name)
			}
		}
	}

	var depth func(service string, above []string) int

	depth = func(service string, above []string) int {
		deepest := 0

		for _, name := range needs[service] {
			if name != service && !slices.Contains(above, name) { // compose refuses circles, but labels are only text
				deepest = max(deepest, 1+depth(name, append(slices.Clone(above), service)))
			}
		}

		return deepest
	}

	var steps [][]Container

	for _, c := range group {
		var step int
		if c.Cluster != "" {
			step = k3dStep(c.labels[labelRole])
		} else {
			step = depth(c.labels[labelService], nil)
		}

		for len(steps) <= step {
			steps = append(steps, nil)
		}

		steps[step] = append(steps[step], c)
	}

	return steps
}

func k3dStep(role string) int {
	switch role {
	case "registry":
		return 0
	case "server":
		return 1
	case "agent":
		return 2
	}

	return 3 // the load balancer in front of the nodes, and helpers
}
