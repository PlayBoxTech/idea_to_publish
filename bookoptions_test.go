package main

import (
	"path/filepath"
	"testing"
)

func TestBookOptions(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if _, err := a.BookOptions(); err == nil {
		t.Fatal("BookOptions with no book open")
	}
	a.SetAppOptions(map[string]any{"backup.folder": filepath.Join(dir, "backups"), "backup.keep": 40.0})
	path := filepath.Join(dir, "Mother.itp")
	if _, err := a.CreateBookAt(path, "Mother", ""); err != nil {
		t.Fatal(err)
	}
	if a.optInt("backup.keep") != 40 {
		t.Fatal("should follow the App Options")
	}
	// Refused: an app-only option, a bad value. Nothing is saved.
	if err := a.SetBookOptions(map[string]any{"backup.folder": dir}); err == nil {
		t.Fatal("backup.folder accepted as a book option")
	}
	if err := a.SetBookOptions(map[string]any{"backup.keep": 5.0, "backup.interval": "3m"}); err == nil {
		t.Fatal("bad interval accepted")
	}
	if a.optInt("backup.keep") != 40 {
		t.Fatal("a refused change was partly saved")
	}
	if err := a.SetBookOptions(map[string]any{"backup.keep": 5.0, "editor.formatting_marks": "shown"}); err != nil {
		t.Fatal(err)
	}
	if a.optInt("backup.keep") != 5 || a.optString("editor.formatting_marks") != "shown" {
		t.Fatalf("book values not used: %v", a.options())
	}
	// Kept in the book file; the App Options are untouched.
	a.CloseBook()
	if a.optInt("backup.keep") != 40 {
		t.Fatal("a closed book's options still apply")
	}
	a.OpenBookAt(path)
	info, err := a.BookOptions()
	if err != nil || info.Title != "Mother" || info.Own["backup.keep"] != 5 || info.App["backup.keep"] != 40 || len(info.Own) != 2 {
		t.Fatalf("BookOptions = %+v, %v", info, err)
	}
	// Leaving an option out resets it.
	a.SetBookOptions(map[string]any{"editor.formatting_marks": "shown"})
	if a.optInt("backup.keep") != 40 {
		t.Fatal("reset option should follow the App Options")
	}
	a.CloseBook()
}
