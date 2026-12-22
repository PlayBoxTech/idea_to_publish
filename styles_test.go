package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"ideatopress/internal/store"
)

func TestClassFor(t *testing.T) {
	taken := map[string]bool{"dragon-speech": true}
	for _, c := range []struct{ name, want string }{
		{"Dragon speech", "dragon-speech-2"},
		{"  Ålien!! ", "lien"},
		{"???", "style"},
		{"Dragon speech", "dragon-speech-3"},
	} {
		if got := classFor(c.name, taken); got != c.want {
			t.Errorf("classFor(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTextStylesApp(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.CreateBookAt(filepath.Join(dir, "F"+FileExt), "F", ""); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()

	bad := filepath.Join(dir, "notes.ttf")
	os.WriteFile(bad, []byte("hello"), 0o644)
	if _, err := a.AddFontFile(bad); err == nil {
		t.Error("a file that is not a font should be refused")
	}
	good := filepath.Join(dir, "Draco.otf")
	os.WriteFile(good, []byte("OTTO and the rest"), 0o644)
	f, err := a.AddFontFile(good)
	if err != nil {
		t.Fatal(err)
	}

	saved, err := a.SetTextStyles([]store.TextStyle{{Name: " Dragon speech ", FontID: f.ID}, {Name: "Alien"}})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Styles[0].Class != "dragon-speech" || saved.Styles[0].Name != "Dragon speech" || saved.Styles[1].Class != "alien" {
		t.Errorf("saved = %+v", saved.Styles)
	}
	if _, err := a.SetTextStyles([]store.TextStyle{{Name: "A"}, {Name: "a"}}); err == nil {
		t.Error("two styles with the same name should be refused")
	}
	if _, err := a.SetTextStyles([]store.TextStyle{{Name: " "}}); err == nil {
		t.Error("a style with no name should be refused")
	}

	rec := httptest.NewRecorder()
	imageHandler{a}.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fonts/"+strconv.FormatInt(f.ID, 10), nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "font/otf" || rec.Body.String() != "OTTO and the rest" {
		t.Errorf("font served: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	rec = httptest.NewRecorder()
	imageHandler{a}.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fonts/999", nil))
	if rec.Code != 404 {
		t.Errorf("missing font: %d", rec.Code)
	}
}
