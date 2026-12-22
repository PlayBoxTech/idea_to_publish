package store

import (
	"path/filepath"
	"testing"
)

func TestTextStyles(t *testing.T) {
	b, err := Create(filepath.Join(t.TempDir(), "s.itp"), Meta{Title: "S"})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ch, _ := b.Add(KindChapter, 0, "One")
	sc, _ := b.Add(KindScene, ch.ID, "A")
	text := "The dragon said [Hrrrk **now**]{.dragon} and [Bzz]{.alien}, then [Grr]{.dragon}.\n"
	if err := b.SetSceneText(sc.ID, text); err != nil {
		t.Fatal(err)
	}

	f, err := b.AddFont("Draco.ttf", "font/ttf", []byte{0, 1, 0, 0, 9})
	if err != nil {
		t.Fatal(err)
	}
	unused, _ := b.AddFont("Spare.otf", "font/otf", []byte("OTTO"))
	if _, err := b.SetTextStyles([]TextStyle{{Class: "dragon", Name: "Dragon", FontID: f.ID}, {Class: "alien", Name: "Alien"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetFont(unused.ID); err != ErrNotFound {
		t.Errorf("a font no style uses should be deleted, got %v", err)
	}
	got, _ := b.TextStyles()
	if len(got) != 2 || got[0].Class != "dragon" || got[0].FontID != f.ID || got[1].FontID != 0 {
		t.Fatalf("styles = %+v", got)
	}
	if n, _ := b.StyleUses("dragon"); n != 2 {
		t.Errorf("dragon used %d times, want 2", n)
	}

	// Deleting a style takes its spans out; the text stays.
	changed, err := b.SetTextStyles([]TextStyle{{Class: "alien", Name: "Alien"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != sc.ID {
		t.Errorf("changed = %v", changed)
	}
	n, _ := b.GetScene(sc.ID)
	want := "The dragon said Hrrrk **now** and [Bzz]{.alien}, then Grr.\n"
	if n.Body != want {
		t.Errorf("body = %q, want %q", n.Body, want)
	}
	if _, err := b.GetFont(f.ID); err != ErrNotFound {
		t.Errorf("the deleted style's font should go too")
	}

	if _, err := b.SetTextStyles([]TextStyle{{Class: "a", Name: "A"}, {Class: "a", Name: "B"}}); err != ErrBadStyle {
		t.Errorf("same class twice: %v", err)
	}
	if _, err := b.SetTextStyles([]TextStyle{{Class: "Bad Class", Name: "A"}}); err != ErrBadStyle {
		t.Errorf("bad class: %v", err)
	}
}

func TestCountWordsSkipsSpans(t *testing.T) {
	if n := CountWords("He said [Hrrrk grr]{.dragon-speech} loudly."); n != 5 {
		t.Errorf("CountWords = %d, want 5", n)
	}
}

func TestCountWordsSpanPunctuation(t *testing.T) {
	if n := CountWords("[Hrrrk, little **thief**]{.dragon-speech}, it said: [Bzzt]{.alien}."); n != 6 {
		t.Errorf("CountWords = %d, want 6", n)
	}
}
