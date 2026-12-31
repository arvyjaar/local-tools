package minio

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"local-tools/internal/s3/app"
)

// TestStore runs against a real S3 endpoint, e.g. the RustFS service from compose.yaml:
//
//	S3_TEST_ENDPOINT=localhost:9000 go test ./internal/s3/out/minio/
func TestStore(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT not set")
	}

	store, err := New(Config{
		Endpoint:        endpoint,
		Region:          "us-east-1",
		Bucket:          "s3-manager-test",
		AccessKeyID:     envOr("S3_TEST_ACCESS_KEY_ID", "localadmin"),
		SecretAccessKey: envOr("S3_TEST_SECRET_ACCESS_KEY", "localadmin"),
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	if err = store.EnsureBucket(ctx); err != nil {
		t.Fatal(err)
	}

	root := "test-" + time.Now().Format("150405.000000") + "/"
	t.Cleanup(func() { _ = store.DeleteFolder(context.Background(), root) })

	protRoot := strings.TrimSuffix(root, "/") + "-prot/"
	t.Cleanup(func() { _ = store.DeleteFolder(context.Background(), protRoot) })
	t.Run("protection flag", func(t *testing.T) { testProtection(t, store, protRoot) })

	must(t, store.CreateFolder(ctx, root+"empty/", false))
	must(t, store.Upload(ctx, root+"docs/Directo-Jan.xls", strings.NewReader("xls"), -1, "application/vnd.ms-excel"))
	must(t, store.Upload(ctx, root+"docs/notes.txt", strings.NewReader("txt"), 3, "text/plain"))
	must(t, store.Upload(ctx, root+"top.txt", strings.NewReader("top"), 3, "text/plain"))
	must(t, store.Upload(ctx, root+"docs", strings.NewReader(""), 0, "")) // same-name marker, merged into docs/

	entries, _, err := store.List(ctx, root, 100)
	must(t, err)
	assertNames(t, "list root", entries, "docs/", "empty/", "top.txt")

	entries, _, err = store.List(ctx, root+"empty/", 100)
	must(t, err)
	assertNames(t, "list empty folder", entries)

	entries, _, err = store.Search(ctx, root, "directo", 100, 1000)
	must(t, err)
	assertNames(t, "search", entries, "docs/Directo-Jan.xls")

	entries, _, err = store.Search(ctx, root, "docs", 100, 1000)
	must(t, err)
	assertNames(t, "search folder", entries, "docs/", "docs/Directo-Jan.xls", "docs/notes.txt")

	sub, err := store.HasSubfolders(ctx, []string{root, root + "docs/", root + "empty/"})
	must(t, err)

	if !sub[root] || sub[root+"docs/"] || sub[root+"empty/"] {
		t.Fatalf("HasSubfolders: %v", sub)
	}

	stats, err := store.FolderStats(ctx, root+"docs/", 1000)
	must(t, err)

	if stats.Size != 6 || stats.Files != 2 || stats.Modified.IsZero() || stats.Truncated {
		t.Fatalf("docs/ stats: %+v", stats)
	}

	// A marker written after the files (as locking does) must not move the folder's date.
	filesModified := stats.Modified

	time.Sleep(1100 * time.Millisecond) // S3 dates have second precision on some servers
	must(t, store.SetProtected(ctx, root+"docs/", true))

	if stats, err = store.FolderStats(ctx, root+"docs/", 1000); err != nil || !stats.Modified.Equal(filesModified) {
		t.Fatalf("locking changed the folder date: %v -> %v (%v)", filesModified, stats.Modified, err)
	}

	empty, err := store.FolderStats(ctx, root+"empty/", 1000)
	if err != nil || empty.Files != 0 || empty.Modified.IsZero() {
		t.Fatalf("empty folder should take its marker's date: %+v, %v", empty, err)
	}

	if stats, err = store.FolderStats(ctx, root+"docs/", 1); err != nil || !stats.Truncated {
		t.Fatalf("capped stats should be truncated: %+v, %v", stats, err)
	}

	must(t, store.Delete(ctx, root+"top.txt"))
	must(t, store.DeleteFolder(ctx, root+"docs/"))

	entries, _, err = store.List(ctx, root, 100)
	must(t, err)
	assertNames(t, "after deletes", entries, "empty/")
}

func testProtection(t *testing.T, store *Store, root string) {
	ctx := t.Context()

	must(t, store.CreateFolder(ctx, root+"locked/", true))
	must(t, store.CreateFolder(ctx, root+"open/", false))
	must(t, store.Upload(ctx, root+"implicit/file.txt", strings.NewReader("x"), 1, "text/plain")) // folder with no marker

	flags := func() map[string]bool {
		entries, _, err := store.List(ctx, root, 100)
		must(t, err)

		got := map[string]bool{}
		for _, e := range entries {
			got[e.Name] = e.Protected
		}

		return got
	}

	if got := flags(); !got["locked/"] || got["open/"] || got["implicit/"] {
		t.Fatalf("created flags: %v", got)
	}

	must(t, store.SetProtected(ctx, root+"locked/", false))  // copy in place, clearing metadata
	must(t, store.SetProtected(ctx, root+"open/", true))     // copy in place, adding metadata
	must(t, store.SetProtected(ctx, root+"implicit/", true)) // creates the marker
	must(t, store.SetProtected(ctx, root+"missing/", false)) // nothing to clear

	if got := flags(); got["locked/"] || !got["open/"] || !got["implicit/"] || len(got) != 3 {
		t.Fatalf("toggled flags: %v", got)
	}

	below, err := store.ProtectedBelow(ctx, root)
	must(t, err)

	if below != root+"implicit/" {
		t.Fatalf("ProtectedBelow = %q", below)
	}

	if obj, err := store.Download(ctx, root+"implicit/file.txt"); err != nil {
		t.Fatalf("files in a protected folder must be untouched: %v", err)
	} else {
		_ = obj.Body.Close()
	}
}

func TestMergeMarkers(t *testing.T) {
	modified := time.Date(2026, 4, 29, 7, 10, 0, 0, time.UTC)
	entries := []app.Entry{
		{Key: "backups", Name: "backups", Modified: modified}, // empty marker: merged
		{Key: "backups/", Name: "backups/", IsFolder: true},
		{Key: "logs", Name: "logs", Size: 10}, // has content: kept as a file
		{Key: "logs/", Name: "logs/", IsFolder: true},
		{Key: "empty.txt", Name: "empty.txt"}, // no folder of that name: kept
	}

	got := mergeMarkers(entries, map[string]bool{"backups/": true, "logs/": true})
	assertNames(t, "merge", got, "backups/", "logs", "logs/", "empty.txt")

	if !got[0].Modified.Equal(modified) {
		t.Fatalf("merged folder should carry the marker's time, got %v", got[0].Modified)
	}
}

func assertNames(t *testing.T, step string, entries []app.Entry, want ...string) {
	t.Helper()

	got := make([]string, len(entries))
	for i, e := range entries {
		got[i] = e.Name
	}

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s: got %v, want %v", step, got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
