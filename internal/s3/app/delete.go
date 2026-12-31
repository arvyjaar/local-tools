package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type DeleteService struct {
	store      Store
	protection *ProtectionService
	stats      *StatsService
}

func NewDeleteService(store Store, protection *ProtectionService, stats *StatsService) *DeleteService {
	return &DeleteService{store: store, protection: protection, stats: stats}
}

// ConfirmRequired is returned instead of deleting something protected without the right name typed.
type ConfirmRequired struct {
	Name   string // what has to be typed
	Key    string
	Folder string // protected folder that triggered confirmation
}

func (e ConfirmRequired) Error() string { return "deletion requires confirmation" }

// Folder deletes folder with everything inside it. typed is the name the user typed, if any.
func (s *DeleteService) Folder(ctx context.Context, folder, typed string) error {
	folder, err := folderPath(folder)
	if err != nil {
		return err
	}

	if err = s.checkDelete(ctx, typed, folder); err != nil {
		return err
	}

	defer s.stats.invalidate(folder)

	return s.store.DeleteFolder(ctx, folder)
}

// File deletes one file. typed is the name the user typed, if any.
func (s *DeleteService) File(ctx context.Context, key, typed string) error {
	key, err := cleanKey(key)
	if err != nil || strings.HasSuffix(key, "/") {
		return ErrInvalidPath
	}

	if err = s.checkDelete(ctx, typed, key); err != nil {
		return err
	}

	defer s.stats.invalidate(key)

	return s.store.Delete(ctx, key)
}

// Deleted sums up what Selected removed.
type Deleted struct {
	Count   int      // items, not counting those inside a deleted folder
	Parents []string // the folders that lost a subfolder
}

// Selected deletes files and folders (keys ending in "/") as selected in a listing. Search
// results can select items from several folders, and a folder together with things inside it.
func (s *DeleteService) Selected(ctx context.Context, keys []string, typed string) (Deleted, error) {
	if len(keys) == 0 {
		return Deleted{}, ErrEmptySelection
	}

	for _, key := range keys {
		if !validSelected(key) {
			return Deleted{}, fmt.Errorf("%w: %q", ErrInvalidPath, key)
		}
	}

	if err := s.checkDelete(ctx, typed, keys...); err != nil {
		return Deleted{}, err
	}

	var done Deleted

	for _, key := range withoutNested(keys) {
		var err error

		if strings.HasSuffix(key, "/") {
			err = s.store.DeleteFolder(ctx, key)
			done.Parents = append(done.Parents, ParentPrefix(key))
		} else {
			err = s.store.Delete(ctx, key)
		}

		s.stats.invalidate(key) // also after a failure, which may have deleted a part

		if err != nil {
			if done.Count > 0 {
				err = fmt.Errorf("deleted %d of %d, then failed: %w", done.Count, len(keys), err)
			}

			return done, err
		}

		done.Count++
	}

	return done, nil
}

// checkDelete allows deleting keys when nothing protected would be deleted, or when typed is the
// expected name (see deleteConfirmName). Otherwise it returns ConfirmRequired; the page may not have
// known that a protected folder sits deeper inside one being deleted.
func (s *DeleteService) checkDelete(ctx context.Context, typed string, keys ...string) error {
	name := deleteConfirmName(keys)

	for _, key := range keys {
		folder, err := s.protection.protectedBy(ctx, key)
		if err != nil {
			return err
		}

		if folder == "" {
			continue
		}

		if typed == name {
			return nil
		}

		return ConfirmRequired{Name: name, Key: key, Folder: folder}
	}

	return nil
}

// deleteConfirmName is what the user types to delete keys when something protected is among them:
// the name of a single item, or "<n> items" for several. ui.js builds the same text.
func deleteConfirmName(keys []string) string {
	if len(keys) == 1 {
		return ConfirmName(keys[0])
	}

	return fmt.Sprintf("%d items", len(keys))
}

// validSelected reports whether key, sent back from a listing, names a file or a folder (but not
// the bucket root).
func validSelected(key string) bool {
	if strings.HasSuffix(key, "/") {
		folder, err := folderPath(key)

		return err == nil && folder == key
	}

	_, err := cleanKey(key)

	return err == nil
}

// withoutNested drops keys inside a selected folder, which deleting that folder removes anyway.
func withoutNested(keys []string) []string {
	var kept []string

	for _, key := range keys {
		nested := slices.ContainsFunc(keys, func(other string) bool {
			return other != key && strings.HasSuffix(other, "/") && strings.HasPrefix(key, other)
		})
		if !nested && !slices.Contains(kept, key) {
			kept = append(kept, key)
		}
	}

	return kept
}

// CommonFolder returns the deepest folder containing all the given folders ("" is the bucket root).
func CommonFolder(folders []string) string {
	common := folders[0]
	for _, folder := range folders[1:] {
		for !strings.HasPrefix(folder, common) {
			common = ParentPrefix(common)
		}
	}

	return common
}
