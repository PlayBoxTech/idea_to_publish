package main

import (
	"path/filepath"
	"testing"

	"ideatopress/internal/store"
)

func TestNewBookHasStarterChapterAndScene(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	info, err := a.CreateBookAt(filepath.Join(dir, "b"+FileExt), "Mother", "Me")
	if err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	if len(storyOf(info.Tree)) != 1 || storyOf(info.Tree)[0].Kind != "chapter" || storyOf(info.Tree)[0].Title != "Chapter 1" {
		t.Fatalf("want one top-level Chapter 1, got %+v", info.Tree)
	}
	sc := storyOf(info.Tree)[0].Children
	if len(sc) != 1 || sc[0].Kind != "scene" || sc[0].Title != "Scene 1" {
		t.Fatalf("want Scene 1 in the chapter, got %+v", sc)
	}
	// Front Matter first, holding a Title page and a Copyright page; Back
	// Matter last and empty.
	front, back := info.Tree[0], info.Tree[len(info.Tree)-1]
	if front.Kind != store.KindFront || back.Kind != store.KindBack || len(back.Children) != 0 ||
		len(front.Children) != 2 || front.Children[0].Title != "Title Page" || front.Children[1].Title != "Copyright" {
		t.Fatalf("matter folders: %+v / %+v", front, back)
	}
	if p, _ := a.GetScene(front.Children[1].ID); p == nil || p.Body == "" {
		t.Fatal("empty copyright page")
	}
}

func TestOpenedBooksAreRemembered(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	path := filepath.Join(dir, "Mother"+FileExt)
	if _, err := a.CreateBookAt(path, "Mother", "Me"); err != nil {
		t.Fatal(err)
	}
	a.CloseBook()
	es := a.RecentBooks()
	if len(es) != 1 || es[0].Path != path || es[0].Title != "Mother" || !es[0].Exists {
		t.Fatalf("recent = %+v", es)
	}
	if _, err := a.OpenBookAt(es[0].Path); err != nil {
		t.Fatal(err)
	}
	a.CloseBook()
	a.ForgetRecent(path)
	if len(a.RecentBooks()) != 0 {
		t.Fatal("ForgetRecent did not remove the book")
	}
}

func TestAppOptionsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	if err := a.SetAppOptions(map[string]any{"author.name": "Jane Doe", "spelling.as_you_type": false}); err != nil {
		t.Fatal(err)
	}
	// A fresh App reads the same file, as after a restart.
	b := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	opts := b.AppOptions()
	if opts["author.name"] != "Jane Doe" || opts["spelling.as_you_type"] != false {
		t.Fatalf("options after restart = %v", opts)
	}
}

// storyOf is a book's tree without its Front Matter and Back Matter.
func storyOf(tree []*store.Node) []*store.Node {
	var out []*store.Node
	for _, n := range tree {
		if !store.IsMatter(n.Kind) {
			out = append(out, n)
		}
	}
	return out
}
