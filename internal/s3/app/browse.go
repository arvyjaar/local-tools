package app

import (
	"context"
	"fmt"
)

const (
	PageSize    = 1000   // entries listed per folder by default, and the step of "Show more"
	MaxEntries  = 20_000 // most entries one folder page lists
	searchLimit = 200
	searchScan  = 100_000
)

type BrowseService struct {
	store      Store
	protection *ProtectionService
}

func NewBrowseService(store Store, protection *ProtectionService) *BrowseService {
	return &BrowseService{store: store, protection: protection}
}

// ListedEntry includes the protection known at listing time. Deletion rechecks current state.
type ListedEntry struct {
	Entry
	Locked, ConfigLocked bool
	ConfirmName          string
}

// Listing is what a folder shows: its entries, or the search results for Query below it.
type Listing struct {
	Bucket    string
	Prefix    string
	Query     string
	Limit     int // entries listed; more can be requested while Truncated
	Entries   []ListedEntry
	Truncated bool
}

// List returns the first limit entries of folder prefix or, with a query, the search results below it.
func (s *BrowseService) List(ctx context.Context, prefix, query string, limit int) (Listing, error) {
	prefix, err := CleanPrefix(prefix)
	if err != nil {
		return Listing{}, err
	}

	l := Listing{Bucket: s.store.Bucket(), Prefix: prefix, Query: query, Limit: min(max(limit, PageSize), MaxEntries)}

	inside, err := s.protection.insideProtected(ctx, prefix)
	if err != nil {
		return Listing{}, fmt.Errorf("check folder protection: %w", err)
	}

	var entries []Entry
	if query != "" {
		entries, l.Truncated, err = s.store.Search(ctx, prefix, query, searchLimit, searchScan)
	} else {
		entries, l.Truncated, err = s.store.List(ctx, prefix, l.Limit)
	}

	if err != nil {
		return Listing{}, fmt.Errorf("load folder entries: %w", err)
	}

	l.Entries = make([]ListedEntry, 0, len(entries))
	for _, e := range entries {
		l.Entries = append(l.Entries, ListedEntry{
			Entry:        e,
			Locked:       s.protection.Locked(e),
			ConfigLocked: s.protection.ConfigLocked(e.Key),
			ConfirmName:  s.protection.NameToType(e, inside),
		})
	}
	return l, nil
}
