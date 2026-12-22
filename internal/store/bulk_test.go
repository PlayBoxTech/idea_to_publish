package store

import (
	"errors"
	"testing"
)

func TestAddTree(t *testing.T) {
	b := newBook(t)
	tree := []*NewNode{
		{Kind: KindPart, Title: "Part One", Children: []*NewNode{
			{Kind: KindChapter, Title: "One", Children: []*NewNode{
				{Kind: KindScene, Body: "First scene."},
				{Kind: KindScene, Title: "Second", Body: "![](images/a.png) Two words."},
			}},
		}},
		{Kind: KindChapter, Title: "Loose chapter", Children: []*NewNode{{Kind: KindScene}}},
	}
	ok(t, b.AddTree(0, tree, []Image{{Name: "a.png", Mime: "image/png", Data: []byte{1, 2, 3}}}))

	got := story(b)
	eq(t, titles(got), []string{"Part One", "Loose chapter"})
	ch := got[0].Children[0]
	eq(t, titles(ch.Children), []string{"New Scene", "Second"})
	if got[0].Words != 4 {
		t.Fatalf("part words = %d, want 4", got[0].Words)
	}
	im := must(b.GetImage("a.png"))
	if im.Mime != "image/png" || len(im.Data) != 3 {
		t.Fatalf("image = %+v", im)
	}
}

func TestAddTreeIsAllOrNothing(t *testing.T) {
	b := newBook(t)
	bad := []*NewNode{
		{Kind: KindChapter, Title: "Fine", Children: []*NewNode{{Kind: KindScene}}},
		{Kind: KindScene, Title: "A scene at the top level is not allowed"},
	}
	if err := b.AddTree(0, bad, nil); !errors.Is(err, ErrBadParent) {
		t.Fatalf("err = %v, want ErrBadParent", err)
	}
	if n := len(story(b)); n != 0 {
		t.Fatalf("%d nodes added by a failed AddTree", n)
	}
	twice := []Image{{Name: "x.png", Mime: "image/png", Data: []byte{1}}, {Name: "x.png", Mime: "image/png", Data: []byte{2}}}
	if err := b.AddTree(0, nil, twice); !errors.Is(err, ErrImageName) {
		t.Fatalf("duplicate image name: err = %v", err)
	}
	if n := must(b.ImageCount()); n != 0 {
		t.Fatalf("%d images kept after a failed AddTree", n)
	}
}
