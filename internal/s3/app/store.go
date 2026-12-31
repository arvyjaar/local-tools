package app

import (
	"context"
	"errors"
	"io"
	"time"
)

var ErrNotFound = errors.New("object not found")

// Store is the S3 bucket. It is an interface because the tests use an in-memory one.
type Store interface {
	Bucket() string
	List(ctx context.Context, prefix string, limit int) ([]Entry, bool, error)
	Search(ctx context.Context, prefix, query string, limit, maxScan int) ([]Entry, bool, error)
	CreateFolder(ctx context.Context, key string, protected bool) error
	SetProtected(ctx context.Context, key string, protected bool) error
	ProtectedFolders(ctx context.Context, keys []string) (map[string]bool, error)
	ProtectedBelow(ctx context.Context, prefix string) (string, error)
	HasSubfolders(ctx context.Context, prefixes []string) (map[string]bool, error)
	FolderStats(ctx context.Context, prefix string, maxScan int) (FolderStats, error)
	DeleteFolder(ctx context.Context, prefix string) error
	Upload(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, key string) error
	Download(ctx context.Context, key string) (Object, error)
}

type Entry struct {
	Key       string // full object key; folders end with "/"
	Name      string // key relative to the listed prefix
	IsFolder  bool
	Size      int64
	Modified  time.Time
	Protected bool // folders only: the marker carries the protected flag
}

// FolderStats summarises everything below a folder.
type FolderStats struct {
	Size  int64
	Files int // objects other than folder markers
	// Modified is the latest change of a file below. Empty folders fall back to their markers:
	// markers are rewritten when a folder is locked or unlocked, so they would make a folder look
	// recently changed when its files are old.
	Modified  time.Time
	Truncated bool // stopped after maxScan objects; the figures are lower bounds
}

type Object struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
}
