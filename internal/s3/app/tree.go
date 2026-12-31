package app

import (
	"context"
	"strings"
)

// TreeLevel is one level of the sidebar folder tree: the subfolders of Prefix.
type TreeLevel struct {
	Prefix string
	Nodes  []TreeNode
}

type TreeNode struct {
	Key       string
	Name      string
	Open      bool // expanded
	Loaded    bool // Children are filled in; otherwise they load when the node is first expanded
	Current   bool
	Protected bool
	Children  TreeLevel
}

// Tree returns the subfolders of prefix or, with open, the whole tree expanded down to that folder.
func (s *BrowseService) Tree(ctx context.Context, prefix, open string) (TreeLevel, error) {
	prefix, err := CleanPrefix(prefix)
	if err != nil {
		return TreeLevel{}, err
	}

	if open, err = CleanPrefix(open); err != nil {
		return TreeLevel{}, err
	}

	if open != "" {
		prefix = ""
	}

	return s.buildTree(ctx, prefix, open)
}

// buildTree lists the subfolders of prefix, recursing only into the folders on the path to open.
// Folders without subfolders are rendered as loaded and empty, so they show no expand marker.
func (s *BrowseService) buildTree(ctx context.Context, prefix, open string) (TreeLevel, error) {
	entries, _, err := s.store.List(ctx, prefix, PageSize)
	if err != nil {
		return TreeLevel{}, err
	}

	var collapsed []string // folders off the path to open, whose children are not rendered

	for _, e := range entries {
		if e.IsFolder && !strings.HasPrefix(open, e.Key) {
			collapsed = append(collapsed, e.Key)
		}
	}

	hasSubfolders, err := s.store.HasSubfolders(ctx, collapsed)
	if err != nil {
		return TreeLevel{}, err
	}

	list := TreeLevel{Prefix: prefix}

	for _, e := range entries {
		if !e.IsFolder {
			continue
		}

		node := TreeNode{
			Key:       e.Key,
			Name:      strings.TrimSuffix(e.Name, "/"),
			Current:   e.Key == open,
			Protected: s.protection.Locked(e),
		}

		switch {
		case strings.HasPrefix(open, e.Key):
			node.Open, node.Loaded = true, true

			if node.Children, err = s.buildTree(ctx, e.Key, open); err != nil {
				return TreeLevel{}, err
			}
		case !hasSubfolders[e.Key]:
			node.Loaded, node.Children = true, TreeLevel{Prefix: e.Key}
		}

		list.Nodes = append(list.Nodes, node)
	}

	return list, nil
}
