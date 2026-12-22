package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/menu"

	"ideatopress/internal/backup"
)

func TestBackups(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "backups")
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if err := a.SetAppOptions(map[string]any{"backup.folder": folder, "backup.interval": "10m"}); err != nil {
		t.Fatal(err)
	}
	info, err := a.CreateBookAt(filepath.Join(dir, "Book.itp"), "My Novel", "")
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		files, _ := backup.List(folder, "My Novel")
		return len(files)
	}
	// A book with no backup yet is backed up at the first check.
	a.backupIfDue(time.Now())
	if count() != 1 {
		t.Fatalf("first check: %d backups", count())
	}
	// Not again until the interval has passed and the book has changed.
	a.backupIfDue(time.Now().Add(20 * time.Minute))
	if count() != 1 {
		t.Fatalf("unchanged book backed up again: %d", count())
	}
	scene := storyOf(info.Tree)[0].Children[0].ID
	if _, err := a.SaveScene(scene, "New words."); err != nil {
		t.Fatal(err)
	}
	a.backupIfDue(time.Now().Add(5 * time.Minute))
	if count() != 1 {
		t.Fatal("backed up before the interval")
	}
	time.Sleep(1100 * time.Millisecond) // backups are named to the second
	a.backupIfDue(time.Now().Add(11 * time.Minute))
	if count() != 2 {
		t.Fatalf("changed book after the interval: %d backups", count())
	}
	// On closing, if changed.
	a.SaveScene(scene, "More words.")
	time.Sleep(1100 * time.Millisecond)
	if err := a.CloseBook(); err != nil {
		t.Fatal(err)
	}
	if count() != 3 {
		t.Fatalf("after closing: %d backups", count())
	}
	// Restore makes a copy and opens it.
	files, _ := backup.List(folder, "My Novel")
	restored, err := a.RestoreBackupTo(files[0].Path, filepath.Join(dir, "Restored.itp"))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := a.GetScene(storyOf(restored.Tree)[0].Children[0].ID); s.Body != "More words." {
		t.Fatalf("restored text = %q", s.Body)
	}
	if _, err := a.RestoreBackupTo(files[0].Path, filepath.Join(dir, "Restored.itp")); err == nil {
		t.Fatal("restoring over the open book should be refused")
	}
	// A folder that cannot be made fails visibly, and writing goes on.
	blocker := filepath.Join(dir, "file")
	os.WriteFile(blocker, nil, 0o644)
	a.SetAppOptions(map[string]any{"backup.folder": filepath.Join(blocker, "sub")})
	st, err := a.BackupNow()
	if err != nil || st == nil || st.OK || st.Error == "" {
		t.Fatalf("backup into a file: %+v, %v", st, err)
	}
	if _, err := a.SaveScene(storyOf(restored.Tree)[0].Children[0].ID, "Still writing."); err != nil {
		t.Fatal(err)
	}
	a.CloseBook()
}

func TestEditMenuState(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	a.addEditMenu(menu.NewMenu())
	if !a.editItems["cut"].Disabled || !a.editItems["paste"].Disabled {
		t.Fatal("Edit items should start greyed out")
	}
	a.SetEditState(map[string]bool{"paste": true, "selectAll": true, "undo": true})
	if !a.editItems["cut"].Disabled || !a.editItems["copy"].Disabled || a.editItems["paste"].Disabled || a.editItems["undo"].Disabled {
		t.Fatalf("after SetEditState: cut %v copy %v paste %v undo %v", a.editItems["cut"].Disabled,
			a.editItems["copy"].Disabled, a.editItems["paste"].Disabled, a.editItems["undo"].Disabled)
	}
	// A text box in a dialog: this menu can't reach it, so all off.
	a.SetEditState(map[string]bool{"paste": true, "selectAll": true, "dialog": true})
	if !a.editItems["paste"].Disabled || !a.editItems["selectAll"].Disabled {
		t.Fatal("Edit items should be greyed out for a text box in a dialog")
	}
}
