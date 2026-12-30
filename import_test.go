package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeTestDOCX(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Chapter 1</w:t></w:r></w:p><w:p><w:r><w:t>One two three.</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>***</w:t></w:r></w:p><w:p><w:r><w:t>Four five.</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Chapter 2</w:t></w:r></w:p><w:p><w:r><w:t>Six.</w:t></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestImportBookAt(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	src := filepath.Join(dir, "Draft.docx")
	writeTestDOCX(t, src)

	p, err := a.PreviewImport(src)
	if err != nil {
		t.Fatal(err)
	}
	if p.Chapters != 2 || p.Scenes != 3 || p.Words != 6 || p.Name != "Draft.docx" {
		t.Fatalf("preview = %+v", p)
	}

	info, err := a.ImportBookAt(src, filepath.Join(dir, "Draft"+FileExt), "Draft", "Me")
	if err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	if info.Meta.Title != "Draft" || len(storyOf(info.Tree)) != 2 || len(storyOf(info.Tree)[0].Children) != 2 {
		t.Fatalf("imported book = %+v", info)
	}
	if storyOf(info.Tree)[0].Words != 5 {
		t.Fatalf("chapter 1 words = %d, want 5", storyOf(info.Tree)[0].Words)
	}
	if es := a.RecentBooks(); len(es) != 1 || es[0].Title != "Draft" {
		t.Fatalf("recent = %+v", es)
	}
}

// A folder of Markdown files becomes a book, and choosing it again reads
// the files as they are now.
func TestImportFolder(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	src := filepath.Join(dir, "My Draft")
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("1 Landfall.md", "One two.\n\n![](map.png)\n")
	write("map.png", "a picture")
	if _, err := a.PreviewImport(src); err != nil {
		t.Fatal(err)
	}
	write("2 Home.md", "Three.\n")
	p, err := a.PreviewImport(src)
	if err != nil {
		t.Fatal(err)
	}
	if p.Chapters != 2 || p.Words != 3 || p.Images != 1 || p.Title != "My Draft" {
		t.Fatalf("preview = %+v", p)
	}
	info, err := a.ImportBookAt(src, filepath.Join(dir, "Draft"+FileExt), p.Title, "Me")
	if err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	if s := storyOf(info.Tree); len(s) != 2 || s[0].Title != "Landfall" || s[1].Title != "Home" {
		t.Fatalf("imported book = %+v", info.Tree)
	}

	// With a file that links to the others, the author chooses the order,
	// and the book is made as last previewed.
	write("main.md", "- [[2 Home]]\n- [[1 Landfall]]\n")
	if p, err = a.PreviewImport(src); err != nil || p.Index != "main.md" || p.Chapters != 2 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if p, err = a.PreviewFolderBy(src, ""); err != nil || p.Index != "" || len(p.IndexFiles) != 1 || p.Chapters != 3 {
		t.Fatalf("by name = %+v, %v", p, err)
	}
	if _, err = a.PreviewFolderBy(src, "main.md"); err != nil {
		t.Fatal(err)
	}
	if info, err = a.ImportBookAt(src, filepath.Join(dir, "Draft 2"+FileExt), "Draft 2", "Me"); err != nil {
		t.Fatal(err)
	}
	if s := storyOf(info.Tree); len(s) != 2 || s[0].Title != "Home" {
		t.Fatalf("by main.md = %+v", info.Tree)
	}
}
