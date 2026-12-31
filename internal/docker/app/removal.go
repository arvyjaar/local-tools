package app

import (
	"context"
	"fmt"
	"slices"

	"local-tools/internal/docker/out/engine"
)

type RemovalService struct {
	engine *engine.Client
	usage  *UsageService
}

func NewRemovalService(e *engine.Client, usage *UsageService) *RemovalService {
	return &RemovalService{engine: e, usage: usage}
}

// Kind of a removable thing.
type Kind string

const (
	KindContainer Kind = "container"
	KindImage     Kind = "image"
	KindVolume    Kind = "volume"
)

// removable is one container, image or volume, seen as something to remove.
type removable struct {
	kind    Kind
	id      string // for volumes, the name
	name    string
	tags    []string // of an image
	blocked RemovalBlock
	cluster string
	usedBy  []string
}

func (s snapshot) removables(kind Kind) []removable {
	var list []removable

	switch kind {
	case KindContainer:
		for _, c := range s.Containers {
			list = append(list, removable{kind: kind, id: c.ID, name: c.Name, blocked: c.Blocked, cluster: c.Cluster})
		}
	case KindImage:
		for _, i := range s.Images {
			list = append(list, removable{kind: kind, id: i.ID, name: i.Name(), tags: i.Tags, blocked: i.Blocked, cluster: i.Cluster, usedBy: i.UsedBy})
		}
	case KindVolume:
		for _, v := range s.Volumes {
			list = append(list, removable{kind: kind, id: v.Name, name: v.Name, blocked: v.Blocked, cluster: v.Cluster, usedBy: v.UsedBy})
		}
	}

	return list
}

// Remove removes the containers, images or volumes with the given IDs (for volumes: names) and
// returns the names. When one of them cannot be removed, nothing is. For volumes, typed must be the
// name, or "<n> items" for several.
func (s *RemovalService) Remove(ctx context.Context, kind Kind, ids []string, typed string) ([]string, error) {
	if len(ids) == 0 {
		return nil, ErrEmptySelection
	}

	snap, err := readSnapshot(ctx, s.engine, kind)
	if err != nil {
		return nil, err
	}

	var (
		all    = snap.removables(kind)
		chosen []removable
	)

	for _, id := range ids {
		i := slices.IndexFunc(all, func(r removable) bool { return r.id == id })
		if i < 0 {
			return nil, ErrResourceMissing
		}

		if all[i].blocked != "" {
			return nil, RemovalDenied{Name: all[i].name, Reason: all[i].blocked, Cluster: all[i].cluster, UsedBy: all[i].usedBy}
		}

		chosen = append(chosen, all[i])
	}

	if kind == KindVolume {
		name := chosen[0].name
		if len(chosen) > 1 {
			name = fmt.Sprintf("%d items", len(chosen))
		}

		if typed != name {
			return nil, ConfirmRequired{Name: name}
		}
	}

	defer s.usage.drop()

	ctx = context.WithoutCancel(ctx)

	var removed []string

	for _, item := range chosen {
		if err = removeItem(ctx, s.engine, item); err != nil {
			if len(removed) > 0 {
				err = fmt.Errorf("removed %d of %d, then failed: %w", len(removed), len(chosen), err)
			}

			return removed, err
		}

		removed = append(removed, item.name)
	}

	return removed, nil
}

func removeItem(ctx context.Context, e *engine.Client, item removable) error {
	switch {
	case item.kind == KindContainer:
		return e.RemoveContainer(ctx, item.id)
	case item.kind == KindVolume:
		return e.RemoveVolume(ctx, item.id)
	case len(item.tags) == 0:
		return e.RemoveImage(ctx, item.id)
	}

	// Docker refuses to remove an image with several tags by its ID.
	for _, tag := range item.tags {
		if err := e.RemoveImage(ctx, tag); err != nil {
			return err
		}
	}

	return nil
}
