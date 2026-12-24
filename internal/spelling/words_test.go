package spelling

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestClean(t *testing.T) {
	good := map[string]string{
		"  Xipo ":  "Xipo",
		"Hansel’s": "Hansel's",
		"naïve":    "naïve",
	}
	for in, want := range good {
		got, err := Clean(in)
		if err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "two words", "tab\there", "a\x00b", string(make([]rune, MaxWord+1))} {
		if _, err := Clean(bad); err == nil {
			t.Errorf("Clean(%q) accepted", bad)
		}
	}
}

func TestParseAndFormat(t *testing.T) {
	got := Parse("zed\n\nXipo\nnot a word\nXipo\r\napple\n")
	want := []string{"zed", "Xipo", "apple"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse = %q, want %q", got, want)
	}
	if f := Format(got); f != "apple\nXipo\nzed\n" {
		t.Errorf("Format = %q", f)
	}
	if Format(nil) != "" {
		t.Error("empty list should format as nothing")
	}
}

func TestAdd(t *testing.T) {
	words, changed, err := Add([]string{"Xipo"}, "Xipo")
	if err != nil || changed || len(words) != 1 {
		t.Errorf("adding a word already there: %q %v %v", words, changed, err)
	}
	words, changed, err = Add(words, "xipo") // case matters
	if err != nil || !changed || len(words) != 2 {
		t.Errorf("adding another case: %q %v %v", words, changed, err)
	}
	if _, _, err := Add(words, "two words"); err == nil {
		t.Error("two words accepted")
	}
}

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "words.txt")
	words, err := Load(path)
	if err != nil || len(words) != 0 {
		t.Fatalf("missing file: %q %v", words, err)
	}
	for _, w := range []string{"Xipo", "Brumble", "Xipo"} {
		if err := AddToFile(path, w); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	if string(b) != "Brumble\nXipo\n" {
		t.Errorf("file = %q", b)
	}
	if err := AddToFile(path, "bad word"); err == nil {
		t.Error("bad word accepted")
	}
	if _, err := os.Stat(path + ".new"); err == nil {
		t.Error("temporary file left behind")
	}
}
