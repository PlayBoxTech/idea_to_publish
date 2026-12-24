package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSpellingWords(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))

	// With no book: the personal list only, and Add to Book is refused.
	if err := a.AddSpellingWord("Xipo", false); err != nil {
		t.Fatal(err)
	}
	if err := a.AddSpellingWord("Brumble", true); err == nil {
		t.Error("Add to Book worked with no book open")
	}
	sw, err := a.SpellingWords()
	if err != nil || !reflect.DeepEqual(sw.Personal, []string{"Xipo"}) || len(sw.Book) != 0 {
		t.Fatalf("no book: %+v %v", sw, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "words.txt")); string(b) != "Xipo\n" {
		t.Errorf("words.txt = %q", b)
	}

	// The book's own list is kept in the book, and stays with it.
	path := filepath.Join(dir, "b"+FileExt)
	info, err := a.CreateBookAt(path, "Mother", "Me")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Brumble", "Hansel’s", "Brumble"} {
		if err := a.AddSpellingWord(w, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.AddSpellingWord("two words", true); err == nil {
		t.Error("two words accepted")
	}
	a.CloseBook()
	if _, err := a.OpenBookAt(path); err != nil {
		t.Fatal(err)
	}
	defer a.CloseBook()
	sw, err = a.SpellingWords()
	if err != nil || !reflect.DeepEqual(sw.Book, []string{"Brumble", "Hansel's"}) || !reflect.DeepEqual(sw.Personal, []string{"Xipo"}) {
		t.Fatalf("after reopening: %+v %v", sw, err)
	}

	// SceneText reads a page's text; a chapter has none.
	front := info.Tree[0]
	if txt, err := a.SceneText(front.Children[1].ID); err != nil || txt == "" {
		t.Errorf("copyright page text: %q %v", txt, err)
	}
	if _, err := a.SceneText(storyOf(info.Tree)[0].ID); err == nil {
		t.Error("SceneText read a chapter")
	}
}
