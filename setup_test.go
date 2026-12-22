package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetup(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	a := NewApp(filepath.Join(dir, "recent.json"), file)
	if !a.NeedsSetup() {
		t.Fatal("no settings file: the wizard should show")
	}
	// Skipping writes the file anyway, so the wizard doesn't come back.
	if err := a.FinishSetup(nil); err != nil {
		t.Fatal(err)
	}
	if a.NeedsSetup() {
		t.Fatal("wizard would show again after skipping")
	}
	os.Remove(file)
	books := filepath.Join(dir, "Books")
	os.Mkdir(books, 0o755)
	err := a.FinishSetup(map[string]any{"author.name": "Jane", "books.folder": books,
		"appearance.theme": "dark", "editor.formatting_marks": "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	if a.themeMode() != "dark" || a.booksFolder() != books || a.AppOptions()["author.name"] != "Jane" {
		t.Fatalf("theme %s, folder %q, options %v", a.themeMode(), a.booksFolder(), a.AppOptions())
	}
	if err := a.FinishSetup(map[string]any{"appearance.theme": "purple"}); err == nil {
		t.Fatal("bad theme accepted")
	}
	// A books folder that has gone away is not offered to the dialogs.
	os.Remove(books)
	if a.booksFolder() != "" {
		t.Fatal("missing books folder still used")
	}
}
