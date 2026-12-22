package store

import "testing"

func TestOptions(t *testing.T) {
	b := newBook(t)
	if o := must(b.Options()); len(o) != 0 {
		t.Fatalf("new book has options %v", o)
	}
	ok(t, b.SetOptions(map[string]string{"backup.keep": "25", "editor.formatting_marks": `"shown"`}))
	ok(t, b.SetOptions(map[string]string{"backup.keep": "30"}))
	if o := must(b.Options()); len(o) != 1 || o["backup.keep"] != "30" {
		t.Fatalf("options = %v", o)
	}
}
