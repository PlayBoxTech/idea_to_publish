package recent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRecentList(t *testing.T) {
	dir := t.TempDir()
	l := New(filepath.Join(dir, "cfg", "recent.json"))
	if len(l.Entries()) != 0 {
		t.Fatal("new list should be empty")
	}
	book := func(name string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	a, b := book("a.itp"), book("b.itp")
	l.Add(a, "A")
	l.Add(b, "B")
	l.Add(a, "A again") // moves to the top, no duplicate
	es := l.Entries()
	if len(es) != 2 || es[0].Path != a || es[0].Title != "A again" || es[1].Path != b {
		t.Fatalf("entries = %+v", es)
	}
	if !es[0].Exists {
		t.Fatal("existing file not marked")
	}

	l.SetTitle(b, "Bee")
	os.Remove(b)
	es = l.Entries()
	if es[1].Title != "Bee" || es[1].Exists {
		t.Fatalf("after rename/delete: %+v", es[1])
	}

	l.Remove(b)
	if es = l.Entries(); len(es) != 1 {
		t.Fatalf("after Remove: %+v", es)
	}

	for i := 0; i < Max+5; i++ {
		l.Add(book(fmt.Sprintf("%d.itp", i)), "")
	}
	if n := len(l.Entries()); n != Max {
		t.Fatalf("list holds %d, want %d", n, Max)
	}

	// A damaged file starts a fresh list.
	os.WriteFile(filepath.Join(dir, "cfg", "recent.json"), []byte("{oops"), 0o644)
	if len(l.Entries()) != 0 {
		t.Fatal("damaged list should read as empty")
	}
}
