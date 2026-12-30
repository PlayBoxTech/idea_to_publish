package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/backup"
	"ideatopress/internal/epub"
	"ideatopress/internal/settings"
	"ideatopress/internal/store"
)

// Publish menu: Export ePub. The export's settings belong to the book and
// are kept in its meta table (store.EpubSettingsKey) as JSON.

// EpubSettings are the choices in the Export ePub window. The pages before
// and after the story come from the Front Matter and Back Matter folders.
type EpubSettings struct {
	Language  string `json:"language"` // BCP 47, e.g. en-US
	Publisher string `json:"publisher"`
	ISBN      string `json:"isbn"`
	Cover     string `json:"cover"`     // a picture in the book, "" = none
	Contents  bool   `json:"contents"`  // a contents page, after the front matter
	Footnotes string `json:"footnotes"` // "chapter" or "book"
}

// EpubInfo is what the Export ePub window shows.
type EpubInfo struct {
	Settings   EpubSettings `json:"settings"`
	Title      string       `json:"title"`
	Author     string       `json:"author"`
	Chapters   int          `json:"chapters"`
	Footnotes  int          `json:"footnotes"`  // how many the text has; with none, there is nothing to choose
	FrontPages []string     `json:"frontPages"` // the titles of the pages that will be exported
	BackPages  []string     `json:"backPages"`
}

// ExportResult says where the ePub went and anything the author should know.
type ExportResult struct {
	Path  string   `json:"path"`
	Notes []string `json:"notes"`
}

func (a *App) defaultEpubSettings() EpubSettings {
	lang := strings.ReplaceAll(a.optString(settings.SpellingLanguage), "_", "-")
	switch lang { // the window's list has these with their country
	case "":
		lang = "en-US"
	case "de", "es", "fr", "it", "nl":
		lang += "-" + strings.ToUpper(lang)
	}
	return EpubSettings{Language: lang, Contents: true, Footnotes: epub.NotesChapter}
}

// epubSettings reads the book's settings over the defaults; a.mu held.
func (a *App) epubSettings() (EpubSettings, error) {
	s := a.defaultEpubSettings()
	raw, err := a.book.MetaValue(store.EpubSettingsKey)
	if err != nil || raw == "" {
		return s, err
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return a.defaultEpubSettings(), nil // a damaged value: start again
	}
	if s.Footnotes != epub.NotesBook {
		s.Footnotes = epub.NotesChapter
	}
	return s, nil
}

func defaultCopyright(author string, year int) string {
	if strings.TrimSpace(author) == "" {
		return fmt.Sprintf("Copyright © %d\n\nAll rights reserved.", year)
	}
	return fmt.Sprintf("Copyright © %d %s\n\nAll rights reserved.", year, author)
}

// EpubSettings returns the open book's export settings.
func (a *App) EpubSettings() (*EpubInfo, error) {
	var info *EpubInfo
	err := a.with(func(b *store.Book) error {
		s, err := a.epubSettings()
		if err != nil {
			return err
		}
		m, err := b.Meta()
		if err != nil {
			return err
		}
		tree, err := b.Tree()
		if err != nil {
			return err
		}
		bodies, err := b.SceneBodies()
		if err != nil {
			return err
		}
		notes := 0
		for _, body := range bodies {
			notes += epub.CountFootnotes(body)
		}
		info = &EpubInfo{Footnotes: notes, Settings: s, Title: m.Title, Author: m.Author, Chapters: countChapters(tree),
			FrontPages: []string{}, BackPages: []string{}}
		for _, n := range tree {
			for _, p := range exportedPages(n, bodies) {
				if n.Kind == store.KindFront {
					info.FrontPages = append(info.FrontPages, p.Title)
				} else {
					info.BackPages = append(info.BackPages, p.Title)
				}
			}
		}
		return nil
	})
	return info, err
}

func countChapters(nodes []*store.Node) int {
	n := 0
	for _, x := range nodes {
		if x.Kind == store.KindChapter {
			n++
		}
		n += countChapters(x.Children)
	}
	return n
}

// SetEpubSettings saves the open book's export settings.
func (a *App) SetEpubSettings(s EpubSettings) error {
	return a.with(func(b *store.Book) error { return a.saveEpubSettings(s) })
}

func (a *App) saveEpubSettings(s EpubSettings) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return a.book.SetMetaValue(store.EpubSettingsKey, string(data))
}

// coverTypes are the pictures a cover may be.
var coverTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}

// ChooseEpubCover asks for a cover picture, stores it in the book and
// returns its name ("" if cancelled). The previous cover is removed unless
// the text shows it.
func (a *App) ChooseEpubCover() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose a cover picture",
		Filters: []runtime.FileFilter{
			{DisplayName: "Pictures (*.jpg, *.jpeg, *.png, *.gif, *.webp)", Pattern: "*.jpg;*.jpeg;*.png;*.gif;*.webp"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	mime := http.DetectContentType(data)
	ext, ok := coverTypes[mime]
	if !ok {
		return "", fmt.Errorf("%s is not a JPEG, PNG, GIF or WebP picture", filepath.Base(path))
	}
	var name string
	err = a.with(func(b *store.Book) error {
		s, err := a.epubSettings()
		if err != nil {
			return err
		}
		if name, err = b.AddImage("cover"+ext, mime, data); err != nil {
			return err
		}
		if s.Cover != "" {
			b.DeleteImage(s.Cover) // kept if the text shows it
		}
		s.Cover = name
		return a.saveEpubSettings(s)
	})
	return name, err
}

// RemoveEpubCover takes the cover away.
func (a *App) RemoveEpubCover() error {
	return a.with(func(b *store.Book) error {
		s, err := a.epubSettings()
		if err != nil || s.Cover == "" {
			return err
		}
		b.DeleteImage(s.Cover)
		s.Cover = ""
		return a.saveEpubSettings(s)
	})
}

// ExportEpub saves s, asks where to save the ePub and writes it. A nil
// result means the author cancelled.
func (a *App) ExportEpub(s EpubSettings) (*ExportResult, error) {
	var title, dir string
	err := a.with(func(b *store.Book) error {
		if err := a.saveEpubSettings(s); err != nil {
			return err
		}
		m, err := b.Meta()
		title, dir = m.Title, filepath.Dir(b.Path())
		return err
	})
	if err != nil {
		return nil, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Export ePub",
		DefaultDirectory: dir,
		DefaultFilename:  backup.FileTitle(title) + ".epub",
		Filters:          []runtime.FileFilter{{DisplayName: "ePub books (*.epub)", Pattern: "*.epub"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".epub") {
		path += ".epub"
	}
	var res *ExportResult
	err = a.with(func(b *store.Book) error {
		res, err = a.writeEpub(b, s, path)
		return err
	})
	return res, err
}

// writeEpub builds the ePub of b and writes it to path, through a temporary
// file so a failed export never leaves half a book; a.mu held.
func (a *App) writeEpub(b *store.Book, s EpubSettings, path string) (*ExportResult, error) {
	in, err := a.epubBook(b, s)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".export-*.epub")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	notes, err := epub.Write(tmp, in)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, err
	}
	return &ExportResult{Path: path, Notes: notes}, nil
}

// epubBook gathers what the export needs from the book.
func (a *App) epubBook(b *store.Book, s EpubSettings) (*epub.Book, error) {
	m, err := b.Meta()
	if err != nil {
		return nil, err
	}
	tree, err := b.Tree()
	if err != nil {
		return nil, err
	}
	bodies, err := b.SceneBodies()
	if err != nil {
		return nil, err
	}
	images, err := b.ImageNames()
	if err != nil {
		return nil, err
	}
	styles, err := b.TextStyles()
	if err != nil {
		return nil, err
	}
	id, err := b.MetaValue(store.EpubIDKey)
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = "urn:uuid:" + newUUID()
		if err := b.SetMetaValue(store.EpubIDKey, id); err != nil {
			return nil, err
		}
	}
	in := &epub.Book{
		Title: m.Title, Author: m.Author, Language: s.Language, Publisher: strings.TrimSpace(s.Publisher),
		ISBN: strings.TrimSpace(s.ISBN), Identifier: id, Modified: time.Now(),
		Contents: s.Contents, Footnotes: s.Footnotes,
		Tree: tree, Bodies: bodies, Images: images, Image: b.GetImage,
		Styles: styles, Font: b.GetFont,
	}
	if s.Cover != "" {
		if in.Cover, err = b.GetImage(s.Cover); err != nil {
			return nil, fmt.Errorf("the cover picture is missing from the book; choose it again")
		}
	}
	for _, n := range tree {
		for _, p := range exportedPages(n, bodies) {
			pg := epub.MatterPage(p.Title, bodies[p.ID])
			if pg.Kind == "copyright-page" && in.ISBN != "" && !strings.Contains(pg.Text, in.ISBN) {
				pg.Text += "\n\nISBN " + in.ISBN
			}
			if n.Kind == store.KindFront {
				in.Front = append(in.Front, pg)
			} else {
				in.Back = append(in.Back, pg)
			}
		}
	}
	return in, nil
}

// exportedPages lists the pages of a matter folder that go into an export:
// those with some text (an empty page is one not written yet). Nothing for
// other items.
func exportedPages(folder *store.Node, bodies map[int64]string) []*store.Node {
	if !store.IsMatter(folder.Kind) {
		return nil
	}
	var out []*store.Node
	for _, p := range folder.Children {
		if p.Kind == store.KindPage && strings.TrimSpace(bodies[p.ID]) != "" {
			out = append(out, p)
		}
	}
	return out
}

// newUUID makes a random (version 4) UUID.
func newUUID() string {
	var u [16]byte
	rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}
