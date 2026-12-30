package main

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"

	"ideatopress/internal/dictionary"
)

// Tools > Dictionaries: spelling dictionaries for other languages,
// downloaded when the author asks (internal/dictionary). They are kept in
// the "dictionaries" folder beside settings.json, for every book.

// listFileEnv names a file to read the list from instead of the website,
// for trying a new list before it is put there. The dictionaries in it are
// still downloaded and checked as usual.
const listFileEnv = "ITP_DICTIONARY_LIST"

// dictionaries is the App's side of them.
type dictionaries struct {
	store dictionary.Store
	mu    sync.Mutex // one download at a time
	list  *dictionary.List
}

// Dictionary is a language in the Dictionaries window.
type Dictionary struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Licence    string `json:"licence"`
	LicenceURL string `json:"licenceUrl"`
	Note       string `json:"note"`
	BuiltIn    bool   `json:"builtIn"`
	Installed  bool   `json:"installed"`
	Update     bool   `json:"update"` // the list has another version than the installed one
}

func builtInDictionary() Dictionary {
	return Dictionary{Code: dictionary.BuiltIn, Name: "English (US)", Licence: "MIT and BSD", BuiltIn: true, Installed: true}
}

// InstalledDictionaries returns the languages that can be used now: US
// English, then the downloaded ones. It never goes online.
func (a *App) InstalledDictionaries() []Dictionary {
	out := []Dictionary{builtInDictionary()}
	for _, i := range a.dicts.store.Installed() {
		out = append(out, Dictionary{Code: i.Code, Name: i.Name, Size: i.Size, Licence: i.Licence,
			LicenceURL: i.LicenceURL, Installed: true})
	}
	return out
}

func (a *App) dictContext() context.Context {
	if a.ctx != nil {
		return a.ctx // cancelled when the app quits
	}
	return context.Background()
}

// AvailableDictionaries gets the list from the website and returns every
// language in it, saying which are installed.
func (a *App) AvailableDictionaries() ([]Dictionary, error) {
	var list *dictionary.List
	var err error
	if file := os.Getenv(listFileEnv); file != "" {
		var b []byte
		if b, err = os.ReadFile(file); err == nil {
			list, err = dictionary.ParseList(b)
		}
	} else {
		list, err = a.dicts.store.FetchList(a.dictContext(), dictionary.ListURL)
	}
	if err != nil {
		return nil, err
	}
	a.dicts.mu.Lock()
	a.dicts.list = list
	a.dicts.mu.Unlock()
	out := []Dictionary{}
	for _, l := range list.Languages {
		i, ok := a.dicts.store.Get(l.Code)
		out = append(out, Dictionary{Code: l.Code, Name: l.Name, Size: l.Size(), Licence: l.Licence,
			LicenceURL: l.LicenceURL, Note: l.Note, Installed: ok, Update: ok && !i.Same(l)})
	}
	return out, nil
}

// DownloadDictionary downloads and installs a language from the list last
// fetched by AvailableDictionaries.
func (a *App) DownloadDictionary(code string) error {
	a.dicts.mu.Lock()
	defer a.dicts.mu.Unlock()
	l, ok := a.dicts.list.Find(code)
	if !ok {
		return dictionary.ErrNotInList
	}
	return a.dicts.store.Install(a.dictContext(), l)
}

// RemoveDictionary deletes a downloaded language.
func (a *App) RemoveDictionary(code string) error {
	a.dicts.mu.Lock()
	defer a.dicts.mu.Unlock()
	return a.dicts.store.Remove(code)
}

// serveDictionary serves an installed dictionary's files to the page's
// spell checker at /dictionaries/<code>/index.aff and index.dic.
func (h imageHandler) serveDictionary(w http.ResponseWriter, r *http.Request, rest string) {
	code, name, _ := strings.Cut(rest, "/")
	path := h.app.dicts.store.Path(code, name)
	if path == "" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store") // it may be updated or removed
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}
