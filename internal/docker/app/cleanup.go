package app

import (
	"context"
	"fmt"
	"slices"

	"local-tools/internal/docker/out/engine"
)

type CleanupService struct {
	engine *engine.Client
	usage  *UsageService
}

func NewCleanupService(e *engine.Client, usage *UsageService) *CleanupService {
	return &CleanupService{engine: e, usage: usage}
}

type CleanupPreview struct {
	Stopped          []SizedContainer
	Untagged, Unused []Image
	Volumes          []SizedVolume
	BuildCache       int64
	Clusters         []string
}

type SizedContainer struct {
	Container
	Size int64
}
type SizedVolume struct {
	Volume
	Size int64
}

// Preview lists what can be removed.
func (s *CleanupService) Preview(ctx context.Context) (CleanupPreview, error) {
	snap, err := readSnapshot(ctx, s.engine, "")
	if err != nil {
		return CleanupPreview{}, err
	}

	s.usage.drop() // the sizes are the point of this page

	usage, err := s.usage.get(ctx)
	if err != nil {
		return CleanupPreview{}, err
	}

	preview := CleanupPreview{BuildCache: usage.BuildCache, Clusters: snap.clusters(func(Container) bool { return true })}
	for _, c := range snap.Containers {
		if c.Blocked == "" {
			preview.Stopped = append(preview.Stopped, SizedContainer{c, usage.Containers[c.ID]})
		}
	}
	for _, i := range snap.Images {
		if i.Blocked != "" {
			continue
		}
		if len(i.Tags) == 0 {
			preview.Untagged = append(preview.Untagged, i)
		} else {
			preview.Unused = append(preview.Unused, i)
		}
	}
	for _, v := range snap.Volumes {
		if v.Blocked == "" {
			preview.Volumes = append(preview.Volumes, SizedVolume{v, usage.Volumes[v.Name]})
		}
	}
	return preview, nil
}

// Selection is what was ticked in the preview.
type Selection struct {
	Containers, Images, Volumes []string // IDs; for volumes, names
	BuildCache                  bool
}

type CleanupResult struct {
	Removed int   // items, without the build cache
	Freed   int64 // roughly: the build cache may still hold layers of removed images
	Cache   bool  // the build cache was cleared
	Skipped int   // ticked, but in use again or already gone
	Failed  []CleanupFailure
}

type CleanupFailure struct {
	Name       string
	BuildCache bool
	Err        error
}

// Execute removes the ticked items that can still be removed. Unlike Docker's own prune it touches
// nothing that was not ticked. With volumes, typed must be VolumesToType.
func (s *CleanupService) Execute(ctx context.Context, sel Selection, typed string) (CleanupResult, error) {
	if len(sel.Containers)+len(sel.Images)+len(sel.Volumes) == 0 && !sel.BuildCache {
		return CleanupResult{}, ErrEmptySelection
	}

	if n := len(sel.Volumes); n > 0 && typed != VolumesToType(n) {
		return CleanupResult{}, ConfirmRequired{Name: VolumesToType(n)}
	}

	snap, err := readSnapshot(ctx, s.engine, "")
	if err != nil {
		return CleanupResult{}, err
	}

	usage, err := s.usage.get(ctx)
	if err != nil {
		return CleanupResult{}, err
	}

	defer s.usage.drop()

	ctx = context.WithoutCancel(ctx) // finish also when the page is closed

	sizes := map[string]int64{}
	for _, i := range snap.Images {
		sizes[i.ID] = i.Freed
	}

	var result CleanupResult

	for _, step := range []struct {
		kind  Kind
		ids   []string
		sizes map[string]int64
	}{
		{KindContainer, sel.Containers, usage.Containers},
		{KindImage, sel.Images, sizes},
		{KindVolume, sel.Volumes, usage.Volumes},
	} {
		all := snap.removables(step.kind)

		for _, id := range step.ids {
			i := slices.IndexFunc(all, func(r removable) bool { return r.id == id && r.blocked == "" })
			if i < 0 {
				result.Skipped++

				continue
			}

			if err = removeItem(ctx, s.engine, all[i]); err != nil {
				result.Failed = append(result.Failed, CleanupFailure{Name: all[i].name, Err: err})

				continue
			}

			result.Removed++
			result.Freed += step.sizes[id]
		}
	}

	if sel.BuildCache {
		freed, err := s.engine.ClearBuildCache(ctx)
		if err != nil {
			result.Failed = append(result.Failed, CleanupFailure{BuildCache: true, Err: err})
		}

		result.Freed += freed
		result.Cache = err == nil
	}

	return result, nil
}

// VolumesToType is the text to type before a cleanup with n volumes.
func VolumesToType(n int) string {
	if n == 1 {
		return "1 volume"
	}

	return fmt.Sprintf("%d volumes", n)
}
