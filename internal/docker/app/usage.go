package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"local-tools/internal/docker/out/engine"
)

const usageTTL = time.Minute

// UsageService keeps the sizes for usageTTL. A page asks for each of its rows; all of them wait for the
// same request to Docker.
type UsageService struct {
	engine  *engine.Client
	timeout time.Duration

	fetch sync.Mutex // held while asking Docker

	mu      sync.Mutex // guards the fields below
	usage   engine.Usage
	err     error // Docker took too long; asking again for every waiting row would take as long each time
	expires time.Time
	version int // counts drops, so that an answer from before a change is not kept
}

func NewUsageService(e *engine.Client) *UsageService {
	return &UsageService{engine: e, timeout: 3 * time.Minute}
}

// Size returns the size of a container's own files, or of a volume. ok is false when Docker does
// not know it.
func (s *UsageService) Size(ctx context.Context, kind Kind, id string) (size int64, ok bool, err error) {
	usage, err := s.get(ctx)
	if err != nil {
		return 0, false, err
	}

	if kind == KindVolume {
		size, ok = usage.Volumes[id]
	} else {
		size, ok = usage.Containers[id]
	}

	return size, ok, nil
}

func (s *UsageService) get(ctx context.Context) (engine.Usage, error) {
	s.fetch.Lock()
	defer s.fetch.Unlock()

	s.mu.Lock()
	usage, known, expires, version := s.usage, s.err, s.expires, s.version
	s.mu.Unlock()

	if time.Now().Before(expires) {
		return usage, known
	}

	// Others wait for this answer, also when the page that asked first is closed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
	defer cancel()

	usage, err := s.engine.Usage(ctx)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return engine.Usage{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.version == version {
		s.usage, s.err, s.expires = usage, err, time.Now().Add(usageTTL)
	}

	return usage, err
}

func (s *UsageService) drop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expires = time.Time{}
	s.version++
}
