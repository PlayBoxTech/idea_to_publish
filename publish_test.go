package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ideatopress/internal/store"
)

func TestWriteEpubFromBook(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.CreateBookAt(filepath.Join(dir, "Tale"+FileExt), "A Tale", "Ann Author"); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	tree := []*store.NewNode{{Kind: store.KindChapter, Title: "One", Children: []*store.NewNode{
		{Kind: store.KindScene, Body: "Hello.[^1]\n\n![](images/my%20lamp.png)\n\n[^1]: A note."},
	}}}
	if err := a.book.AddTree(0, tree, []store.Image{{Name: "my lamp.png", Mime: "image/png", Data: []byte{1}}}); err != nil {
		t.Fatal(err)
	}

	front, back, err := a.book.MatterIDs()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.book.AddPage(front, "Dedication", "For Bob."); err != nil {
		t.Fatal(err)
	}
	if _, err := a.book.AddPage(back, "About the Author", "Ann writes."); err != nil {
		t.Fatal(err)
	}
	if _, err := a.book.AddPage(back, "Not written yet", ""); err != nil {
		t.Fatal(err)
	}

	info, err := a.EpubSettings()
	if err != nil {
		t.Fatal(err)
	}
	s := info.Settings
	if !s.Contents || s.Footnotes != "chapter" || s.Language != "en-US" {
		t.Fatalf("defaults %+v", s)
	}
	if info.Chapters != 2 || info.Footnotes != 1 { // the starter "Chapter 1" and "One"
		t.Fatalf("info %+v", info)
	}
	if strings.Join(info.FrontPages, "|") != "Title Page|Copyright|Dedication" || strings.Join(info.BackPages, "|") != "About the Author" {
		t.Fatalf("pages %q %q", info.FrontPages, info.BackPages)
	}
	s.ISBN = "978-1-23456-789-7"
	if err := a.SetEpubSettings(s); err != nil {
		t.Fatal(err)
	}
	if again, _ := a.EpubSettings(); again.Settings.ISBN != s.ISBN {
		t.Fatalf("settings not kept: %+v", again.Settings)
	}

	out := filepath.Join(dir, "Tale.epub")
	a.mu.Lock()
	res, err := a.writeEpub(a.book, s, out)
	id1, _ := a.book.MetaValue(store.EpubIDKey)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != out || len(res.Notes) != 0 || !strings.HasPrefix(id1, "urn:uuid:") {
		t.Fatalf("result %+v id %q", res, id1)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		files[f.Name] = string(b)
	}
	// Closed now: Windows can't replace a file that is still open, and the
	// second export below writes over it.
	zr.Close()
	opf := files["EPUB/package.opf"]
	for _, want := range []string{id1, "urn:isbn:9781234567897", "<dc:creator id=\"creator\">Ann Author</dc:creator>", "images/image-001.png"} {
		if !strings.Contains(opf, want) {
			t.Errorf("package.opf lacks %s", want)
		}
	}
	if !strings.Contains(files["EPUB/text/front-1.xhtml"], "<strong>A Tale</strong>") {
		t.Errorf("title page:\n%s", files["EPUB/text/front-1.xhtml"])
	}
	if !strings.Contains(files["EPUB/text/front-2.xhtml"], "ISBN 978-1-23456-789-7") {
		t.Error("ISBN not on the copyright page")
	}
	if !strings.Contains(files["EPUB/text/front-3.xhtml"], "For Bob.") || !strings.Contains(files["EPUB/text/back-1.xhtml"], "Ann writes.") {
		t.Error("dedication or back page missing")
	}
	for name := range files {
		if strings.Contains(name, "front-4") || strings.Contains(name, "back-2") {
			t.Errorf("an empty page was exported: %s", name)
		}
	}
	// The identifier is kept for the next export.
	a.mu.Lock()
	_, err = a.writeEpub(a.book, s, out)
	id2, _ := a.book.MetaValue(store.EpubIDKey)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Error("identifier changed between exports")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".export-*"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
}

// TestExportRealBook writes an ePub of a book named by ITP_EPUB_BOOK to
// ITP_EPUB_OUT, for trying the export on a real book by hand.
func TestExportRealBook(t *testing.T) {
	src, out := os.Getenv("ITP_EPUB_BOOK"), os.Getenv("ITP_EPUB_OUT")
	if src == "" || out == "" {
		t.Skip("set ITP_EPUB_BOOK and ITP_EPUB_OUT")
	}
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.OpenBookAt(src); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	info, err := a.EpubSettings()
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	res, err := a.writeEpub(a.book, info.Settings, out)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(res.Path, res.Notes)
}

// A book made before the matter folders gets its export window's pages
// moved into them when it is upgraded.
func TestMatterFromExport(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	path := filepath.Join(dir, "Old"+FileExt)
	b, err := store.Create(path, store.Meta{Title: "Old *Tale*", Author: "Ann"})
	if err != nil {
		t.Fatal(err)
	}
	old := `{"language":"en-GB","isbn":"123","titlePage":true,"copyright":false,"copyrightText":"Mine","dedication":true,` +
		`"dedicationText":"For Bob.","contents":false,"pages":[{"title":"Epigraph","text":"Hush.","back":false,"on":true},` +
		`{"title":"About","text":"Ann.","back":true,"on":false}],"footnotes":"book"}`
	if err := b.SetMetaValue(store.EpubSettingsKey, old); err != nil {
		t.Fatal(err)
	}
	if err := matterFromExport(b); err != nil {
		t.Fatal(err)
	}
	tree, _ := b.Tree()
	var got []string
	for _, n := range tree {
		for _, p := range n.Children {
			if p.Kind == store.KindPage {
				body, _ := b.GetScene(p.ID)
				notes, _ := b.Notes(p.ID)
				got = append(got, n.Kind+":"+p.Title+"="+body.Body+map[bool]string{true: " (off)"}[notes != ""])
			}
		}
	}
	want := []string{
		"front:Title Page=::: center\n**Old \\*Tale\\***\n\nAnn\n:::",
		"front:Copyright=Mine (off)",
		"front:Dedication=For Bob.",
		"front:Epigraph=Hush.",
		"back:About=Ann. (off)",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("pages\n got %q\nwant %q", got, want)
	}
	raw, _ := b.MetaValue(store.EpubSettingsKey)
	if strings.Contains(raw, "dedication") || !strings.Contains(raw, `"isbn":"123"`) || !strings.Contains(raw, `"footnotes":"book"`) {
		t.Errorf("settings now %s", raw)
	}
	b.Close()
	_ = a
}
