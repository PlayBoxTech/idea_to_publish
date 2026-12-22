package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"ideatopress/internal/store"
)

func TestImageHandler(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	h := imageHandler{a}
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := get("/images/a.png"); rec.Code != http.StatusNotFound {
		t.Fatalf("no book open: code %d, want 404", rec.Code)
	}

	if _, err := a.CreateBookAt(filepath.Join(dir, "Pics"+FileExt), "Pics", ""); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	tree := []*store.NewNode{{Kind: store.KindChapter, Title: "One", Children: []*store.NewNode{
		{Kind: store.KindScene, Body: "![](images/my%20lamp.png)"},
	}}}
	imgs := []store.Image{
		{Name: "a.png", Mime: "image/png", Data: []byte{1, 2, 3}},
		{Name: "my lamp.png", Mime: "image/png", Data: []byte{4}},
	}
	if err := a.book.AddTree(0, tree, imgs); err != nil {
		t.Fatal(err)
	}

	rec := get("/images/a.png")
	if rec.Code != 200 || rec.Body.String() != "\x01\x02\x03" || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("a.png: code %d, type %q, body %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if rec := get("/images/my%20lamp.png"); rec.Code != 200 || rec.Body.String() != "\x04" {
		t.Fatalf("name with a space: code %d", rec.Code)
	}
	for _, p := range []string{"/images/missing.png", "/images/", "/other/a.png", "/a.png"} {
		if rec := get(p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: code %d, want 404", p, rec.Code)
		}
	}
}
