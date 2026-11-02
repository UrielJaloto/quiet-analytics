package dashboard

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"

	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

const (
	layoutFile      = "templates/layout.html"
	templatesFolder = "templates"
	errorPage       = "error.html"
	internalError   = "something went wrong"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static/app.css
var stylesheet []byte

type pageData struct {
	Viewer *auth.Viewer
	CSRF   string
	Data   any
	Flash  string
	Error  string
}

type renderer struct {
	pages map[string]*template.Template
	log   *slog.Logger
}

func parsePages(source fs.FS, log *slog.Logger) (*renderer, error) {
	entries, err := fs.ReadDir(source, templatesFolder)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	pages := make(map[string]*template.Template, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		page, err := template.New(name).ParseFS(source, layoutFile, path.Join(templatesFolder, name))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		pages[name] = page
	}
	return &renderer{pages: pages, log: log}, nil
}

func mustParsePages(source fs.FS, log *slog.Logger) *renderer {
	pages, err := parsePages(source, log)
	if err != nil {
		panic(err)
	}
	return pages
}

func (d *renderer) render(writer http.ResponseWriter, request *http.Request, status int, page string, data any) {
	d.renderView(writer, request, status, page, pageData{Data: data})
}

func (d *renderer) renderFlash(writer http.ResponseWriter, request *http.Request, status int, page string, data any, flash string) {
	d.renderView(writer, request, status, page, pageData{Data: data, Flash: flash})
}

func (d *renderer) renderMessage(writer http.ResponseWriter, request *http.Request, status int, page string, data any, message string) {
	d.renderView(writer, request, status, page, pageData{Data: data, Error: message})
}

func (d *renderer) renderView(writer http.ResponseWriter, request *http.Request, status int, page string, view pageData) {
	if viewer, signedIn := viewerFrom(request.Context()); signedIn {
		view.Viewer = &viewer
		view.CSRF = viewer.CSRF
	}
	var body bytes.Buffer
	if err := d.pages[page].ExecuteTemplate(&body, page, view); err != nil {
		d.log.Error("render page", slog.String("page", page), slog.String("error", err.Error()))
		http.Error(writer, internalError, http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(status)
	writer.Write(body.Bytes())
}

func serveStylesheet(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/css; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=86400")
	writer.Write(stylesheet)
}
