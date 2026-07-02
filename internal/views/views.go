// Package views renders server-side HTML templates. Each page is parsed
// together with its layout and all shared partials; partials double as HTMX
// fragments and can be rendered standalone.
package views

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"contractorLeadGen/internal/models"
)

//go:embed templates
var templatesFS embed.FS

// Page is the top-level data passed to every full-page render.
type Page struct {
	Title      string
	Active     string // sidebar highlight: dashboard | leads | settings
	Contractor *models.Contractor
	CSRF       string
	Data       any
}

// pageLayouts maps page names to non-default layouts.
var pageLayouts = map[string]string{
	"login":      "auth",
	"register":   "auth",
	"quote":      "public",
	"quote_done": "public",
	"error":      "public",
}

type Views struct {
	pages    map[string]*template.Template
	partials *template.Template
	log      *slog.Logger
}

func New(log *slog.Logger) (*Views, error) {
	if log == nil {
		log = slog.Default()
	}
	funcs := Funcs()

	partialPaths, err := fs.Glob(templatesFS, "templates/partials/*.html")
	if err != nil {
		return nil, err
	}
	pagePaths, err := fs.Glob(templatesFS, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}

	v := &Views{pages: make(map[string]*template.Template), log: log}
	for _, p := range pagePaths {
		name := strings.TrimSuffix(path.Base(p), ".html")
		layout := "base"
		if l, ok := pageLayouts[name]; ok {
			layout = l
		}
		files := append([]string{"templates/layouts/" + layout + ".html"}, partialPaths...)
		files = append(files, p)

		t, err := template.New(name).Funcs(funcs).ParseFS(templatesFS, files...)
		if err != nil {
			return nil, fmt.Errorf("parse page %s: %w", name, err)
		}
		v.pages[name] = t
	}

	pt, err := template.New("partials").Funcs(funcs).ParseFS(templatesFS, partialPaths...)
	if err != nil {
		return nil, fmt.Errorf("parse partials: %w", err)
	}
	v.partials = pt
	return v, nil
}

// Render writes a full page (layout + content) to the response.
func (v *Views) Render(w http.ResponseWriter, status int, page string, data *Page) {
	t, ok := v.pages[page]
	if !ok {
		v.log.Error("unknown page template", "page", page)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	v.execute(w, status, t, "layout", data)
}

// RenderPartial writes a named partial (HTMX fragment) to the response.
func (v *Views) RenderPartial(w http.ResponseWriter, status int, name string, data any) {
	v.execute(w, status, v.partials, name, data)
}

func (v *Views) execute(w http.ResponseWriter, status int, t *template.Template, name string, data any) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		v.log.Error("template execution failed", "template", name, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}
