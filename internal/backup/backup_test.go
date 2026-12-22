package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeBook struct{}

func (fakeBook) BackupTo(path string) error { return os.WriteFile(path, []byte("book"), 0o644) }

func TestMakeListPrune(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backups")
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.Local)
	// Two backups in the same second get different names.
	p1, err := Make(fakeBook{}, dir, `My: "Book"?`, now)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Make(fakeBook{}, dir, `My: "Book"?`, now)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p1) != "My Book-20261219-150000.itp" || filepath.Base(p2) != "My Book-20261219-150000-2.itp" {
		t.Fatalf("names %q %q", filepath.Base(p1), filepath.Base(p2))
	}
	os.WriteFile(filepath.Join(dir, "My Book Two-20261219-150000.itp"), nil, 0o644) // another book
	// Hourly backups over the last 10 days, plus the two above.
	for h := 1; h <= 240; h++ {
		Make(fakeBook{}, dir, "My Book", now.Add(-time.Duration(h)*time.Hour))
	}
	files, _ := List(dir, "My Book")
	if len(files) != 242 || files[0].Path != p2 {
		t.Fatalf("list: %d files, first %v", len(files), files[0])
	}
	if _, err := Prune(dir, "My Book", 5, now); err != nil {
		t.Fatal(err)
	}
	files, _ = List(dir, "My Book")
	// The newest 5 (today), plus the newest of each earlier day in the week.
	days := map[string]bool{}
	for _, f := range files {
		days[f.Time.Format("0102")] = true
	}
	if len(files) != 5+7 || len(days) != 8 {
		t.Fatalf("after prune: %d files over %d days", len(files), len(days))
	}
	if _, err := os.Stat(filepath.Join(dir, "My Book Two-20261219-150000.itp")); err != nil {
		t.Fatal("another book's backup was touched")
	}
}

func TestSameVolume(t *testing.T) {
	dir := t.TempDir()
	if !SameVolume(dir, filepath.Join(dir, "not", "made", "yet")) {
		t.Fatal("a folder and a folder inside it should be on the same volume")
	}
}
