package store

import (
	"errors"
	"testing"
	"time"
)

// The imported novelWriter case: a title "chapter" with a byline scene,
// then Chapter 1 and 2, then an existing part.
func TestPromoteToPartTopLevel(t *testing.T) {
	for _, keep := range []bool{true, false} {
		b := newBook(t)
		title := must(b.Add(KindChapter, 0, "The Case"))
		by := must(b.Add(KindScene, title.ID, "Byline"))
		ok(t, b.SetSceneText(by.ID, "By Corbin"))
		must(b.AddRevision(by.ID, "By C.", time.Now()))
		c1 := must(b.Add(KindChapter, 0, "Chapter 1"))
		must(b.Add(KindScene, c1.ID, "S1"))
		must(b.Add(KindChapter, 0, "Chapter 2"))
		must(b.Add(KindPart, 0, "Later Part"))
		must(b.Add(KindChapter, 0, "Epilogue"))

		p := must(b.PromoteToPart(title.ID, keep))
		if p.Kind != KindPart || p.Title != "The Case" {
			t.Fatalf("promoted: %+v", p)
		}
		tree := story(b)
		eq(t, titles(tree), []string{"The Case", "Later Part", "Epilogue"})
		inside := tree[0].Children
		if keep {
			eq(t, titles(inside), []string{"The Case", "Chapter 1", "Chapter 2"})
			if inside[0].Kind != KindChapter {
				t.Fatalf("kept scenes' chapter is a %s", inside[0].Kind)
			}
			eq(t, titles(inside[0].Children), []string{"Byline"})
			if n := must(b.GetScene(by.ID)); n.Body != "By Corbin" {
				t.Errorf("kept scene text %q", n.Body)
			}
			if len(must(b.Revisions(by.ID))) != 1 {
				t.Error("kept scene lost its versions")
			}
		} else {
			eq(t, titles(inside), []string{"Chapter 1", "Chapter 2"})
			if _, err := b.GetScene(by.ID); !errors.Is(err, ErrNotFound) {
				t.Errorf("deleted scene still there: %v", err)
			}
			if len(must(b.Revisions(by.ID))) != 0 {
				t.Error("deleted scene's versions are still there")
			}
		}
		eq(t, titles(inside[len(inside)-2].Children), []string{"S1"})
	}
}

// A chapter inside a part becomes a part right after it, taking the
// chapters after it along.
func TestPromoteToPartInsidePart(t *testing.T) {
	b := newBook(t)
	p1 := must(b.Add(KindPart, 0, "Part One"))
	must(b.Add(KindChapter, p1.ID, "A"))
	c := must(b.Add(KindChapter, p1.ID, "Part Two"))
	must(b.Add(KindChapter, p1.ID, "B"))
	must(b.Add(KindChapter, p1.ID, "C"))
	must(b.Add(KindChapter, 0, "After"))

	must(b.PromoteToPart(c.ID, false)) // no scenes: nothing to keep
	tree := story(b)
	eq(t, titles(tree), []string{"Part One", "Part Two", "After"})
	eq(t, titles(tree[0].Children), []string{"A"})
	eq(t, titles(tree[1].Children), []string{"B", "C"})
	for i, n := range tree {
		if n.Position != i+1 { // Front Matter is at 0
			t.Errorf("%s at position %d, want %d", n.Title, n.Position, i+1)
		}
	}

	s := must(b.Add(KindScene, tree[0].Children[0].ID, "x"))
	if _, err := b.PromoteToPart(s.ID, true); !errors.Is(err, ErrBadKind) {
		t.Errorf("promoting a scene: %v", err)
	}
	if _, err := b.PromoteToPart(p1.ID, true); !errors.Is(err, ErrBadKind) {
		t.Errorf("promoting a part: %v", err)
	}
}

// Make It a Part with Keep them, then Make It a Chapter, gives back the
// book as it was.
func TestDemoteToChapterUndoesPromote(t *testing.T) {
	b := newBook(t)
	title := must(b.Add(KindChapter, 0, "The Case"))
	by := must(b.Add(KindScene, title.ID, "Byline"))
	must(b.Add(KindScene, title.ID, "Second"))
	c1 := must(b.Add(KindChapter, 0, "Chapter 1"))
	must(b.Add(KindScene, c1.ID, "S1"))
	must(b.Add(KindChapter, 0, "Chapter 2"))
	must(b.Add(KindPart, 0, "Later Part"))

	must(b.PromoteToPart(title.ID, true))
	c := must(b.DemoteToChapter(title.ID))
	if c.Kind != KindChapter || c.Title != "The Case" {
		t.Fatalf("demoted: %+v", c)
	}
	tree := story(b)
	eq(t, titles(tree), []string{"The Case", "Chapter 1", "Chapter 2", "Later Part"})
	eq(t, titles(tree[0].Children), []string{"Byline", "Second"})
	eq(t, titles(tree[1].Children), []string{"S1"})
	for i, n := range tree {
		if n.Position != i+1 { // Front Matter is at 0
			t.Errorf("%s at position %d, want %d", n.Title, n.Position, i+1)
		}
	}
	if n := must(b.GetScene(by.ID)); n.ParentID != title.ID {
		t.Errorf("byline is under %d, want %d", n.ParentID, title.ID)
	}
}

// A part whose first chapter has another name: its chapters move out and
// the new chapter is empty. An empty part just becomes an empty chapter.
func TestDemoteToChapter(t *testing.T) {
	b := newBook(t)
	must(b.Add(KindChapter, 0, "Prologue"))
	p := must(b.Add(KindPart, 0, "Part One"))
	a := must(b.Add(KindChapter, p.ID, "A"))
	must(b.Add(KindScene, a.ID, "a1"))
	must(b.Add(KindChapter, p.ID, "B"))
	empty := must(b.Add(KindPart, 0, "Part Two"))

	must(b.DemoteToChapter(p.ID))
	tree := story(b)
	eq(t, titles(tree), []string{"Prologue", "Part One", "A", "B", "Part Two"})
	if tree[1].Kind != KindChapter || len(tree[1].Children) != 0 {
		t.Fatalf("Part One: kind %s, %d children", tree[1].Kind, len(tree[1].Children))
	}
	eq(t, titles(tree[2].Children), []string{"a1"})

	must(b.DemoteToChapter(empty.ID))
	tree = story(b)
	if tree[4].Kind != KindChapter {
		t.Errorf("Part Two is a %s", tree[4].Kind)
	}
	if _, err := b.DemoteToChapter(a.ID); !errors.Is(err, ErrBadKind) {
		t.Errorf("demoting a chapter: %v", err)
	}
}
