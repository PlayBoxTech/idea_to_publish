package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBookArg(t *testing.T) {
	// Resolved, since on macOS the temp folder (/var/...) is a link to
	// /private/var/..., which is what the working folder reads as below.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(dir, "My Book.itp")
	old := filepath.Join(dir, "old.SQLITE")
	other := filepath.Join(dir, "notes.txt")
	for _, p := range []string{book, old, other} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{book}, book},
		{[]string{"--some-flag", other, book}, book},
		{[]string{"file://" + book}, book},
		{[]string{old}, old},
		{[]string{other}, ""},
		{[]string{filepath.Join(dir, "missing.itp")}, ""},
		{[]string{dir + ".itp"}, ""},
	}
	for _, c := range cases {
		if got := bookArg(c.args); got != c.want {
			t.Errorf("bookArg(%q) = %q, want %q", c.args, got, c.want)
		}
	}

	// A relative path becomes a full one.
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	args := []string{"--x", "My Book.itp"}
	absArgs(args)
	if args[0] != "--x" || args[1] != book {
		t.Errorf("absArgs: %q", args)
	}
}

// A book macOS sends before the page has asked for StartFile waits there;
// after that, StartFile is empty and the book goes to the page instead.
func TestFileOpened(t *testing.T) {
	dir := t.TempDir()
	book := filepath.Join(dir, "Mac Book.itp")
	if err := os.WriteFile(book, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	a.fileOpened(filepath.Join(dir, "notes.txt"))
	a.fileOpened(book)
	if got := a.StartFile(); got != book {
		t.Fatalf("StartFile() = %q, want %q", got, book)
	}
	a.fileOpened(book) // no ctx in a test: nothing to send to
	if got := a.StartFile(); got != "" {
		t.Errorf("StartFile() after the page asked = %q, want empty", got)
	}
}
