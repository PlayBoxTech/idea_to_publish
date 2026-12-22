package store

import "testing"

func TestNotes(t *testing.T) {
	b := newBook(t)
	c := must(b.Add(KindChapter, 0, "C"))
	s := must(b.Add(KindScene, c.ID, "S"))
	if n := must(b.Notes(s.ID)); n != "" {
		t.Fatalf("new scene has notes %q", n)
	}
	ok(t, b.SetNotes(s.ID, "Check the moon phase."))
	ok(t, b.SetNotes(c.ID, "Shorter?"))
	ok(t, b.SetNotes(0, "Series: book 2"))
	if n := must(b.Notes(s.ID)); n != "Check the moon phase." {
		t.Fatalf("scene notes %q", n)
	}
	if n := must(b.Notes(c.ID)); n != "Shorter?" {
		t.Fatalf("chapter notes %q", n)
	}
	if n := must(b.Notes(0)); n != "Series: book 2" {
		t.Fatalf("book notes %q", n)
	}
	// Notes are not the scene's text and don't change its word count.
	ok(t, b.SetSceneText(s.ID, "One two.\n\n% a note line here\n\nThree."))
	if sc := must(b.GetScene(s.ID)); sc.Body != "One two.\n\n% a note line here\n\nThree." || sc.Words != 3 {
		t.Fatalf("scene %q words %d", sc.Body, sc.Words)
	}
	if err := b.SetNotes(9999, "x"); err == nil {
		t.Fatal("notes on a missing item")
	}
	ok(t, b.Delete(c.ID))
	if _, err := b.Notes(s.ID); err == nil {
		t.Fatal("notes outlived their scene")
	}
}
