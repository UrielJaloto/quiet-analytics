package dashboard

import (
	"bytes"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRender_TemplateError_500(t *testing.T) {
	var output bytes.Buffer
	source := fstest.MapFS{
		"templates/layout.html": {Data: []byte(`{{define "head"}}{{end}}`)},
		"templates/broken.html": {Data: []byte(`{{.Data.Missing}}`)},
	}
	pages, err := parsePages(source, slog.New(slog.NewTextHandler(&output, nil)))
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()

	pages.render(response, httptest.NewRequest("GET", "/", nil), page{name: "broken.html", status: http.StatusOK, data: 42})

	if response.Code != http.StatusInternalServerError || !strings.Contains(output.String(), "render page") {
		t.Errorf("status = %d, log %q; want 500 and the error logged", response.Code, output.String())
	}
}

func TestParsePages_BrokenSources(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"list templates": {},
		"parse broken.html": {
			"templates/layout.html": {Data: []byte(``)},
			"templates/broken.html": {Data: []byte(`{{if}}`)},
		},
	}
	for want, source := range cases {
		if _, err := parsePages(source, discardLog()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parsePages = %v, want %q", err, want)
		}
	}
}

func TestMustParsePages_Panics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("mustParsePages should panic on broken templates")
		}
	}()

	mustParsePages(fstest.MapFS{}, discardLog())
}

func TestTemplates_NoScript(t *testing.T) {
	files, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("templates = %v, %v", files, err)
	}
	for _, file := range files {
		content, _ := fs.ReadFile(templateFiles, file)
		if strings.Contains(strings.ToLower(string(content)), "<script") {
			t.Errorf("%s contains a script tag", file)
		}
	}
}

func TestStatic_CSS(t *testing.T) {
	response := getPage(newTestHandler(signedInDependencies()), "/static/app.css", false)

	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/css; charset=utf-8" || response.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Errorf("GET /static/app.css = %d %v", response.Code, response.Header())
	}
}
