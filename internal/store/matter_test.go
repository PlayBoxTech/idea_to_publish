package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestMatterFolders(t *testing.T) {
	b := newBook(t)
	front, back := must2(b.MatterIDs())
	c1 := must(b.Add(KindChapter, 0, "One"))
	c2 := must(b.Add(KindChapter, 0, "Two"))
	eq(t, titles(must(b.Tree())), []string{"Front Matter", "One", "Two", "Back Matter"})

	// The folders stay first and last whatever moves.
	ok(t, b.MoveTo(c2.ID, 0, 0))
	eq(t, titles(must(b.Tree())), []string{"Front Matter", "Two", "One", "Back Matter"})
	ok(t, b.MoveTo(c2.ID, 0, -1))
	eq(t, titles(must(b.Tree())), []string{"Front Matter", "One", "Two", "Back Matter"})
	ok(t, b.MoveBy(c1.ID, -1))
	ok(t, b.MoveBy(c2.ID, 1))
	eq(t, titles(must(b.Tree())), []string{"Front Matter", "One", "Two", "Back Matter"})

	for name, err := range map[string]error{
		"delete": b.Delete(front), "rename": b.Rename(back, "x"),
		"move to": b.MoveTo(front, 0, 2), "move by": b.MoveBy(back, -1),
	} {
		if !errors.Is(err, ErrFixed) {
			t.Errorf("%s a folder: %v", name, err)
		}
	}
	if _, err := b.Add(KindFront, 0, ""); err == nil {
		t.Error("a second Front Matter folder")
	}

	// Pages go only in the folders, and hold text.
	p := must(b.AddPage(front, "Dedication", "For *Mom*."))
	if _, err := b.Add(KindPage, c1.ID, ""); !errors.Is(err, ErrBadParent) {
		t.Errorf("page in a chapter: %v", err)
	}
	if _, err := b.Add(KindScene, front, ""); !errors.Is(err, ErrBadParent) {
		t.Errorf("scene in Front Matter: %v", err)
	}
	if err := b.MoveTo(c1.ID, back, 0); !errors.Is(err, ErrBadParent) {
		t.Errorf("chapter into Back Matter: %v", err)
	}
	ok(t, b.MoveTo(p.ID, back, 0))
	if got := must(b.GetScene(p.ID)); got.Body != "For *Mom*." || got.Words != 2 {
		t.Errorf("page %q, %d words", got.Body, got.Words)
	}
	must(b.AddRevision(p.ID, "old", time.Now()))
	ok(t, b.Delete(p.ID))
}

// An upgrade from version 5 makes the nodes table again: every row, its
// notes and its versions must come through.
func TestUpgradeFrom5KeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.itp")
	writeV1Book(t, path)
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(append([]string{}, migrations[:4]...),
		`UPDATE meta SET value = '5' WHERE key = 'schema_version'`,
		`UPDATE nodes SET notes = 'check this' WHERE id = 2`,
		`INSERT INTO revisions(node_id, body, words, note, created) VALUES(2, 'It was night.', 3, '', '2026-12-01T00:00:00Z')`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	b := must(Open(path))
	defer b.Close()
	all := must(b.Tree())
	eq(t, titles(all), []string{"Front Matter", "Chapter 1", "Back Matter"})
	if must(b.Notes(2)) != "check this" {
		t.Error("notes lost")
	}
	if revs := must(b.Revisions(2)); len(revs) != 1 {
		t.Errorf("%d versions after the upgrade, want 1", len(revs))
	}
	if fileVersion(t, path) != SchemaVersion {
		t.Error("not upgraded")
	}
	// Foreign keys are back on: deleting the chapter takes its scene and
	// the scene's versions with it.
	ok(t, b.Delete(1))
	if revs := must(b.Revisions(2)); len(revs) != 0 {
		t.Error("foreign keys off after the upgrade")
	}
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}
