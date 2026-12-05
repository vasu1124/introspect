// Package assets renders the HTML pages and serves static files (CSS/JS).
//
// Templates live in tmpl/ on disk. Every page file defines blocks ("title",
// "content", "scripts", ...) and ends with {{template "layout.html" .}}, so a
// page is always parsed together with tmpl/layout.html.
//
// Parsed templates are cached. In development mode (Reload = true) they are
// re-read on every request, so you can edit HTML without restarting.
package assets

import (
	"bytes"
	"html/template"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/vasu1124/introspect/pkg/version"
)

var (
	// TemplateDir is the directory containing HTML templates.
	TemplateDir = "tmpl"
	// StaticDir is the directory served under /css/ (CSS and JS files).
	StaticDir = "css"
	// Reload re-parses templates on every request (set in --development mode).
	Reload = false

	cacheMu sync.Mutex
	cache   = map[string]*template.Template{}
)

// CommonData contains data shared by all templates (used by layout.html).
type CommonData struct {
	Version string
	Flag    bool
}

// Common returns the data every page needs for the shared layout.
func Common() CommonData {
	return CommonData{Version: version.Version, Flag: version.Flag}
}

// StaticHandler serves files from StaticDir under the /css/ URL prefix.
// http.FileServer takes care of content types, caching headers and
// rejecting paths like /css/../secret.
func StaticHandler() http.Handler {
	return http.StripPrefix("/css/", http.FileServer(http.Dir(StaticDir)))
}

// FaviconHandler serves tmpl/favicon.ico.
func FaviconHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(TemplateDir, "favicon.ico"))
}

// lookup returns the parsed template for a page, parsing it on first use.
func lookup(pageName string) (*template.Template, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if t, ok := cache[pageName]; ok && !Reload {
		return t, nil
	}

	// layout.html is parsed first so the page can override its blocks.
	t, err := template.ParseFiles(
		filepath.Join(TemplateDir, "layout.html"),
		filepath.Join(TemplateDir, pageName),
	)
	if err != nil {
		return nil, err
	}
	cache[pageName] = t
	return t, nil
}

// ExecuteTemplate renders a page into w.
//
// The page is rendered into a buffer first: if anything goes wrong, the
// browser gets a clean 500 error instead of half a page.
func ExecuteTemplate(w http.ResponseWriter, pageName string, data any) error {
	t, err := lookup(pageName)
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return err
	}

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, pageName, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return err
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = buf.WriteTo(w)
	return err
}
