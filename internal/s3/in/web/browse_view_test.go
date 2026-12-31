package web

import (
	"testing"

	"local-tools/internal/s3/app"
)

func TestBuildListingFromValues(t *testing.T) {
	v := buildListing(app.Listing{Entries: []app.ListedEntry{
		{Entry: app.Entry{Key: "docs/", Name: "docs/", IsFolder: true}, Locked: true, ConfigLocked: true, ConfirmName: "docs"},
		{Entry: app.Entry{Key: "docs/file", Name: "file"}, ConfirmName: "file"},
	}})
	folder, file := v.Rows[0], v.Rows[1]
	if !folder.Locked || folder.ShowProtection || folder.ConfirmName != "docs" || file.Locked || file.ConfirmName != "file" {
		t.Fatalf("unexpected rows %+v", v.Rows)
	}
}
