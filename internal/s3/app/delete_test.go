package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCommonFolder(t *testing.T) {
	for _, tc := range []struct {
		folders []string
		want    string
	}{
		{[]string{"a/b/"}, "a/b/"},
		{[]string{"a/b/", "a/c/"}, "a/"},
		{[]string{"a/b/c/", "a/b/"}, "a/b/"},
		{[]string{"a/", "b/"}, ""},
		{[]string{"ab/", "a/"}, ""},
	} {
		if got := CommonFolder(tc.folders); got != tc.want {
			t.Errorf("CommonFolder(%v) = %q, want %q", tc.folders, got, tc.want)
		}
	}
}

// fakeStore records deletes; flagged holds the folders protected in the UI.
type fakeStore struct {
	Store
	flagged []string
	deleted []string
}

func (s *fakeStore) ProtectedFolders(_ context.Context, keys []string) (map[string]bool, error) {
	flags := map[string]bool{}
	for _, key := range keys {
		flags[key] = slices.Contains(s.flagged, key)
	}

	return flags, nil
}

func (s *fakeStore) ProtectedBelow(_ context.Context, prefix string) (string, error) {
	for _, key := range s.flagged {
		if key != prefix && strings.HasPrefix(key, prefix) {
			return key, nil
		}
	}

	return "", nil
}

func (s *fakeStore) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)

	return nil
}

func (s *fakeStore) DeleteFolder(ctx context.Context, key string) error { return s.Delete(ctx, key) }

func TestProtectedDeletesNeedTheName(t *testing.T) {
	for _, tc := range []struct {
		name  string
		keys  []string
		typed string // the name to type; "" when nothing protected is deleted
	}{
		{"unprotected", []string{"docs/a.txt", "docs/sub/"}, ""},
		{"protected folder", []string{"vault/"}, "vault"},
		{"file inside it", []string{"vault/a/b.txt"}, "b.txt"},
		{"parent of it", []string{"deep/"}, "deep"},
		{"folder from the configuration", []string{"archive/"}, "archive"},
		{"several items", []string{"docs/a.txt", "vault/"}, "2 items"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{flagged: []string{"vault/", "deep/er/"}}

			policy, err := NewProtectionService(store, "archive/")
			if err != nil {
				t.Fatal(err)
			}
			s := NewDeleteService(store, policy, NewStatsService(store))

			if tc.typed != "" {
				for _, wrong := range []string{"", "something else"} {
					var confirm ConfirmRequired
					if _, err = s.Selected(t.Context(), tc.keys, wrong); !errors.As(err, &confirm) || confirm.Name != tc.typed {
						t.Fatalf("typed %q: error %v, want ConfirmRequired for %q", wrong, err, tc.typed)
					}
				}

				if len(store.deleted) != 0 {
					t.Fatalf("deleted without confirmation: %v", store.deleted)
				}
			}

			if _, err = s.Selected(t.Context(), tc.keys, tc.typed); err != nil || !slices.Equal(store.deleted, tc.keys) {
				t.Fatalf("deleted %v (%v), want %v", store.deleted, err, tc.keys)
			}
		})
	}
}
