package internal

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Check direct dependencies in view files and the renderer. Indirect effects
// through ordinary helper calls still need review.
func TestPresentationBoundaries(t *testing.T) {
	for _, pattern := range []string{"*/in/web/*.go", "ui/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("find %s: %v", pattern, err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			t.Run(path, func(t *testing.T) {
				for _, issue := range presentationIssues(t, path, nil) {
					t.Error(issue)
				}
			})
		}
	}
}

func presentationIssues(t *testing.T, path string, src any) []string {
	t.Helper()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var issues []string
	report := func(n ast.Node, reason string) {
		issues = append(issues, fmt.Sprintf("%s: %s", set.Position(n.Pos()), reason))
	}
	name := filepath.Base(path)
	view := name == "view.go" || strings.HasSuffix(name, "_view.go")
	renderer := filepath.ToSlash(path) == "ui/renderer.go"
	web := strings.Contains(filepath.ToSlash(path), "/in/web/")
	imports := map[string]string{}
	for _, spec := range file.Imports {
		pkg, _ := strconv.Unquote(spec.Path.Value)
		alias := filepath.Base(pkg)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		imports[alias] = pkg
		if !view && !renderer {
			continue
		}
		switch pkg {
		case "net/http", "context", "log", "log/slog", "github.com/rs/zerolog", "os", "os/exec", "net", "database/sql":
			report(spec, "keep transport, logging and I/O outside presentation code: "+pkg)
		}
		if alias == "." {
			report(spec, "use qualified imports in presentation code")
		}
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if web && !view && strings.HasPrefix(fn.Name.Name, "build") {
			report(fn, "keep view builders in a view file and data loading in the handler")
		}
		if !renderer && fn.Recv != nil && receiverName(fn.Recv.List[0].Type) == "Renderer" {
			report(fn, "keep Renderer methods in ui/renderer.go")
		}
	}
	for n := range ast.Preorder(file) {
		if call, ok := n.(*ast.CallExpr); ok && web && publicResponse(call, imports) {
			for _, arg := range call.Args {
				for sub := range ast.Preorder(arg) {
					if s, ok := sub.(*ast.SelectorExpr); ok && s.Sel.Name == "Error" {
						report(s, "map errors to public messages before responding")
					}
				}
			}
		}
		if !view && !renderer {
			continue
		}
		switch x := n.(type) {
		case *ast.Ident:
			if view && x.Name == "Handler" {
				report(x, "view builders cannot depend on handlers")
			}
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if !ok {
				break
			}
			pkg := imports[id.Name]
			member := x.Sel.Name
			switch {
			case strings.HasSuffix(pkg, "/app") && (strings.HasSuffix(member, "Service") || member == "Application" || member == "Store" || member == "NewApplication"):
				report(x, "pass application results to view builders instead of "+member)
			case pkg == "local-tools/internal/ui":
				switch member {
				case "Count", "Plural", "Size", "Time", "WithQuery":
				default:
					report(x, "keep rendering and HTTP helpers in handlers: "+member)
				}
			case pkg == "time" && member == "Now":
				report(x, "pass the timestamp as data")
			}
		}
	}
	return issues
}

func publicResponse(call *ast.CallExpr, imports map[string]string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	switch imports[id.Name] + "." + sel.Sel.Name {
	case "net/http.Error", "local-tools/internal/ui.Fail", "local-tools/internal/ui.Notify", "local-tools/internal/ui.AskToConfirm":
		return true
	}
	return false
}

func receiverName(expr ast.Expr) string {
	if ptr, ok := expr.(*ast.StarExpr); ok {
		expr = ptr.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func TestPresentationGuardExamples(t *testing.T) {
	for _, tc := range []struct{ file, source string }{
		{"s3/in/web/browse_view.go", `import policy "local-tools/internal/s3/app"
 func buildListing(l policy.Listing, p *policy.ProtectionService) {}`},
		{"docker/in/web/lists_view.go", `func (h *Handler) loadImages() {}`},
		{"docker/in/web/colima_view.go", `import "local-tools/internal/ui"
 func buildMachine(){ ui.Notify() }`},
		{"ui/renderer.go", `import "net/http"
 func render(w http.ResponseWriter) {}`},
		{"ui/response.go", `func (r *Renderer) Fail() {}`},
		{"s3/in/web/errors.go", `import webui "local-tools/internal/ui"
 func fail(err error) {webui.Fail(w,r,502,err.Error())}`},
	} {
		if len(presentationIssues(t, tc.file, "package example\n"+tc.source)) == 0 {
			t.Errorf("accepted %s", tc.source)
		}
	}
}
