package app

import "context"

type FolderService struct {
	store      Store
	protection *ProtectionService
	stats      *StatsService
}

func NewFolderService(store Store, protection *ProtectionService, stats *StatsService) *FolderService {
	return &FolderService{store: store, protection: protection, stats: stats}
}

// Create creates folder name inside parent.
func (s *FolderService) Create(ctx context.Context, parent, name string, protected bool) error {
	parent, err := CleanPrefix(parent)
	if err != nil {
		return err
	}

	if err = validName(name); err != nil {
		return err
	}

	defer s.stats.invalidate(parent + name + "/")

	return s.store.CreateFolder(ctx, parent+name+"/", protected)
}

// SetProtected sets or clears the protected flag of folder. Folders protected by the configuration
// stay protected.
func (s *FolderService) SetProtected(ctx context.Context, folder string, protected bool) error {
	folder, err := folderPath(folder)
	if err != nil {
		return err
	}

	if !protected && s.protection.ConfigLocked(folder) {
		return ErrConfigProtected
	}

	defer s.stats.invalidate(folder) // an empty folder's modified time comes from its marker

	return s.store.SetProtected(ctx, folder, protected)
}
