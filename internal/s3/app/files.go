package app

import (
	"context"
	"fmt"
	"io"
)

type FileService struct {
	store Store
	stats *StatsService
}

func NewFileService(store Store, stats *StatsService) *FileService {
	return &FileService{store: store, stats: stats}
}

// Upload stores body as file name in folder, overwriting a file of that name.
func (s *FileService) Upload(ctx context.Context, folder, name string, body io.Reader, contentType string) error {
	folder, err := CleanPrefix(folder)
	if err != nil {
		return err
	}

	if err = validName(name); err != nil {
		return fmt.Errorf("%q: %w", name, err)
	}

	if contentType == "" {
		contentType = "application/octet-stream"
	}

	defer s.stats.invalidate(folder + name)

	if err := s.store.Upload(ctx, folder+name, body, -1, contentType); err != nil {
		return fmt.Errorf("store uploaded file: %w", err)
	}
	return nil
}

func (s *FileService) Download(ctx context.Context, key string) (Object, error) {
	key, err := cleanKey(key)
	if err != nil {
		return Object{}, err
	}

	obj, err := s.store.Download(ctx, key)
	if err != nil {
		return Object{}, fmt.Errorf("open file for download: %w", err)
	}
	return obj, nil
}
