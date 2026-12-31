package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImports keeps the modules apart. A section is a folder with an "app" folder in it; its layers
// are app (rules), in (input adapters) and out (output adapters).
func TestImports(t *testing.T) {
	appDirs, _ := filepath.Glob("*/app")
	if len(appDirs) == 0 {
		t.Fatal("no sections found")
	}

	sections := map[string]bool{}
	for _, dir := range appDirs {
		sections[filepath.Dir(dir)] = true
	}

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			reason := forbidden(sections, filepath.ToSlash(filepath.Dir(path)), imported)
			if reason == reasonAdapters && strings.HasSuffix(path, "_test.go") {
				continue // a test may wire up its section, as main does
			}

			if reason != "" {
				t.Errorf("%s imports %s: %s", path, imported, reason)
			}
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

const reasonAdapters = "input and output adapters must not depend on each other"

func forbidden(sections map[string]bool, dir, imported string) string {
	section, layer := split(dir)

	if sections[section] && layer == "app" {
		switch imported {
		case "net/http", "html/template", "text/template":
			return "rules must not depend on HTTP or template rendering"
		}
	}

	imported, internal := strings.CutPrefix(imported, "local-tools/internal/")
	if !internal {
		return ""
	}

	otherSection, otherLayer := split(imported)

	switch {
	case !sections[section] && sections[otherSection]:
		return "shared code must not depend on a section"
	case !sections[section]:
		return ""
	case sections[otherSection] && otherSection != section:
		return "sections must not depend on each other"
	case layer == "app" && (otherLayer == "in" || !sections[otherSection]):
		return "rules must not depend on input adapters or the UI"
	case layer == "in" && otherLayer == "out", layer == "out" && otherLayer == "in":
		return reasonAdapters
	}

	return ""
}

// split returns the first two parts of a path below internal/: "s3/in/web" gives "s3", "in".
func split(path string) (section, layer string) {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) > 1 {
		layer = parts[1]
	}

	return parts[0], layer
}

func TestForbiddenImports(t *testing.T) {
	sections := map[string]bool{"s3": true, "docker": true}

	for _, tc := range []struct {
		dir, imported string
		want          bool
	}{
		{"s3/app", "net/http", true},
		{"docker/app", "html/template", true},
		{"s3/app", "text/template", true},
		{"s3/app", "local-tools/internal/s3/in/web", true},
		{"s3/app", "local-tools/internal/ui", true},
		{"s3/app", "local-tools/internal/s3/out/minio", false}, // for sections without a Store-like interface
		{"s3/in/web", "local-tools/internal/s3/out/minio", true},
		{"s3/in/web", "local-tools/internal/docker/app", true},
		{"s3/in/web", "local-tools/internal/s3/app", false},
		{"s3/in/web", "local-tools/internal/ui", false},
		{"s3/out/minio", "local-tools/internal/s3/in/web", true},
		{"ui", "local-tools/internal/s3/app", true},
		{"ui", "net/http", false},
	} {
		if got := forbidden(sections, tc.dir, tc.imported) != ""; got != tc.want {
			t.Errorf("%s importing %s: forbidden = %v, want %v", tc.dir, tc.imported, got, tc.want)
		}
	}
}
