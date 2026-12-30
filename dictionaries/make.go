//go:build ignore

// Makes dictionaries.json, the list of spelling dictionaries the app reads
// from https://ideatopress.app/dictionaries.json. Run it in the project
// folder, then put the file on the website:
//
//	go run dictionaries/make.go
//
// It downloads every file in the list to work out its size and SHA-256, so
// the list always matches what authors will get. To add a language: add a
// line to languages, after testing it (see README.md beside this file).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"ideatopress/internal/dictionary"
)

// The dictionaries come from github.com/wooorm/dictionaries, always this
// exact version of it, so a file can't change under its SHA-256.
const (
	commit = "8cfea406b505e4d7df52d5a19bce525df98c54ab"
	files  = "https://raw.githubusercontent.com/wooorm/dictionaries/" + commit + "/dictionaries/"
	pages  = "https://github.com/wooorm/dictionaries/blob/" + commit + "/dictionaries/"
	out    = "dictionaries/dictionaries.json"
)

// In the order the window shows them. Engine: see internal/dictionary.
var languages = []struct {
	folder string // in that repository
	dictionary.Language
}{
	{"nl", dictionary.Language{Code: "nl", Name: "Dutch", Engine: 2, Licence: "BSD or CC BY 3.0"}},
	{"en-AU", dictionary.Language{Code: "en_AU", Name: "English (Australia)", Engine: 1, Licence: "MIT and BSD"}},
	{"en-CA", dictionary.Language{Code: "en_CA", Name: "English (Canada)", Engine: 1, Licence: "MIT and BSD"}},
	{"en-GB", dictionary.Language{Code: "en_GB", Name: "English (UK)", Engine: 1, Licence: "MIT and BSD"}},
	// There is no separate Quebec dictionary; this one knows most of its words.
	{"fr", dictionary.Language{Code: "fr_CA", Name: "French (Canada)", Engine: 1, Licence: "MPL 2.0"}},
	{"fr", dictionary.Language{Code: "fr", Name: "French (France)", Engine: 1, Licence: "MPL 2.0"}},
	{"de", dictionary.Language{Code: "de", Name: "German (Germany)", Engine: 2, Licence: "GPL 2 or 3"}},
	{"de-AT", dictionary.Language{Code: "de_AT", Name: "German (Austria)", Engine: 2, Licence: "GPL 2 or 3"}},
	{"it", dictionary.Language{Code: "it", Name: "Italian", Engine: 2, Licence: "GPL 3"}},
	{"pt", dictionary.Language{Code: "pt_BR", Name: "Portuguese (Brazil)", Engine: 2, Licence: "LGPL 3 or MPL 2.0"}},
	{"pt-PT", dictionary.Language{Code: "pt_PT", Name: "Portuguese (Portugal)", Engine: 2, Licence: "GPL 2, LGPL 2.1 or MPL 1.1"}},
	{"es", dictionary.Language{Code: "es", Name: "Spanish (Spain)", Engine: 1, Licence: "GPL 3, LGPL 3 or MPL 1.1"}},
	{"es-MX", dictionary.Language{Code: "es_MX", Name: "Spanish (Mexico)", Engine: 1, Licence: "GPL 3, LGPL 3 or MPL 1.1"}},
}

func fetch(url string) (dictionary.File, error) {
	c := http.Client{Timeout: time.Minute}
	r, err := c.Get(url)
	if err != nil {
		return dictionary.File{}, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return dictionary.File{}, fmt.Errorf("%s: %s", url, r.Status)
	}
	h := sha256.New()
	n, err := io.Copy(h, r.Body)
	return dictionary.File{URL: url, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n}, err
}

func run() error {
	list := dictionary.List{Format: dictionary.Format}
	for _, x := range languages {
		l := x.Language
		var err error
		if l.Aff, err = fetch(files + x.folder + "/index.aff"); err != nil {
			return err
		}
		if l.Dic, err = fetch(files + x.folder + "/index.dic"); err != nil {
			return err
		}
		l.LicenceURL = pages + x.folder + "/license"
		if err := l.Check(); err != nil {
			return err
		}
		list.Languages = append(list.Languages, l)
		fmt.Printf("%-6s %-22s %d KB\n", l.Code, l.Name, l.Size()/1000)
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(b, '\n'), 0o644)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Made", out)
}
