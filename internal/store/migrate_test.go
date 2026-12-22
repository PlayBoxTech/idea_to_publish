package store

import (
	"path/filepath"
	"strings"
	"testing"
)

// writeV1Book makes a book file as 0.0.1 alpha saved it: schema version 1,
// one chapter holding one scene with text.
func writeV1Book(t *testing.T, path string) {
	t.Helper()
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		schemaV1,
		`INSERT INTO meta(key, value) VALUES
			('schema_version', '1'), ('app', 'ideatopress'), ('title', 'Old Book'),
			('author', 'Me'), ('created', '2026-12-01T00:00:00Z')`,
		`INSERT INTO nodes(id, parent_id, kind, title, body, position, created, modified) VALUES
			(1, NULL, 'chapter', 'Chapter 1', '', 0, 'x', 'x'),
			(2, 1, 'scene', 'Scene 1', 'It was a dark night.', 0, 'x', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func tableNames(t *testing.T, b *Book) map[string]bool {
	t.Helper()
	rows, err := b.db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	names := map[string]bool{}
	for rows.Next() {
		var n string
		ok(t, rows.Scan(&n))
		names[n] = true
	}
	return names
}

func fileVersion(t *testing.T, path string) int {
	t.Helper()
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	v, err := schemaVersion(db)
	ok(t, err)
	return v
}

func TestNewBookHasCurrentSchema(t *testing.T) {
	b := newBook(t)
	v, err := schemaVersion(b.db)
	ok(t, err)
	if v != SchemaVersion {
		t.Fatalf("new book has version %d, want %d", v, SchemaVersion)
	}
	names := tableNames(t, b)
	for _, n := range []string{"meta", "nodes", "options", "revisions", "images"} {
		if !names[n] {
			t.Errorf("new book has no %s table", n)
		}
	}
	if b.UpgradeBackup() != "" {
		t.Error("a new book should not report an upgrade")
	}
}

func TestOpenUpgradesVersion1(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.itp")
	writeV1Book(t, path)

	b := must(Open(path))
	defer b.Close()

	// The copy is the file exactly as it was, still version 1.
	bak := b.UpgradeBackup()
	if want := path + ".v1.bak"; bak != want {
		t.Fatalf("backup = %q, want %q", bak, want)
	}
	if v := fileVersion(t, bak); v != 1 {
		t.Fatalf("backup has version %d, want 1", v)
	}

	// The book itself is upgraded, with its text untouched.
	v, err := schemaVersion(b.db)
	ok(t, err)
	if v != SchemaVersion {
		t.Fatalf("upgraded book has version %d, want %d", v, SchemaVersion)
	}
	names := tableNames(t, b)
	if !names["options"] || !names["revisions"] || !names["images"] {
		t.Fatalf("upgraded book tables = %v", names)
	}
	m := must(b.Meta())
	if m.Title != "Old Book" || m.Author != "Me" {
		t.Fatalf("meta after upgrade = %+v", m)
	}
	sc := must(b.GetScene(2))
	if sc.Body != "It was a dark night." {
		t.Fatalf("scene text after upgrade = %q", sc.Body)
	}

	// Opening again needs no upgrade and makes no second copy.
	b.Close()
	b = must(Open(path))
	defer b.Close()
	if b.UpgradeBackup() != "" {
		t.Fatal("second open should not upgrade again")
	}
}

func TestUpgradeBackupDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.itp")
	writeV1Book(t, path)
	// A copy from an earlier upgrade is already there.
	db, err := openDB(path)
	ok(t, err)
	_, err = db.Exec(`VACUUM INTO ?`, path+".v1.bak")
	db.Close()
	ok(t, err)

	b := must(Open(path))
	defer b.Close()
	if want := path + ".v1-2.bak"; b.UpgradeBackup() != want {
		t.Fatalf("backup = %q, want %q", b.UpgradeBackup(), want)
	}
}

func TestNewerFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.itp")
	b := must(Create(path, Meta{Title: "T"}))
	ok(t, b.setMeta("schema_version", "99"))
	b.Close()

	_, err := Open(path)
	if err == nil || !strings.Contains(err.Error(), "newer version") {
		t.Fatalf("opening a newer file: err = %v", err)
	}
	if v := fileVersion(t, path); v != 99 {
		t.Fatalf("refused file was changed: version %d", v)
	}
}

func TestDeletingSceneDeletesItsRevisions(t *testing.T) {
	b := newBook(t)
	ch := must(b.Add(KindChapter, 0, ""))
	sc := must(b.Add(KindScene, ch.ID, ""))
	_, err := b.db.Exec(`INSERT INTO revisions(node_id, body, words, created) VALUES(?, 'old text', 2, 'x')`, sc.ID)
	ok(t, err)
	ok(t, b.Delete(ch.ID))
	var n int
	ok(t, b.db.QueryRow(`SELECT COUNT(*) FROM revisions`).Scan(&n))
	if n != 0 {
		t.Fatalf("%d revisions left after deleting their scene", n)
	}
}
