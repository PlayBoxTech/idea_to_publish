package main

import (
	"net/http"
	"strconv"
	"strings"

	"ideatopress/internal/store"
)

// imageHandler serves the open book's pictures (and fonts, see serveFont, and dictionaries, see serveDictionary) to the page at
// /images/<name>, the same path scene Markdown uses (![](images/name.png)),
// so the editor can show them. Anything else is not found.
type imageHandler struct{ app *App }

func (h imageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if id, ok := strings.CutPrefix(r.URL.Path, "/fonts/"); ok {
		h.serveFont(w, r, id)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/dictionaries/"); ok {
		h.serveDictionary(w, r, rest)
		return
	}
	name, ok := strings.CutPrefix(r.URL.Path, "/"+store.ImagePrefix)
	if !ok || name == "" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	h.app.mu.Lock()
	var im *store.Image
	var err error = store.ErrNotFound
	if h.app.book != nil {
		im, err = h.app.book.GetImage(name)
	}
	h.app.mu.Unlock()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", im.Mime)
	// Two books can hold different pictures under the same name.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.Contains(im.Mime, "svg") {
		// An SVG shown with <img> runs no scripts, but opened on its own it could.
		w.Header().Set("Content-Security-Policy", "script-src 'none'")
	}
	w.Write(im.Data)
}

// serveFont serves the open book's font id at /fonts/<id>, for the text
// styles (Book Options → Fonts).
func (h imageHandler) serveFont(w http.ResponseWriter, r *http.Request, id string) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	h.app.mu.Lock()
	var f *store.Font
	err = store.ErrNotFound
	if h.app.book != nil {
		f, err = h.app.book.GetFont(n)
	}
	h.app.mu.Unlock()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", f.Mime)
	// Two books can hold different fonts under the same id.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(f.Data)
}
