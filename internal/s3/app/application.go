// Package app holds the rules of the S3 section: how folders map to keys, what is protected, and
// what a delete may remove. It knows neither HTTP nor the S3 client.
package app

import "errors"

// Application groups the services for one bucket.
type Application struct {
	Browse  *BrowseService
	Folders *FolderService
	Files   *FileService
	Delete  *DeleteService
	Stats   *StatsService
}

func NewApplication(store Store, protectedFolders string) (*Application, error) {
	protection, err := NewProtectionService(store, protectedFolders)
	if err != nil {
		return nil, err
	}
	stats := NewStatsService(store)
	return &Application{
		Browse:  NewBrowseService(store, protection),
		Folders: NewFolderService(store, protection, stats),
		Files:   NewFileService(store, stats),
		Delete:  NewDeleteService(store, protection, stats),
		Stats:   stats,
	}, nil
}

var (
	ErrEmptySelection  = errors.New("empty selection")
	ErrConfigProtected = errors.New("folder protected by configuration")
)
