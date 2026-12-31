package ui

import (
	"html/template"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rs/zerolog"
)

func TestRenderPageAndFragment(t *testing.T) {
	section := Section{Name: "Example", Path: "/example/", Icon: "boxes"}
	files := fstest.MapFS{"example.html": {Data: []byte(`{{define "title"}}Example{{end}}{{define "content"}}<p>{{.Name}}</p>{{end}}`)}}
	renderer, err := NewShell(zerolog.Nop(), section).Renderer(section, files, "example.html")
	if err != nil {
		t.Fatal(err)
	}
	model := struct{ Name string }{"<script>"}
	const want = "<p>&lt;script&gt;</p>"
	fragment, err := renderer.Render("content", model)
	if err != nil || string(fragment) != want {
		t.Fatalf("fragment %q, error %v", fragment, err)
	}
	page, err := renderer.Page(model)
	if err != nil || !strings.HasPrefix(string(page), "<!doctype html>") || !strings.Contains(string(page), want) || !strings.Contains(string(page), `aria-current="page"`) {
		t.Fatalf("page %q, error %v", page, err)
	}
}

func TestRenderDiscardsPartialHTML(t *testing.T) {
	renderer := Renderer{tmpl: template.Must(template.New("row").Parse("partial {{.Missing}}"))}
	html, err := renderer.Render("row", struct{}{})
	if err == nil || !strings.Contains(err.Error(), "row") || html != nil {
		t.Fatalf("got %q, %v", html, err)
	}
}
