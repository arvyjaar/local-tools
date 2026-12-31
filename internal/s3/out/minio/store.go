// Package minio wraps a single S3 bucket, through the minio-go client, with folder semantics on top of flat keys.
//
// S3 has no folders: a "folder" is a key prefix ending in "/". Creating a folder writes an empty
// marker object named "<prefix>/" so that it shows up before any file is uploaded into it.
package minio

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	miniogo "github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"local-tools/internal/s3/app"
)

// partSize bounds memory per upload: streams of unknown length are sent as multipart uploads
// buffered one part at a time.
const partSize = 16 << 20

// protectedMeta is the user metadata (x-amz-meta-protected: true) that marks a folder as protected.
// It lives on the folder's marker object, "<folder>/".
const (
	protectedMeta   = "protected"
	protectedHeader = "X-Amz-Meta-Protected"
	headConcurrency = 16 // parallel requests when reading folder flags or checking for subfolders
)

type Config struct {
	Endpoint        string // host[:port], no scheme
	UseSSL          bool
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

type Store struct {
	client *miniogo.Client
	bucket string
}

func New(cfg Config) (*Store, error) {
	client, err := miniogo.New(cfg.Endpoint, &miniogo.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure:       cfg.UseSSL,
		Region:       cfg.Region,
		BucketLookup: miniogo.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("create s3 client: %w", err)
	}

	return &Store{client: client, bucket: cfg.Bucket}, nil
}

func (s *Store) Bucket() string { return s.bucket }

// EnsureBucket creates the bucket when it is missing. Meant for local development only.
func (s *Store) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check bucket %q: %w", s.bucket, err)
	}

	if exists {
		return nil
	}

	if err = s.client.MakeBucket(ctx, s.bucket, miniogo.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("create bucket %q: %w", s.bucket, err)
	}

	return nil
}

// List returns the folders and files directly under prefix, folders first. truncated reports that
// more than limit entries exist.
func (s *Store) List(ctx context.Context, prefix string, limit int) (entries []app.Entry, truncated bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops the listing goroutine when we return early

	for obj := range s.client.ListObjects(ctx, s.bucket, miniogo.ListObjectsOptions{Prefix: prefix}) {
		if obj.Err != nil {
			return nil, false, fmt.Errorf("list %q: %w", prefix, obj.Err)
		}

		if obj.Key == prefix { // the marker of the folder being listed
			continue
		}

		if len(entries) == limit {
			truncated = true

			break
		}

		entries = append(entries, toEntry(obj, prefix))
	}

	folders := map[string]bool{}

	for _, e := range entries {
		if e.IsFolder {
			folders[e.Key] = true
		}
	}

	entries = mergeMarkers(entries, folders)
	if err = s.fillProtected(ctx, entries); err != nil {
		return nil, false, err
	}

	sortEntries(entries)

	return entries, truncated, nil
}

// Search returns objects anywhere below prefix whose path relative to prefix contains query,
// case-insensitively. S3 cannot search server-side, so this lists every key below prefix, stopping
// after maxScan keys or limit matches; truncated reports that either cap was hit.
func (s *Store) Search(ctx context.Context, prefix, query string, limit, maxScan int) (entries []app.Entry, truncated bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	needle := strings.ToLower(query)
	scanned := 0
	folders := map[string]bool{} // every folder seen while scanning, to recognise same-name markers

	opts := miniogo.ListObjectsOptions{Prefix: prefix, Recursive: true}
	for obj := range s.client.ListObjects(ctx, s.bucket, opts) {
		if obj.Err != nil {
			return nil, false, fmt.Errorf("search %q: %w", prefix, obj.Err)
		}

		if scanned == maxScan || len(entries) == limit {
			truncated = true

			break
		}

		scanned++

		rest := obj.Key[len(prefix):]
		for i, c := range rest {
			if c == '/' {
				folders[prefix+rest[:i+1]] = true
			}
		}

		if obj.Key == prefix || !strings.Contains(strings.ToLower(rest), needle) {
			continue
		}

		entries = append(entries, toEntry(obj, prefix))
	}

	entries = mergeMarkers(entries, folders)
	if err = s.fillProtected(ctx, entries); err != nil {
		return nil, false, err
	}

	sortEntries(entries)

	return entries, truncated, nil
}

// FolderStats lists every object below prefix to total its size and find its latest change.
// S3 keeps no per-folder totals, so this costs one list request per 1000 objects; it stops after
// maxScan objects.
func (s *Store) FolderStats(ctx context.Context, prefix string, maxScan int) (app.FolderStats, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		stats          app.FolderStats
		markerModified time.Time
	)

	scanned := 0

	for obj := range s.client.ListObjects(ctx, s.bucket, miniogo.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if obj.Err != nil {
			return app.FolderStats{}, fmt.Errorf("stats of %q: %w", prefix, obj.Err)
		}

		if scanned == maxScan {
			stats.Truncated = true

			break
		}

		scanned++

		stats.Size += obj.Size

		if strings.HasSuffix(obj.Key, "/") {
			if obj.LastModified.After(markerModified) {
				markerModified = obj.LastModified
			}

			continue
		}

		stats.Files++
		if obj.LastModified.After(stats.Modified) {
			stats.Modified = obj.LastModified
		}
	}

	if stats.Files == 0 {
		stats.Modified = markerModified
	}

	return stats, nil
}

// CreateFolder writes the empty marker object for key, which must end with "/".
func (s *Store) CreateFolder(ctx context.Context, key string, protected bool) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, strings.NewReader(""), 0, miniogo.PutObjectOptions{UserMetadata: protectionMeta(protected)})
	if err != nil {
		return fmt.Errorf("create folder %q: %w", key, err)
	}

	return nil
}

// SetProtected sets or clears the protected flag on folder key ("<folder>/"). S3 metadata cannot be
// edited in place, so the marker is copied onto itself with new metadata, which also updates its
// modified time. A folder without a marker gets one when protected.
func (s *Store) SetProtected(ctx context.Context, key string, protected bool) error {
	_, err := s.client.StatObject(ctx, s.bucket, key, miniogo.StatObjectOptions{})
	if miniogo.ToErrorResponse(err).Code == miniogo.NoSuchKey {
		if !protected {
			return nil
		}

		return s.CreateFolder(ctx, key, true)
	}

	if err != nil {
		return fmt.Errorf("check folder %q: %w", key, err)
	}

	dst := miniogo.CopyDestOptions{Bucket: s.bucket, Object: key, ReplaceMetadata: true, UserMetadata: protectionMeta(protected)}
	if _, err = s.client.CopyObject(ctx, dst, miniogo.CopySrcOptions{Bucket: s.bucket, Object: key}); err != nil {
		return fmt.Errorf("set protection on %q: %w", key, err)
	}

	return nil
}

// ProtectedFolders reports which of the folder keys carry the protected flag. Folders without a
// marker are not protected.
func (s *Store) ProtectedFolders(ctx context.Context, keys []string) (map[string]bool, error) {
	return checkEach(keys, func(key string) (bool, error) { return s.isProtected(ctx, key) })
}

// subfolderScan is how many entries of a folder HasSubfolders reads before assuming it may have
// subfolders: a listing returns files and subfolders mixed, in name order.
const subfolderScan = 1000

// HasSubfolders reports for each folder prefix whether it has subfolders. A folder holding more
// than subfolderScan entries counts as having them, so that checking stays one request per folder.
func (s *Store) HasSubfolders(ctx context.Context, prefixes []string) (map[string]bool, error) {
	return checkEach(prefixes, func(prefix string) (bool, error) { return s.hasSubfolders(ctx, prefix) })
}

func (s *Store) hasSubfolders(ctx context.Context, prefix string) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops the listing when returning early

	seen := 0

	for obj := range s.client.ListObjects(ctx, s.bucket, miniogo.ListObjectsOptions{Prefix: prefix, MaxKeys: subfolderScan}) {
		if obj.Err != nil {
			return false, fmt.Errorf("list %q: %w", prefix, obj.Err)
		}

		if obj.Key != prefix && strings.HasSuffix(obj.Key, "/") {
			return true, nil
		}

		if seen++; seen >= subfolderScan {
			return true, nil
		}
	}

	return false, nil
}

// checkEach runs check for every key, headConcurrency at a time, and returns the results by key.
func checkEach(keys []string, check func(key string) (bool, error)) (map[string]bool, error) {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		sem      = make(chan struct{}, headConcurrency)
		result   = make(map[string]bool, len(keys))
	)

	for _, key := range keys {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()

			ok, err := check(key)

			mu.Lock()
			defer mu.Unlock()

			if err != nil && firstErr == nil {
				firstErr = err
			}

			result[key] = ok
		})
	}

	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	return result, nil
}

// ProtectedBelow returns a protected folder anywhere below prefix, or "" when there is none.
func (s *Store) ProtectedBelow(ctx context.Context, prefix string) (string, error) {
	var markers []string

	for obj := range s.client.ListObjects(ctx, s.bucket, miniogo.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if obj.Err != nil {
			return "", fmt.Errorf("list %q: %w", prefix, obj.Err)
		}

		if obj.Key != prefix && strings.HasSuffix(obj.Key, "/") {
			markers = append(markers, obj.Key)
		}
	}

	flags, err := s.ProtectedFolders(ctx, markers)
	if err != nil {
		return "", err
	}

	for _, key := range markers { // in listing order, so the result is deterministic
		if flags[key] {
			return key, nil
		}
	}

	return "", nil
}

func (s *Store) isProtected(ctx context.Context, key string) (bool, error) {
	info, err := s.client.StatObject(ctx, s.bucket, key, miniogo.StatObjectOptions{})
	if miniogo.ToErrorResponse(err).Code == miniogo.NoSuchKey {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read flags of %q: %w", key, err)
	}

	return info.Metadata.Get(protectedHeader) == "true", nil
}

func (s *Store) fillProtected(ctx context.Context, entries []app.Entry) error {
	var folders []string

	for _, e := range entries {
		if e.IsFolder {
			folders = append(folders, e.Key)
		}
	}

	if len(folders) == 0 {
		return nil
	}

	flags, err := s.ProtectedFolders(ctx, folders)
	if err != nil {
		return err
	}

	for i := range entries {
		entries[i].Protected = flags[entries[i].Key]
	}

	return nil
}

func protectionMeta(protected bool) map[string]string {
	if !protected {
		return nil
	}

	return map[string]string{protectedMeta: "true"}
}

// DeleteFolder removes every object below prefix, the "<prefix>/" marker, and an empty same-name
// marker without the slash (see mergeMarkers).
func (s *Store) DeleteFolder(ctx context.Context, prefix string) error {
	if err := s.deleteObjectsBelow(ctx, prefix); err != nil {
		return err
	}

	marker := strings.TrimSuffix(prefix, "/")

	info, err := s.client.StatObject(ctx, s.bucket, marker, miniogo.StatObjectOptions{})
	if miniogo.ToErrorResponse(err).Code == miniogo.NoSuchKey {
		return nil
	}

	if err != nil {
		return fmt.Errorf("check marker %q: %w", marker, err)
	}

	if info.Size == 0 {
		return s.Delete(ctx, marker)
	}

	return nil
}

func (s *Store) deleteObjectsBelow(ctx context.Context, prefix string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// RemoveObjects consumes a channel of objects; listing errors arrive in-band, so they are
	// filtered out here and reported after the removal finishes.
	toDelete := make(chan miniogo.ObjectInfo)

	var listErr error

	go func() {
		defer close(toDelete)

		for obj := range s.client.ListObjects(ctx, s.bucket, miniogo.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
			if obj.Err != nil {
				listErr = obj.Err

				return
			}

			select {
			case toDelete <- obj:
			case <-ctx.Done():
				return
			}
		}
	}()

	for result := range s.client.RemoveObjects(ctx, s.bucket, toDelete, miniogo.RemoveObjectsOptions{}) {
		if result.Err != nil {
			return fmt.Errorf("delete %q: %w", result.ObjectName, result.Err)
		}
	}

	if listErr != nil {
		return fmt.Errorf("list %q for deletion: %w", prefix, listErr)
	}

	return nil
}

// Upload stores body under key. size may be -1 when unknown.
func (s *Store) Upload(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	opts := miniogo.PutObjectOptions{ContentType: contentType, PartSize: partSize}
	if _, err := s.client.PutObject(ctx, s.bucket, key, body, size, opts); err != nil {
		return fmt.Errorf("upload %q: %w", key, err)
	}

	return nil
}

// Delete removes one object. Deleting a missing key succeeds, as in S3.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, miniogo.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete %q: %w", key, err)
	}

	return nil
}

func (s *Store) Download(ctx context.Context, key string) (app.Object, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, miniogo.GetObjectOptions{})
	if err != nil {
		return app.Object{}, fmt.Errorf("get %q: %w", key, err)
	}

	// GetObject is lazy; Stat sends the request, so errors surface here.
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()

		if miniogo.ToErrorResponse(err).Code == miniogo.NoSuchKey {
			return app.Object{}, fmt.Errorf("%w: %s", app.ErrNotFound, key)
		}

		return app.Object{}, fmt.Errorf("get %q: %w", key, err)
	}

	return app.Object{Body: obj, Size: info.Size, ContentType: info.ContentType}, nil
}

func toEntry(obj miniogo.ObjectInfo, prefix string) app.Entry {
	return app.Entry{
		Key:      obj.Key,
		Name:     obj.Key[len(prefix):],
		IsFolder: strings.HasSuffix(obj.Key, "/"),
		Size:     obj.Size,
		Modified: obj.LastModified,
	}
}

// mergeMarkers folds empty objects named like a folder ("backups" next to "backups/") into that
// folder. Some clients create folders that way; a file browser shows them as one folder. Only
// zero-byte objects are folded, so a same-name file with content stays visible.
func mergeMarkers(entries []app.Entry, folders map[string]bool) []app.Entry {
	byKey := make(map[string]int, len(entries)) // folder key -> index in merged
	merged := make([]app.Entry, 0, len(entries))

	for _, e := range entries {
		if !e.IsFolder && e.Size == 0 && folders[e.Key+"/"] {
			e = app.Entry{Key: e.Key + "/", Name: e.Name + "/", IsFolder: true, Modified: e.Modified}
		}

		if !e.IsFolder {
			merged = append(merged, e)

			continue
		}

		i, seen := byKey[e.Key]
		if !seen {
			byKey[e.Key] = len(merged)
			merged = append(merged, e)

			continue
		}

		if merged[i].Modified.IsZero() {
			merged[i].Modified = e.Modified
		}
	}

	return merged
}

func sortEntries(entries []app.Entry) {
	slices.SortFunc(entries, func(a, b app.Entry) int {
		if a.IsFolder != b.IsFolder {
			if a.IsFolder {
				return -1
			}

			return 1
		}

		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}
