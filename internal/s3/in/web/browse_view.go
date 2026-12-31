package web

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

type browserView struct {
	Bucket, Prefix, Query, Title      string
	AtRoot                            bool
	SearchURL, CreateURL, DeleteURL   string
	MatchCount, ParentURL, EntryCount string
	MoreURL, MaxURL, Step, Max        string
	Truncated, ShowLimit              bool
	Rows                              []entryView
	Crumbs                            []crumb
	Partial                           bool     // rendered as a fragment, which carries its own <title> for htmx to apply
	Tree                              treeView // full page only
}

type crumb struct {
	Name    string
	URL     string
	Current bool // the last one: the folder shown
}

func breadcrumbs(prefix string) []crumb {
	crumbs := []crumb{}
	acc := ""

	for seg := range strings.SplitSeq(strings.TrimSuffix(prefix, "/"), "/") {
		if seg == "" {
			continue
		}

		acc += seg + "/"
		crumbs = append(crumbs, crumb{Name: seg, URL: browseURL(acc)})
	}

	if len(crumbs) > 0 {
		crumbs[len(crumbs)-1].Current = true
	}

	return crumbs
}

type entryView struct {
	FileIcon                                string
	Key, Name, Label                        string
	URL, DeleteURL, ProtectionURL, StatsURL string
	IsFolder, Locked, ConfigLocked          bool
	ShowProtection, Protected               bool
	ConfirmName, Size, Modified             string
	Bytes, Timestamp                        int64
}

func buildListing(l app.Listing) browserView {
	v := browserView{
		AtRoot: l.Prefix == "", Bucket: l.Bucket, Prefix: l.Prefix, Title: strings.TrimSuffix(l.Prefix, "/"), Query: l.Query,
		Crumbs: breadcrumbs(l.Prefix), Truncated: l.Truncated,
		SearchURL: ui.WithQuery(base+"/search", "prefix", l.Prefix),
		CreateURL: ui.WithQuery(base+"/folders", "prefix", l.Prefix),
		DeleteURL: ui.WithQuery(base+"/delete", "prefix", l.Prefix),
	}
	if l.Query != "" {
		v.MatchCount = fmt.Sprintf("%d matches", len(l.Entries))
		if len(l.Entries) == 1 {
			v.MatchCount = "1 match"
		}
	} else {
		if l.Prefix != "" {
			v.ParentURL = browseURL(app.ParentPrefix(l.Prefix))
		}
		if l.Truncated {
			v.ShowLimit = true
			v.EntryCount = ui.Count(len(l.Entries))
			if l.Limit < app.MaxEntries {
				v.Step, v.Max = ui.Count(app.PageSize), ui.Count(app.MaxEntries)
				more := func(n int) string { return ui.WithQuery(base+"/", "prefix", l.Prefix, "limit", strconv.Itoa(n)) }
				v.MoreURL, v.MaxURL = more(min(l.Limit+app.PageSize, app.MaxEntries)), more(app.MaxEntries)
			}
		}
	}
	for _, e := range l.Entries {
		row := entryView{Key: e.Key, Name: e.Name, Label: app.ConfirmName(e.Key), IsFolder: e.IsFolder,
			ConfirmName: e.ConfirmName, Locked: e.Locked}
		if e.IsFolder {
			row.Name = strings.TrimSuffix(e.Name, "/")
			row.ConfigLocked = e.ConfigLocked
			row.ShowProtection = !row.ConfigLocked
			row.Protected = e.Protected
			row.URL = browseURL(e.Key)
			row.DeleteURL = ui.WithQuery(base+"/folders", "key", e.Key)
			row.StatsURL = ui.WithQuery(base+"/folders/stats", "key", e.Key)
			row.ProtectionURL = ui.WithQuery(base+"/folders/protection", "key", e.Key, "protected", strconv.FormatBool(!e.Protected))
		} else {
			row.FileIcon = fileIcon(e.Name)
			row.URL = ui.WithQuery(base+"/files", "key", e.Key)
			row.DeleteURL = row.URL
			row.Bytes, row.Size = e.Size, ui.Size(e.Size)
			if !e.Modified.IsZero() {
				row.Timestamp, row.Modified = e.Modified.Unix(), ui.Time(e.Modified)
			}
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}

func fileIcon(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".avif":
		return "picture"
	case ".json", ".xml", ".toml", ".yaml", ".yml", ".js", ".css", ".html", ".go", ".sql":
		return "code"
	case ".zip", ".gz", ".tar", ".rar", ".7z":
		return "archive"
	default:
		return "file"
	}
}
