package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

// fakeStore keeps objects in a map and derives folders from "/" in keys, like S3 listings do.
// protected holds the folder markers carrying the protected flag.
type fakeStore struct {
	objects   map[string][]byte
	protected map[string]bool
}

func newFakeStore(keys ...string) *fakeStore {
	s := &fakeStore{objects: map[string][]byte{}, protected: map[string]bool{}}
	for _, k := range keys {
		s.objects[k] = []byte("data")
	}

	return s
}

func (s *fakeStore) Bucket() string { return "test" }

func (s *fakeStore) List(_ context.Context, prefix string, _ int) ([]app.Entry, bool, error) {
	seen := map[string]bool{}

	var entries []app.Entry

	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		rest, ok := strings.CutPrefix(key, prefix)
		if !ok || rest == "" {
			continue
		}

		if i := strings.Index(rest, "/"); i >= 0 {
			if !seen[rest[:i+1]] {
				seen[rest[:i+1]] = true
				key := prefix + rest[:i+1]
				entries = append(entries, app.Entry{Key: key, Name: rest[:i+1], IsFolder: true, Protected: s.protected[key]})
			}

			continue
		}

		entries = append(entries, app.Entry{Key: key, Name: rest, Size: int64(len(s.objects[key]))})
	}

	return entries, false, nil
}

func (s *fakeStore) Search(_ context.Context, prefix, query string, _, _ int) ([]app.Entry, bool, error) {
	var entries []app.Entry

	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if rest, ok := strings.CutPrefix(key, prefix); ok && strings.Contains(strings.ToLower(rest), strings.ToLower(query)) {
			entries = append(entries, app.Entry{Key: key, Name: rest, IsFolder: strings.HasSuffix(key, "/")})
		}
	}

	return entries, false, nil
}

func (s *fakeStore) CreateFolder(_ context.Context, key string, protected bool) error {
	s.objects[key] = nil
	s.protected[key] = protected

	return nil
}

func (s *fakeStore) SetProtected(_ context.Context, key string, protected bool) error {
	if protected {
		s.objects[key] = nil
	}

	s.protected[key] = protected

	return nil
}

func (s *fakeStore) ProtectedFolders(_ context.Context, keys []string) (map[string]bool, error) {
	flags := map[string]bool{}
	for _, k := range keys {
		flags[k] = s.protected[k]
	}

	return flags, nil
}

func (s *fakeStore) ProtectedBelow(_ context.Context, prefix string) (string, error) {
	for _, k := range slices.Sorted(maps.Keys(s.protected)) {
		if s.protected[k] && k != prefix && strings.HasPrefix(k, prefix) {
			return k, nil
		}
	}

	return "", nil
}

func (s *fakeStore) HasSubfolders(_ context.Context, prefixes []string) (map[string]bool, error) {
	result := map[string]bool{}

	for _, prefix := range prefixes {
		for k := range s.objects {
			if rest, ok := strings.CutPrefix(k, prefix); ok && strings.Contains(rest, "/") {
				result[prefix] = true
			}
		}
	}

	return result, nil
}

func (s *fakeStore) DeleteFolder(_ context.Context, prefix string) error {
	maps.DeleteFunc(s.objects, func(k string, _ []byte) bool { return strings.HasPrefix(k, prefix) })
	maps.DeleteFunc(s.protected, func(k string, _ bool) bool { return strings.HasPrefix(k, prefix) })

	return nil
}

func (s *fakeStore) Upload(_ context.Context, key string, body io.Reader, _ int64, _ string) error {
	data, err := io.ReadAll(body)
	s.objects[key] = data

	return err
}

func (s *fakeStore) FolderStats(_ context.Context, prefix string, maxScan int) (app.FolderStats, error) {
	var stats app.FolderStats

	for k, data := range s.objects {
		if !strings.HasPrefix(k, prefix) {
			continue
		}

		if stats.Files+1 > maxScan {
			stats.Truncated = true

			break
		}

		stats.Size += int64(len(data))
		if !strings.HasSuffix(k, "/") {
			stats.Files++
		}
	}

	return stats, nil
}

func (s *fakeStore) Delete(_ context.Context, key string) error {
	delete(s.objects, key)

	return nil
}

func (s *fakeStore) Download(_ context.Context, key string) (app.Object, error) {
	data, ok := s.objects[key]
	if !ok {
		return app.Object{}, app.ErrNotFound
	}

	return app.Object{Body: io.NopCloser(bytes.NewReader(data)), Size: int64(len(data)), ContentType: "text/plain"}, nil
}

func newTestServer(t *testing.T, store *fakeStore) http.Handler {
	t.Helper()

	return newProtectedTestServer(t, store, "")
}

func newProtectedTestServer(t *testing.T, store *fakeStore, protected string) http.Handler {
	t.Helper()

	application, err := app.NewApplication(store, protected)
	if err != nil {
		t.Fatal(err)
	}

	log := zerolog.Nop()

	h, err := New(application, ui.NewShell(log, Section), log, 1<<20)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	h.Mount(mux)

	return mux
}

func do(t *testing.T, h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()

	req.Header.Set("HX-Request", "true")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestBrowse(t *testing.T) {
	h := newTestServer(t, newFakeStore("reports/2026/jan.xls", "reports/readme.txt", "top.txt"))

	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/?prefix=reports", nil))

	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "2026/") || !strings.Contains(body, "readme.txt") || strings.Contains(body, "top.txt") {
		t.Fatalf("unexpected listing (%d):\n%s", rec.Code, body)
	}

	if strings.Contains(body, "<html") {
		t.Fatal("htmx request should get the fragment, not the full page")
	}
}

func TestCreateFolder(t *testing.T) {
	store := newFakeStore()
	h := newTestServer(t, store)

	req := httptest.NewRequest(http.MethodPost, "/s3/folders?prefix=a/", strings.NewReader("name=new"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if rec := do(t, h, req); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if _, ok := store.objects["a/new/"]; !ok {
		t.Fatalf("folder marker not created: %v", store.objects)
	}
}

func TestCreateFolderRejectsSlash(t *testing.T) {
	store := newFakeStore()
	h := newTestServer(t, store)

	req := httptest.NewRequest(http.MethodPost, "/s3/folders", strings.NewReader("name=a/b"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := do(t, h, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", rec.Code)
	}

	if toast := triggers(t, rec)["notify"]; toast["level"] != "error" || !strings.Contains(toast["message"], "/") {
		t.Fatalf("expected an error toast, got %v", toast)
	}

	if len(store.objects) != 0 {
		t.Fatalf("nothing should be created: %v", store.objects)
	}
}

func TestDeleteFolder(t *testing.T) {
	store := newFakeStore("a/", "a/x.txt", "a/b/y.txt", "ab.txt")
	h := newTestServer(t, store)

	if rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=a/", nil)); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if got := slices.Collect(maps.Keys(store.objects)); !slices.Equal(got, []string{"ab.txt"}) {
		t.Fatalf("remaining objects: %v", got)
	}
}

func TestDeleteFolderRefusesBucketRoot(t *testing.T) {
	store := newFakeStore("x.txt")
	h := newTestServer(t, store)

	if rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=/", nil)); rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}

	if len(store.objects) != 1 {
		t.Fatal("bucket root must not be deleted")
	}
}

func TestUpload(t *testing.T) {
	store := newFakeStore()
	h := newTestServer(t, store)

	var body bytes.Buffer

	mw := multipart.NewWriter(&body)
	for name, content := range map[string]string{"one.txt": "1", "two.txt": "22"} {
		fw, _ := mw.CreateFormFile("files", name)
		_, _ = fw.Write([]byte(content))
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/s3/files?prefix=docs", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	if rec := do(t, h, req); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if string(store.objects["docs/one.txt"]) != "1" || string(store.objects["docs/two.txt"]) != "22" {
		t.Fatalf("unexpected objects: %v", store.objects)
	}
}

func TestDeleteFile(t *testing.T) {
	store := newFakeStore("docs/a.txt", "docs/b.txt")
	h := newTestServer(t, store)

	rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/files?key=docs/a.txt", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "b.txt") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if _, ok := store.objects["docs/a.txt"]; ok {
		t.Fatal("file not deleted")
	}
}

func TestSearch(t *testing.T) {
	h := newTestServer(t, newFakeStore("docs/2026/Directo-Jan.xls", "docs/other.txt", "elsewhere/directo.xls"))

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/search?prefix=docs/&q=directo", nil)).Body.String()

	if !strings.Contains(body, "2026/Directo-Jan.xls") || strings.Contains(body, "other.txt") || strings.Contains(body, "elsewhere") {
		t.Fatalf("unexpected results:\n%s", body)
	}
}

func TestDownload(t *testing.T) {
	h := newTestServer(t, newFakeStore("docs/a.txt"))

	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/files?key=docs/a.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "data" || !strings.Contains(rec.Header().Get("Content-Disposition"), `filename=a.txt`) {
		t.Fatalf("status %d, disposition %q, body %q", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body)
	}
}

func TestTreeLazyLevel(t *testing.T) {
	h := newTestServer(t, newFakeStore("a/b/c.txt", "a/d/", "a/file.txt", "z/"))

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/tree?prefix=a/", nil)).Body.String()

	if !strings.Contains(body, `data-prefix="a/b/"`) || !strings.Contains(body, `data-prefix="a/d/"`) {
		t.Fatalf("expected subfolders of a/:\n%s", body)
	}

	if strings.Contains(body, "file.txt") || strings.Contains(body, `data-prefix="z/"`) {
		t.Fatalf("tree must list only subfolders of a/:\n%s", body)
	}
}

func TestPageTreeExpandedToCurrentFolder(t *testing.T) {
	h := newTestServer(t, newFakeStore("a/b/c/x.txt", "a/other/", "z/"))

	req := httptest.NewRequest(http.MethodGet, "/s3/?prefix=a/b/", nil) // full page, not htmx
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()

	// a/ and a/b/ are expanded with their children rendered; a/b/ is current; z/ stays collapsed.
	for _, want := range []string{
		`data-prefix="a/" open`,
		`data-prefix="a/b/" open`,
		`data-prefix="a/b/c/"`,
		`data-prefix="a/other/"`,
		`<summary class="current">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}

	if strings.Contains(body, `data-prefix="z/" open`) {
		t.Error("folders off the current path must stay collapsed")
	}
}

func TestFolderChangesRefreshTree(t *testing.T) {
	h := newTestServer(t, newFakeStore())

	req := httptest.NewRequest(http.MethodPost, "/s3/folders?prefix=a/", strings.NewReader("name=new"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	events := triggers(t, do(t, h, req))
	if events["folders-changed"]["prefix"] != "a/" {
		t.Fatalf("expected the sidebar refresh for a/, got %v", events)
	}

	if events["notify"]["level"] != "success" || events["notify"]["message"] != `Created folder "new".` {
		t.Fatalf("expected a success toast, got %v", events)
	}
}

// triggers decodes the HX-Trigger response header: event name -> detail.
func triggers(t *testing.T, rec *httptest.ResponseRecorder) map[string]map[string]string {
	t.Helper()

	events := map[string]map[string]string{}
	if err := json.Unmarshal([]byte(rec.Header().Get("HX-Trigger")), &events); err != nil {
		t.Fatalf("HX-Trigger %q: %v", rec.Header().Get("HX-Trigger"), err)
	}

	return events
}

func TestDeleteProtectedFolderNeedsTypedName(t *testing.T) {
	store := newFakeStore("archive/", "archive/a.xls", "other/")
	h := newProtectedTestServer(t, store, "archive/")

	for _, url := range []string{"/s3/folders?key=archive/", "/s3/folders?key=archive/&confirm=arch", "/s3/files?key=archive/a.xls"} {
		if rec := do(t, h, httptest.NewRequest(http.MethodDelete, url, nil)); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status %d, want 422", url, rec.Code)
		}
	}

	if len(store.objects) != 3 {
		t.Fatalf("nothing should be deleted yet: %v", store.objects)
	}

	if rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/files?key=archive/a.xls&confirm=a.xls", nil)); rec.Code != http.StatusOK {
		t.Fatalf("file with typed name: status %d", rec.Code)
	}

	if rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=archive/&confirm=archive", nil)); rec.Code != http.StatusOK {
		t.Fatalf("folder with typed name: status %d", rec.Code)
	}

	if got := slices.Collect(maps.Keys(store.objects)); !slices.Equal(got, []string{"other/"}) {
		t.Fatalf("remaining objects: %v", got)
	}
}

func TestProtectedFolderMarkedInListing(t *testing.T) {
	h := newProtectedTestServer(t, newFakeStore("archive/x.xls", "other/"), "archive/")

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/", nil)).Body.String()

	if !strings.Contains(body, `data-confirm-name="archive"`) || !strings.Contains(body, "icons.svg#lock") {
		t.Fatalf("protected folder should require its name and show a lock:\n%s", body)
	}

	if strings.Count(body, "data-confirm-name") != 1 {
		t.Fatalf("only the protected folder should require a typed name:\n%s", body)
	}
}

func TestCreateProtectedFolder(t *testing.T) {
	store := newFakeStore()
	h := newTestServer(t, store)

	req := httptest.NewRequest(http.MethodPost, "/s3/folders", strings.NewReader("name=vault&protected=true"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if rec := do(t, h, req); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Unlock") {
		t.Fatalf("status %d:\n%s", rec.Code, rec.Body)
	}

	if !store.protected["vault/"] {
		t.Fatal("folder should be created with the protected flag")
	}
}

func TestLockToggle(t *testing.T) {
	store := newFakeStore("docs/a.txt")
	h := newTestServer(t, store)

	if rec := do(t, h, httptest.NewRequest(http.MethodPost, "/s3/folders/protection?key=docs/&protected=true", nil)); rec.Code != http.StatusOK {
		t.Fatalf("lock: status %d", rec.Code)
	}

	rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=docs/", nil))
	if events := triggers(t, rec); rec.Code != http.StatusUnprocessableEntity || events["confirm-required"]["name"] != "docs" || events["notify"] != nil {
		t.Fatalf("locked delete: status %d, events %v (want confirm-required and no toast)", rec.Code, events)
	}

	// files inside a locked folder are covered too, and the listing says so
	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/?prefix=docs/", nil)).Body.String()
	if !strings.Contains(body, `data-confirm-name="a.txt"`) {
		t.Fatalf("file inside a locked folder should ask for its name:\n%s", body)
	}

	if rec := do(t, h, httptest.NewRequest(http.MethodPost, "/s3/folders/protection?key=docs/&protected=false", nil)); rec.Code != http.StatusOK {
		t.Fatalf("unlock: status %d", rec.Code)
	}

	if rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=docs/", nil)); rec.Code != http.StatusOK {
		t.Fatalf("unlocked delete: status %d", rec.Code)
	}
}

func TestDeleteParentOfDeepProtectedFolder(t *testing.T) {
	store := newFakeStore("a/b/c/x.txt")
	store.protected["a/b/c/"] = true
	h := newTestServer(t, store)

	// The root listing cannot know about a/b/c/, so the server must catch it.
	rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=a/", nil))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "a/b/c/") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if rec = do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/folders?key=a/&confirm=a", nil)); rec.Code != http.StatusOK {
		t.Fatalf("with typed name: status %d", rec.Code)
	}

	if len(store.objects) != 0 {
		t.Fatalf("remaining: %v", store.objects)
	}
}

func TestConfigProtectedCannotBeUnlocked(t *testing.T) {
	h := newProtectedTestServer(t, newFakeStore("archive/"), "archive/")

	if rec := do(t, h, httptest.NewRequest(http.MethodPost, "/s3/folders/protection?key=archive/&protected=false", nil)); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestFolderRowsLoadStats(t *testing.T) {
	store := newFakeStore("docs/a.txt", "docs/sub/b.txt")
	h := newTestServer(t, store)

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/", nil)).Body.String()
	if !strings.Contains(body, `hx-get="/s3/folders/stats?key=docs%2F"`) {
		t.Fatalf("folder row should load its totals:\n%s", body)
	}

	body = do(t, h, httptest.NewRequest(http.MethodGet, "/s3/folders/stats?key=docs/", nil)).Body.String()
	if !strings.Contains(body, "8 B") || !strings.Contains(body, "2 files") {
		t.Fatalf("stats cells:\n%s", body)
	}

	// cached until a change is made through the UI
	store.objects["docs/c.txt"] = []byte("data")
	if body = do(t, h, httptest.NewRequest(http.MethodGet, "/s3/folders/stats?key=docs/", nil)).Body.String(); !strings.Contains(body, "8 B") {
		t.Fatalf("expected cached totals:\n%s", body)
	}

	do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/files?key=docs/c.txt", nil))
	store.objects["docs/d.txt"] = []byte("data") // added after the delete cleared the cache

	if body = do(t, h, httptest.NewRequest(http.MethodGet, "/s3/folders/stats?key=docs/", nil)).Body.String(); !strings.Contains(body, "12 B") {
		t.Fatalf("expected fresh totals after a change:\n%s", body)
	}
}

func TestChangeFromSearchReplacesURL(t *testing.T) {
	h := newTestServer(t, newFakeStore("reports/2026/jan.xls", "reports/2026/feb.xls"))

	// Deleting a search result from the bucket root shows the file's folder, so the URL must follow.
	rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/s3/files?key=reports/2026/jan.xls", nil))
	if got := rec.Header().Get("HX-Replace-Url"); got != "/s3/?prefix=reports%2F2026%2F" {
		t.Fatalf("HX-Replace-Url = %q", got)
	}

	if got := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/?prefix=reports/", nil)).Header().Get("HX-Replace-Url"); got != "" {
		t.Fatalf("navigation must not replace the URL htmx pushes, got %q", got)
	}
}

func TestTreeShowsExpandOnlyWithSubfolders(t *testing.T) {
	h := newTestServer(t, newFakeStore("a/b/c.txt", "z/", "z/file.txt"))

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/tree", nil)).Body.String()

	if !strings.Contains(body, `hx-get="/s3/tree?prefix=a%2F"`) {
		t.Fatalf("a/ has subfolders, so it should load them when opened:\n%s", body)
	}

	if !strings.Contains(body, `data-children-of="z/" data-loaded="true" data-empty`) || strings.Contains(body, `/s3/tree?prefix=z%2F`) {
		t.Fatalf("z/ has only files, so it should render as an empty, loaded node:\n%s", body)
	}
}

func postForm(target, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return req
}

func TestDeleteSelected(t *testing.T) {
	store := newFakeStore("docs/a.txt", "docs/b.txt", "docs/sub/c.txt", "docs/keep.txt", "other/x.txt")
	h := newTestServer(t, store)

	// docs/sub/c.txt is inside the selected docs/sub/, as search results can select.
	rec := do(t, h, postForm("/s3/delete?prefix=docs/", "key=docs/a.txt&key=docs/b.txt&key=docs/sub/&key=docs/sub/c.txt"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if got := slices.Sorted(maps.Keys(store.objects)); !slices.Equal(got, []string{"docs/keep.txt", "other/x.txt"}) {
		t.Fatalf("remaining objects: %v", got)
	}

	events := triggers(t, rec)
	if events["notify"]["message"] != "Deleted 3 items." || events["folders-changed"]["prefix"] != "docs/" {
		t.Fatalf("events %v", events)
	}

	if got := rec.Header().Get("HX-Replace-Url"); got != "/s3/?prefix=docs%2F" {
		t.Fatalf("HX-Replace-Url = %q", got)
	}
}

func TestDeleteSelectedRejectsBadKeys(t *testing.T) {
	store := newFakeStore("a.txt")
	h := newTestServer(t, store)

	for _, body := range []string{"", "key=/", "key=a/../b/", "key=/a.txt"} {
		if rec := do(t, h, postForm("/s3/delete", body)); rec.Code < 400 {
			t.Errorf("%q: status %d, want an error", body, rec.Code)
		}
	}

	if len(store.objects) != 1 {
		t.Fatalf("nothing should be deleted: %v", store.objects)
	}
}

func TestDeleteSelectedProtectedNeedsCount(t *testing.T) {
	store := newFakeStore("vault/x.txt", "docs/a.txt")
	store.protected["vault/"] = true
	h := newTestServer(t, store)

	rec := do(t, h, postForm("/s3/delete", "key=vault/&key=docs/a.txt"))
	if events := triggers(t, rec); rec.Code != http.StatusUnprocessableEntity || events["confirm-required"]["name"] != "2 items" {
		t.Fatalf("status %d, events %v", rec.Code, events)
	}

	if len(store.objects) != 2 {
		t.Fatalf("nothing should be deleted yet: %v", store.objects)
	}

	if rec = do(t, h, postForm("/s3/delete", "key=vault/&key=docs/a.txt&confirm=2+items")); rec.Code != http.StatusOK {
		t.Fatalf("with the count typed: status %d", rec.Code)
	}

	if len(store.objects) != 0 {
		t.Fatalf("remaining: %v", store.objects)
	}
}

func TestSearchQueryInURL(t *testing.T) {
	h := newTestServer(t, newFakeStore("docs/report.pdf", "docs/other.txt"))

	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/search?prefix=docs/&q=report", nil))
	if got := rec.Header().Get("HX-Replace-Url"); got != "/s3/?prefix=docs%2F&q=report" {
		t.Fatalf("HX-Replace-Url = %q", got)
	}

	if got := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/search?prefix=docs/&q=", nil)).Header().Get("HX-Replace-Url"); got != "/s3/?prefix=docs%2F" {
		t.Fatalf("cleared search: HX-Replace-Url = %q", got)
	}

	// Reloading that URL shows the results, with the query in the search box.
	req := httptest.NewRequest(http.MethodGet, "/s3/?prefix=docs/&q=report", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "report.pdf") || strings.Contains(body, "other.txt") || !strings.Contains(body, `value="report"`) {
		t.Fatalf("page with ?q:\n%s", body)
	}
}

func TestFragmentCarriesTitle(t *testing.T) {
	h := newTestServer(t, newFakeStore("docs/a.txt"))

	body := do(t, h, httptest.NewRequest(http.MethodGet, "/s3/?prefix=docs/", nil)).Body.String()
	if !strings.Contains(body, "<title>docs · test · S3 Manager</title>") {
		t.Fatalf("fragment should carry the folder's title:\n%s", body)
	}
}

func TestInvalidProtectionLeavesMarkerAlone(t *testing.T) {
	for _, query := range []string{"", "&protected=", "&protected=typo", "&protected=false&protected=true"} {
		store := newFakeStore("docs/a.txt")
		store.protected["docs/"] = true
		rec := do(t, newTestServer(t, store), httptest.NewRequest(http.MethodPost, "/s3/folders/protection?key=docs/"+query, nil))
		if rec.Code != http.StatusBadRequest || !store.protected["docs/"] {
			t.Errorf("%q: status %d, protection %v", query, rec.Code, store.protected)
		}
	}
}

func TestUnexpectedS3FailureKeepsCausePrivate(t *testing.T) {
	var log bytes.Buffer
	h := Handler{log: zerolog.New(&log)}
	req := httptest.NewRequest(http.MethodGet, "/s3/", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	h.fail(rec, req, fmt.Errorf("private-storage-error: %w", io.ErrUnexpectedEOF))
	if rec.Code != http.StatusBadGateway || !strings.Contains(log.String(), "private-storage-error") ||
		strings.Contains(rec.Body.String()+rec.Header().Get("HX-Trigger"), "private-storage-error") {
		t.Fatalf("unexpected response %d %v %q or log %s", rec.Code, rec.Header(), rec.Body, log.String())
	}
}
