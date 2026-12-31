package web

import (
	"local-tools/internal/s3/app"
	"local-tools/internal/ui"
)

type treeView struct {
	Prefix      string
	Root, Empty bool
	Nodes       []nodeView
}

type nodeView struct {
	Key, Name, URL, ChildrenURL      string
	Open, Current, Protected, Loaded bool
	Children                         treeView
}

func buildTree(l app.TreeLevel) treeView {
	v := treeView{Prefix: l.Prefix, Root: l.Prefix == "", Empty: len(l.Nodes) == 0}
	for _, n := range l.Nodes {
		row := nodeView{Key: n.Key, Name: n.Name, URL: browseURL(n.Key), Open: n.Open, Current: n.Current, Protected: n.Protected, Loaded: n.Loaded}
		if n.Loaded {
			row.Children = buildTree(n.Children)
		} else {
			row.ChildrenURL = ui.WithQuery(base+"/tree", "prefix", n.Key)
		}
		v.Nodes = append(v.Nodes, row)
	}
	return v
}

type statsView struct {
	Bytes, Timestamp      int64
	Title, Size, Modified string
}

func buildStats(s app.FolderStats) statsView {
	v := statsView{Bytes: s.Size, Size: ui.Size(s.Size), Title: ui.Count(s.Files) + " file"}
	if s.Files != 1 {
		v.Title += "s"
	}
	if s.Truncated {
		v.Title += "; stopped counting after " + ui.Count(s.Files) + ", so the real totals are larger"
		v.Size = "> " + v.Size
	}
	if !s.Modified.IsZero() {
		v.Modified = ui.Time(s.Modified)
		v.Timestamp = s.Modified.Unix()
	}
	return v
}
