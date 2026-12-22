package store

import (
	"errors"
	"testing"
)

func TestPublishHelpers(t *testing.T) {
	b := newBook(t)
	ok(t, b.SetMetaValue(EpubSettingsKey, `{"a":1}`))
	if v := must(b.MetaValue(EpubSettingsKey)); v != `{"a":1}` {
		t.Fatalf("meta %q", v)
	}
	if v := must(b.MetaValue("nothing")); v != "" {
		t.Fatalf("unset meta %q", v)
	}

	n1 := must(b.AddImage("cover.jpg", "image/jpeg", []byte("1")))
	n2 := must(b.AddImage("cover.jpg", "image/jpeg", []byte("2")))
	if n1 != "cover.jpg" || n2 != "cover-2.jpg" {
		t.Fatalf("names %q %q", n1, n2)
	}
	names := must(b.ImageNames())
	if !names["cover.jpg"] || !names["cover-2.jpg"] || len(names) != 2 {
		t.Fatalf("image names %v", names)
	}

	c := must(b.Add(KindChapter, 0, "C"))
	s := must(b.Add(KindScene, c.ID, "S"))
	ok(t, b.SetSceneText(s.ID, "Look: ![](images/cover-2.jpg)"))
	if err := b.DeleteImage("cover-2.jpg"); !errors.Is(err, ErrImageUsed) {
		t.Fatalf("deleting a used picture: %v", err)
	}
	ok(t, b.DeleteImage("cover.jpg"))
	if _, err := b.GetImage("cover.jpg"); err == nil {
		t.Fatal("picture not deleted")
	}
	bodies := must(b.SceneBodies())
	if bodies[s.ID] != "Look: ![](images/cover-2.jpg)" || len(bodies) != 1 {
		t.Fatalf("bodies %v", bodies)
	}
}
