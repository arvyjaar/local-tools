package app

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	statsScan = 100_000     // objects listed per folder before giving up on exact totals
	statsTTL  = time.Minute // how long computed totals are reused
)

// StatsService keeps folder totals for statsTTL, so browsing back and forth does not re-list big
// folders. Changes made through the UI drop the totals they affect (see invalidate).
type StatsService struct {
	store      Store
	mu         sync.Mutex
	generation uint64 // changes during a scan prevent caching its result
	entries    map[string]cachedStats
}

func NewStatsService(store Store) *StatsService { return &StatsService{store: store} }

type cachedStats struct {
	stats   FolderStats
	expires time.Time
}

func (s *StatsService) get(ctx context.Context, prefix string) (FolderStats, error) {
	s.mu.Lock()
	generation := s.generation
	cached, ok := s.entries[prefix]
	s.mu.Unlock()

	if ok && time.Now().Before(cached.expires) {
		return cached.stats, nil
	}

	stats, err := s.store.FolderStats(ctx, prefix, statsScan)
	if err != nil {
		return FolderStats{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return stats, nil
	}
	if s.entries == nil {
		s.entries = map[string]cachedStats{}
	}

	s.entries[prefix] = cachedStats{stats: stats, expires: time.Now().Add(statsTTL)}

	return stats, nil
}

// invalidate drops the cached totals that a change to key affects: those of every folder containing
// it and, when key is a folder, of the folder itself and everything below it.
func (s *StatsService) invalidate(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.generation++
	for prefix := range s.entries {
		if strings.HasPrefix(key, prefix) || (strings.HasSuffix(key, "/") && strings.HasPrefix(prefix, key)) {
			delete(s.entries, prefix)
		}
	}
}

// FolderStats returns the totals of folder, which need a full listing of it unless cached.
func (s *StatsService) FolderStats(ctx context.Context, folder string) (FolderStats, error) {
	folder, err := folderPath(folder)
	if err != nil {
		return FolderStats{}, err
	}

	return s.get(ctx, folder)
}
