package app

import (
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestStatsInvalidation(t *testing.T) {
	c := NewStatsService(nil)

	c.entries = map[string]cachedStats{}
	for _, k := range []string{"a/", "a/b/", "a/b/c/", "a/x/", "z/"} {
		c.entries[k] = cachedStats{}
	}

	c.invalidate("a/b/file.txt") // its folders change
	if got := slices.Sorted(maps.Keys(c.entries)); !slices.Equal(got, []string{"a/b/c/", "a/x/", "z/"}) {
		t.Fatalf("after a file change: %v", got)
	}

	c.invalidate("a/x/") // a folder: itself, its parents and everything below
	if got := slices.Sorted(maps.Keys(c.entries)); !slices.Equal(got, []string{"a/b/c/", "z/"}) {
		t.Fatalf("after a folder change: %v", got)
	}
}

type delayedStatsStore struct {
	Store
	calls          int
	start, release chan struct{}
}

func (s *delayedStatsStore) FolderStats(context.Context, string, int) (FolderStats, error) {
	s.calls++
	if s.calls == 1 {
		close(s.start)
		<-s.release
	}
	return FolderStats{Files: s.calls}, nil
}

func TestInvalidateDuringScan(t *testing.T) {
	s := &delayedStatsStore{start: make(chan struct{}), release: make(chan struct{})}
	c := NewStatsService(s)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := c.FolderStats(t.Context(), "docs/"); err != nil {
			t.Error(err)
		}
	}()
	<-s.start
	c.invalidate("docs/new.txt")
	close(s.release)
	<-done
	got, err := c.FolderStats(t.Context(), "docs/")
	if err != nil {
		t.Fatal(err)
	}
	if s.calls != 2 {
		t.Fatalf("old value served, calls=%d, files=%d", s.calls, got.Files)
	}
}

type countingStore struct {
	fakeStore
	scans int
}

func (s *countingStore) FolderStats(context.Context, string, int) (FolderStats, error) {
	s.scans++
	return FolderStats{}, nil
}

func (*countingStore) Upload(context.Context, string, io.Reader, int64, string) error { return nil }
func (*countingStore) CreateFolder(context.Context, string, bool) error               { return nil }

func TestWritesInvalidateSharedFolderStats(t *testing.T) {
	store := &countingStore{}
	application, err := NewApplication(store, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	check := func(want int) {
		t.Helper()
		if _, err := application.Stats.FolderStats(ctx, "docs/"); err != nil {
			t.Fatal(err)
		}
		if store.scans != want {
			t.Fatalf("got %d scans, want %d", store.scans, want)
		}
	}
	check(1)
	check(1)
	if err := application.Folders.Create(ctx, "docs/", "sub", false); err != nil {
		t.Fatal(err)
	}
	check(2)
	if err := application.Files.Upload(ctx, "docs/sub/", "file.txt", strings.NewReader("text"), ""); err != nil {
		t.Fatal(err)
	}
	check(3)
	if err := application.Delete.File(ctx, "docs/sub/file.txt", ""); err != nil {
		t.Fatal(err)
	}
	check(4)
}
