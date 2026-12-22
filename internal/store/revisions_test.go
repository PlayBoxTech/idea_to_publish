package store

import (
	"testing"
	"time"
)

func TestRevisions(t *testing.T) {
	b := newBook(t)
	ch := must(b.Add(KindChapter, 0, "One"))
	s1 := must(b.Add(KindScene, ch.ID, "A"))
	s2 := must(b.Add(KindScene, ch.ID, "B"))
	old := time.Now().AddDate(0, -6, 0)
	must(b.AddRevision(s1.ID, "very old", old))
	must(b.AddRevision(s1.ID, "old", old.Add(time.Hour)))
	r3 := must(b.AddRevision(s1.ID, "new words here", time.Now()))
	must(b.AddRevision(s2.ID, "only one, old", old))
	if _, err := b.AddRevision(ch.ID, "x", time.Now()); err != ErrNotScene {
		t.Fatalf("chapter version: %v", err)
	}

	list := must(b.Revisions(s1.ID))
	if len(list) != 3 || list[0].ID != r3.ID || list[0].Words != 3 || list[0].Body != "" {
		t.Fatalf("list = %+v", list)
	}
	ok(t, b.SetRevisionNote(r3.ID, "before beta readers"))
	if got := must(b.Revision(r3.ID)); got.Note != "before beta readers" || got.Body != "new words here" {
		t.Fatalf("revision = %+v", got)
	}
	if l := must(b.LatestRevision(s1.ID)); l.ID != r3.ID {
		t.Fatalf("latest = %+v", l)
	}

	// Pruning keeps each scene's newest version, however old.
	n := must(b.PruneRevisions(time.Now().AddDate(0, -1, 0)))
	if n != 2 || len(must(b.Revisions(s1.ID))) != 1 || len(must(b.Revisions(s2.ID))) != 1 {
		t.Fatalf("pruned %d", n)
	}
	// Deleting a scene deletes its versions.
	ok(t, b.Delete(s2.ID))
	var left int
	b.db.QueryRow(`SELECT COUNT(*) FROM revisions WHERE node_id = ?`, s2.ID).Scan(&left)
	if left != 0 {
		t.Fatalf("%d versions left for a deleted scene", left)
	}
}
