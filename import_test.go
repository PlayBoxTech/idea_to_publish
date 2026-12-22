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
