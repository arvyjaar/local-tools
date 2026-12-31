package app

import (
	"context"
	"time"

	"local-tools/internal/docker/out/engine"
)

type InventoryService struct {
	engine *engine.Client
}

func NewInventoryService(e *engine.Client) *InventoryService {
	return &InventoryService{engine: e}
}

// Running reports whether Docker answers.
func (s *InventoryService) Running(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	return s.engine.Ping(ctx) == nil
}

func (s *InventoryService) Containers(ctx context.Context) ([]Container, error) {
	snap, err := readSnapshot(ctx, s.engine, KindContainer)

	return snap.Containers, err
}

func (s *InventoryService) Images(ctx context.Context) ([]Image, error) {
	snap, err := readSnapshot(ctx, s.engine, KindImage)

	return snap.Images, err
}

func (s *InventoryService) Volumes(ctx context.Context) ([]Volume, error) {
	snap, err := readSnapshot(ctx, s.engine, KindVolume)

	return snap.Volumes, err
}
