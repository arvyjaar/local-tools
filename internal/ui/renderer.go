package ui

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
)

// Renderer renders the pages and fragments of one section.
type Renderer struct {
	sections []navItem
	tmpl     *template.Template
}

// Renderer combines the layout with a section's own templates, the files matching pattern in files.
// They define the blocks of templates/layout.html: "title" and "content", and optionally "head",
// "sidebar", "sidebar-actions" and "extra". All of them get the section's data.
func (s *Shell) Renderer(section Section, files fs.FS, pattern string) (*Renderer, error) {
	tmpl, err := template.New("").ParseFS(assets, "templates/layout.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}

	if tmpl, err = tmpl.ParseFS(files, pattern); err != nil {
		return nil, fmt.Errorf("parse templates of %s: %w", section.Name, err)
	}

	r := &Renderer{tmpl: tmpl}
	for _, item := range s.sections {
		r.sections = append(r.sections, navItem{Section: item, Current: item.Path == section.Path})
	}
	return r, nil
}

type page struct {
	Sections []navItem
	Data     any // the section's data
}

type navItem struct {
	Section
	Current bool
}

// Page renders a section view inside the shared layout.
func (r *Renderer) Page(data any) ([]byte, error) {
	return r.Render("layout", page{Sections: r.sections, Data: data})
}

// Render returns the complete HTML of a named template. Failed renders discard partial output.
func (r *Renderer) Render(name string, data any) ([]byte, error) {
	var html bytes.Buffer
	if err := r.tmpl.ExecuteTemplate(&html, name, data); err != nil {
		return nil, fmt.Errorf("render template %q: %w", name, err)
	}
	return html.Bytes(), nil
}

// WithBlock binds a layout slot to a named template before serving requests.
func (r *Renderer) WithBlock(slot, name string) (*Renderer, error) {
	t, err := r.tmpl.Clone()
	if err != nil {
		return nil, err
	}
	source := t.Lookup(name)
	if source == nil {
		return nil, fmt.Errorf("unknown template %q", name)
	}
	if _, err = t.AddParseTree(slot, source.Tree.Copy()); err != nil {
		return nil, err
	}
	return &Renderer{sections: r.sections, tmpl: t}, nil
}
