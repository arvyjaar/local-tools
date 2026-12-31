package app

import (
	"context"
	"testing"
)

type limitStore struct {
	Store
	limit int
}

func (s *limitStore) Bucket() string { return "test" }

func (s *limitStore) List(_ context.Context, _ string, limit int) ([]Entry, bool, error) {
	s.limit = limit

	return nil, false, nil
}

func TestListLimit(t *testing.T) {
	for limit, want := range map[int]int{0: PageSize, 5: PageSize, 2000: 2000, 999999: MaxEntries} {
		store := &limitStore{}

		policy, err := NewProtectionService(store, "")
		if err != nil {
			t.Fatal(err)
		}
		s := NewBrowseService(store, policy)

		if l, err := s.List(t.Context(), "", "", limit); err != nil || l.Limit != want || store.limit != want {
			t.Errorf("limit %d: listed %d, reported %d (%v), want %d", limit, store.limit, l.Limit, err, want)
		}
	}
}

type listingStore struct{ fakeStore }

func (*listingStore) Bucket() string { return "example" }
func (*listingStore) List(_ context.Context, prefix string, _ int) ([]Entry, bool, error) {
	return []Entry{{Key: prefix + "config/", IsFolder: true}, {Key: prefix + "marked/", IsFolder: true, Protected: true}, {Key: prefix + "open/", IsFolder: true}}, false, nil
}
func (s *listingStore) Search(ctx context.Context, prefix, query string, limit, scan int) ([]Entry, bool, error) {
	return s.List(ctx, prefix, limit)
}

func TestListingProtection(t *testing.T) {
	store := &listingStore{}
	a, err := NewApplication(store, "config/")
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"", "/"} {
		list, err := a.Browse.List(t.Context(), "", query, PageSize)
		if err != nil {
			t.Fatal(err)
		}
		config, marked, open := list.Entries[0], list.Entries[1], list.Entries[2]
		if !config.Locked || !config.ConfigLocked || config.ConfirmName != "config" ||
			!marked.Locked || marked.ConfigLocked || marked.ConfirmName != "marked" ||
			open.Locked || open.ConfigLocked || open.ConfirmName != "" {
			t.Fatalf("protection for %q: %+v", query, list.Entries)
		}
	}
}

func TestListingInsideProtectedFolder(t *testing.T) {
	store := &listingStore{}
	store.flagged = []string{"parent/"}
	a, err := NewApplication(store, "")
	if err != nil {
		t.Fatal(err)
	}
	listing, err := a.Browse.List(t.Context(), "parent/", "", PageSize)
	if err != nil {
		t.Fatal(err)
	}
	if e := listing.Entries[2]; e.ConfirmName != "open" || e.Locked {
		t.Fatalf("inherited protection: %+v", e)
	}
}
