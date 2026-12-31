package internal

import (
	"html/template"
	"os"
	"path/filepath"
	"testing"
	"text/template/parse"
)

// Check the unescaped syntax tree, before html/template adds its escaping calls.
func TestPresentationOnlyTemplates(t *testing.T) {
	for _, pattern := range []string{"ui/templates/*.html", "*/in/web/templates/*.html"} {
		paths, err := filepath.Glob(pattern)
		if err != nil || len(paths) == 0 {
			t.Fatalf("find %s: %v", pattern, err)
		}
		for _, path := range paths {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			templates, err := template.New(path).Parse(string(content))
			if err != nil {
				t.Fatal(err)
			}
			for _, tmpl := range templates.Templates() {
				checkNodes(t, path, tmpl.Tree.Root)
			}
		}
	}
}

func checkNodes(t *testing.T, path string, list *parse.ListNode) {
	if list == nil {
		return
	}
	for _, node := range list.Nodes {
		var pipe *parse.PipeNode
		var branch *parse.BranchNode
		switch n := node.(type) {
		case *parse.IfNode:
			branch = &n.BranchNode
		case *parse.RangeNode:
			branch = &n.BranchNode
		case *parse.WithNode:
			branch = &n.BranchNode
		case *parse.ActionNode:
			pipe = n.Pipe
		case *parse.TemplateNode:
			pipe = n.Pipe
		}
		if branch != nil {
			pipe = branch.Pipe
			checkNodes(t, path, branch.List)
			checkNodes(t, path, branch.ElseList)
		}
		if pipe == nil {
			continue
		}
		if len(pipe.Cmds) == 1 && len(pipe.Cmds[0].Args) == 1 {
			switch pipe.Cmds[0].Args[0].(type) {
			case *parse.FieldNode, *parse.VariableNode, *parse.DotNode, *parse.StringNode:
				continue
			}
		}
		t.Errorf("%s:%d prepare this value in Go: %s", path, pipe.Line, pipe)
	}
}
