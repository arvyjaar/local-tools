package app

import (
	"context"

	"local-tools/internal/docker/out/engine"
)

const logLines = 500

type ContainerService struct {
	engine *engine.Client
}

func NewContainerService(e *engine.Client) *ContainerService {
	return &ContainerService{engine: e}
}

// container looks up a container by ID.
func (s *ContainerService) container(ctx context.Context, id string) (Container, error) {
	snap, err := readSnapshot(ctx, s.engine, KindContainer)
	if err != nil {
		return Container{}, err
	}

	for _, c := range snap.Containers {
		if c.ID == id {
			return c, nil
		}
	}

	return Container{}, ErrResourceMissing
}

// Act starts, stops or restarts a container and returns its name.
func (s *ContainerService) Act(ctx context.Context, id, action string) (string, error) {
	c, err := s.container(ctx, id)
	if err != nil {
		return "", err
	}

	ctx = context.WithoutCancel(ctx) // finish also when the page is closed

	switch action {
	case "start":
		err = s.engine.Start(ctx, id)
	case "stop":
		err = s.engine.Stop(ctx, id)
	case "restart":
		err = s.engine.Restart(ctx, id)
	default:
		return "", ErrUnknownAction
	}

	return c.Name, err
}

// Logs returns the container and the latest lines of its output.
func (s *ContainerService) Logs(ctx context.Context, id string) (Container, string, error) {
	c, err := s.container(ctx, id)
	if err != nil {
		return Container{}, "", err
	}

	text, err := s.engine.Logs(ctx, id, logLines)
	if err != nil {
		return Container{}, "", err
	}
	return c, text, nil
}
