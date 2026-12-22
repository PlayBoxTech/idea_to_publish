package store

import "testing"

func TestSplitAndJoinScenes(t *testing.T) {
	b := newBook(t)
	ch := must(b.Add(KindChapter, 0, "One"))
	s1 := must(b.Add(KindScene, ch.ID, "First"))
	s3 := must(b.Add(KindScene, ch.ID, "Last"))
	ok(t, b.SetSceneText(s1.ID, "Before the break."))

	s2 := must(b.SplitScene(s1.ID, "Before the break.", "After — ünïcode 😀 text."))
	tree := story(b)
	eq(t, titles(tree[0].Children), []string{"First", "New Scene", "Last"})
	if got := must(b.GetScene(s1.ID)).Body; got != "Before the break." {
		t.Fatalf("first = %q", got)
	}
	if s2.Body != "After — ünïcode 😀 text." || s2.Words == 0 {
		t.Fatalf("new scene = %q, %d words", s2.Body, s2.Words)
	}
	_ = s3

	ok(t, b.JoinScenes(s1.ID, s2.ID, "Before the break. After."))
	if joined := must(b.GetScene(s1.ID)).Body; joined != "Before the break. After." {
		t.Fatalf("joined = %q", joined)
	}
	tree = story(b)
	eq(t, titles(tree[0].Children), []string{"First", "Last"})
	if _, err := b.SplitScene(ch.ID, "", ""); err != ErrNotScene {
		t.Fatalf("splitting a chapter: err = %v", err)
	}
}
