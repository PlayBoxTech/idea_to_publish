package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func newBook(t *testing.T) *Book {
	t.Helper()
	b, err := Create(filepath.Join(t.TempDir(), "test.sqlite"), Meta{Title: "T", Author: "A"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b
}

// must panics on error, which fails the running test with a stack trace.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func titles(nodes []*Node) []string {
	var s []string
	for _, n := range nodes {
		s = append(s, n.Title)
	}
	return s
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestCreateOpenRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.sqlite")
	b := must(Create(path, Meta{Title: "My Book", Author: "Me"}))
	part := must(b.Add(KindPart, 0, "Part One"))
	ch := must(b.Add(KindChapter, part.ID, "Chapter 1"))
	sc := must(b.Add(KindScene, ch.ID, ""))
	text := "# Heading\n\nIt was a *dark* night.\n"
	if err := b.SetSceneText(sc.ID, text); err != nil {
		t.Fatal(err)
	}
	b.Close()

	if _, err := Create(path, Meta{}); err == nil {
		t.Fatal("Create over an existing file should fail")
	}

	b = must(Open(path))
	defer b.Close()
	m := must(b.Meta())
	if m.Title != "My Book" || m.Author != "Me" {
		t.Fatalf("meta = %+v", m)
	}
	got := must(b.GetScene(sc.ID))
	if got.Body != text {
		t.Fatalf("body = %q", got.Body)
	}
	if got.Title != "New Scene" {
		t.Fatalf("default title = %q", got.Title)
	}
	tree := story(b)
	if len(tree) != 1 || len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 {
		t.Fatalf("tree shape wrong")
	}
	if tree[0].Words != 6 {
		t.Fatalf("part words = %d, want 6", tree[0].Words)
	}
}

func TestKindRules(t *testing.T) {
	b := newBook(t)
	part := must(b.Add(KindPart, 0, "P"))
	ch := must(b.Add(KindChapter, 0, "Top chapter")) // parts are optional
	sc := must(b.Add(KindScene, ch.ID, "S"))

	cases := []struct {
		kind   string
		parent int64
	}{
		{KindScene, 0},       // scene at top level
		{KindScene, part.ID}, // scene directly in a part
		{KindPart, part.ID},  // part in a part
		{KindChapter, ch.ID}, // chapter in a chapter
		{KindChapter, sc.ID}, // anything in a scene
		{KindPart, ch.ID},    // part in a chapter
	}
	for _, c := range cases {
		if _, err := b.Add(c.kind, c.parent, ""); !errors.Is(err, ErrBadParent) {
			t.Errorf("Add(%s under %d) err = %v, want ErrBadParent", c.kind, c.parent, err)
		}
	}
	if _, err := b.Add("note", 0, ""); !errors.Is(err, ErrBadKind) {
		t.Errorf("bad kind err = %v", err)
	}
	if err := b.MoveTo(sc.ID, 0, -1); !errors.Is(err, ErrBadParent) {
		t.Errorf("MoveTo scene to top err = %v", err)
	}
	if _, err := b.GetScene(ch.ID); !errors.Is(err, ErrNotScene) {
		t.Errorf("GetScene(chapter) err = %v", err)
	}
	if err := b.SetSceneText(ch.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetSceneText(chapter) err = %v", err)
	}
}

func TestMoveAndDelete(t *testing.T) {
	b := newBook(t)
	a := must(b.Add(KindChapter, 0, "A"))
	bb := must(b.Add(KindChapter, 0, "B"))
	c := must(b.Add(KindChapter, 0, "C"))

	ok(t, b.MoveBy(c.ID, -1))
	eq(t, titles(story(b)), []string{"A", "C", "B"})
	ok(t, b.MoveBy(a.ID, -1)) // already first
	eq(t, titles(story(b)), []string{"A", "C", "B"})
	ok(t, b.MoveBy(a.ID, 5)) // clamps to last
	eq(t, titles(story(b)), []string{"C", "B", "A"})

	part := must(b.Add(KindPart, 0, "P"))
	ok(t, b.MoveTo(bb.ID, part.ID, -1))
	ok(t, b.MoveTo(a.ID, part.ID, 0))
	tree := story(b)
	eq(t, titles(tree), []string{"C", "P"})
	eq(t, titles(tree[1].Children), []string{"A", "B"})

	// Move within the same parent.
	ok(t, b.MoveTo(a.ID, part.ID, 1))
	eq(t, titles(story(b)[1].Children), []string{"B", "A"})

	sc := must(b.Add(KindScene, a.ID, "S"))
	ok(t, b.Delete(part.ID)) // cascades to chapters and scenes
	eq(t, titles(story(b)), []string{"C"})
	if _, err := b.GetScene(sc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("scene should be gone, err = %v", err)
	}
	if story(b)[0].Position != 1 { // after Front Matter
		t.Fatal("positions not renumbered after delete")
	}
}

func TestSaveCopy(t *testing.T) {
	b := newBook(t)
	ch := must(b.Add(KindChapter, 0, "C"))
	sc := must(b.Add(KindScene, ch.ID, "S"))
	ok(t, b.SetSceneText(sc.ID, "hello world"))
	dst := filepath.Join(t.TempDir(), "copy.sqlite")
	ok(t, b.SaveCopy(dst))
	c := must(Open(dst))
	defer c.Close()
	if s := must(c.GetScene(sc.ID)); s.Body != "hello world" {
		t.Fatalf("copy body = %q", s.Body)
	}
}

func TestCountWords(t *testing.T) {
	if n := CountWords("# Title\n\n- one *two*\n\n---\n"); n != 3 {
		t.Fatalf("CountWords = %d, want 3", n)
	}
	if n := CountWords("![a picture](images/a.png) He ran.[^1]\n\n[^1]: Fast."); n != 3 {
		t.Fatalf("CountWords with image and footnote = %d, want 3", n)
	}
	if n := CountWords("::: center\nThe End\n:::\n\n::: {.right}\nShe said.\n:::"); n != 4 {
		t.Fatalf("CountWords with aligned blocks = %d, want 4", n)
	}
}

func TestClosedRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.itp")
	b := must(Create(path, Meta{Title: "T"}))
	if got := must(b.Closed()); len(got) != 0 {
		t.Fatalf("new book has closed rows %v", got)
	}
	ch1 := must(b.Add(KindChapter, 0, ""))
	ch2 := must(b.Add(KindChapter, 0, ""))
	ok(t, b.SetClosed([]int64{ch1.ID, ch2.ID}))
	ok(t, b.Delete(ch2.ID))
	b.Close()

	b = must(Open(path))
	defer b.Close()
	got := must(b.Closed())
	if len(got) != 1 || got[0] != ch1.ID {
		t.Fatalf("closed after reopen = %v, want [%d] (deleted chapter left out)", got, ch1.ID)
	}
}

// story is the book's tree without the Front Matter and Back Matter
// folders every book has.
func story(b *Book) []*Node {
	var out []*Node
	for _, n := range must(b.Tree()) {
		if !IsMatter(n.Kind) {
			out = append(out, n)
		}
	}
	return out
}
