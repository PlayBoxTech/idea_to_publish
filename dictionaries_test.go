package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ideatopress/internal/dictionary"
	"ideatopress/internal/settings"
)

func TestDictionaries(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	in := a.InstalledDictionaries()
	if len(in) != 1 || in[0].Code != "en_US" || !in[0].BuiltIn {
		t.Fatalf("at first: %+v", in)
	}
	if err := a.DownloadDictionary("fr"); err == nil {
		t.Error("downloaded with no list")
	}

	// A list and its files, on a test server.
	const aff, dic = "SET UTF-8\n", "1\nchat\n"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.UserAgent(); ua != "IdeaToPress/"+Version {
			t.Errorf("User-Agent %q", ua)
		}
		w.Write([]byte(map[string]string{"/a": aff, "/d": dic}[r.URL.Path]))
	}))
	defer srv.Close()
	a.dicts.store.Client = srv.Client()
	file := func(path, body string) dictionary.File {
		h := sha256.Sum256([]byte(body))
		return dictionary.File{URL: srv.URL + path, SHA256: hex.EncodeToString(h[:]), Size: int64(len(body))}
	}
	b, _ := json.Marshal(dictionary.List{Format: 1, Languages: []dictionary.Language{
		{Code: "fr", Name: "French", Engine: 1, Licence: "MPL 2.0", Aff: file("/a", aff), Dic: file("/d", dic)}}})
	listFile := filepath.Join(dir, "list.json")
	os.WriteFile(listFile, b, 0o644)
	t.Setenv(listFileEnv, listFile)

	av, err := a.AvailableDictionaries()
	if err != nil || len(av) != 1 || av[0].Installed || av[0].Size != 17 {
		t.Fatalf("available: %+v %v", av, err)
	}
	if err := a.DownloadDictionary("fr"); err != nil {
		t.Fatal(err)
	}
	if in = a.InstalledDictionaries(); len(in) != 2 || in[1].Name != "French" {
		t.Errorf("after the download: %+v", in)
	}
	if av, _ = a.AvailableDictionaries(); !av[0].Installed || av[0].Update {
		t.Errorf("available after the download: %+v", av)
	}

	// The page gets its files, and nothing else.
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		imageHandler{a}.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code, w.Body.String()
	}
	if code, body := get("/dictionaries/fr/index.dic"); code != 200 || body != dic {
		t.Errorf("index.dic: %d %q", code, body)
	}
	for _, bad := range []string{"/dictionaries/fr/info.json", "/dictionaries/fr/../../settings.json",
		"/dictionaries/es/index.dic", "/dictionaries/fr", "/dictionaries/"} {
		if code, _ := get(bad); code != 404 {
			t.Errorf("%s: %d", bad, code)
		}
	}

	if err := a.RemoveDictionary("fr"); err != nil || len(a.InstalledDictionaries()) != 1 {
		t.Errorf("remove: %v", err)
	}
}

// A book can have its own language; the App Options' is used otherwise.
func TestSpellingLanguage(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.CreateBookAt(filepath.Join(dir, "b"+FileExt), "Mother", "Me"); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	lang := func() string { return a.optString(settings.SpellingLanguage) }
	if lang() != "en_US" {
		t.Errorf("default %q", lang())
	}
	if err := a.SetAppOptions(map[string]any{"spelling.language": "en_GB"}); err != nil || lang() != "en_GB" {
		t.Errorf("App Options: %q %v", lang(), err)
	}
	if err := a.SetBookOptions(map[string]any{"spelling.language": "fr"}); err != nil || lang() != "fr" {
		t.Errorf("Book Options: %q %v", lang(), err)
	}
	if got := a.defaultEpubSettings().Language; got != "fr-FR" {
		t.Errorf("ePub language %q", got)
	}
	if err := a.SetAppOptions(map[string]any{"spelling.language": "../x"}); err == nil {
		t.Error("a bad language was accepted")
	}
}

// The language set for a book is kept in the book: it is still there the
// next time, also with other App Options (another computer).
func TestBookKeepsLanguage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "b"+FileExt)
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.CreateBookAt(path, "Mutter", "Ich"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetBookOptions(map[string]any{"spelling.language": "de"}); err != nil {
		t.Fatal(err)
	}
	if err := a.CloseBook(); err != nil {
		t.Fatal(err)
	}
	b := NewApp(filepath.Join(dir, "recent2.json"), filepath.Join(dir, "settings2.json"))
	if err := b.SetAppOptions(map[string]any{"spelling.language": "en_GB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.OpenBookAt(path); err != nil {
		t.Fatal(err)
	}
	defer b.CloseBook()
	if got := b.optString(settings.SpellingLanguage); got != "de" {
		t.Errorf("reopened book is checked in %q", got)
	}
}
