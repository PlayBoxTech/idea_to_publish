package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsWithNoFile(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "settings.json"))
	if got := s.String(AuthorName); got != "" {
		t.Fatalf("author = %q, want empty", got)
	}
	if !s.Bool(SpellingAsYouType) {
		t.Fatal("spell check as you type should default to on")
	}
}

func TestSetKeepsOnlyChangedValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "settings.json")
	s := New(file)
	if err := s.Set(map[string]any{AuthorName: "  Jane Doe ", SpellingAsYouType: false}); err != nil {
		t.Fatal(err)
	}
	if got := s.String(AuthorName); got != "Jane Doe" {
		t.Fatalf("author = %q, want trimmed Jane Doe", got)
	}
	if s.Bool(SpellingAsYouType) {
		t.Fatal("spell check should now be off")
	}

	// Back to the defaults: the file keeps nothing.
	if err := s.Set(map[string]any{AuthorName: "", SpellingAsYouType: true}); err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	b, _ := os.ReadFile(file)
	if err := json.Unmarshal(b, &onDisk); err != nil {
		t.Fatal(err)
	}
	if len(onDisk) != 0 {
		t.Fatalf("file should hold no values, holds %v", onDisk)
	}
}

func TestSetRejectsBadValuesAndSavesNothing(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "settings.json"))
	err := s.Set(map[string]any{AuthorName: "Jane", "no.such": 1})
	if !errors.Is(err, ErrUnknown) {
		t.Fatalf("want ErrUnknown, got %v", err)
	}
	if err := s.Set(map[string]any{AuthorName: "Jane", SpellingAsYouType: "yes"}); err == nil {
		t.Fatal("a string for a bool option should be refused")
	}
	if got := s.String(AuthorName); got != "" {
		t.Fatalf("nothing should have been saved, author = %q", got)
	}
}

func TestBadFileValuesFallBackToDefaults(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"author.name": 42, "spelling.as_you_type": false, "old.option": "x"}`), 0o644)
	s := New(file)
	if got := s.String(AuthorName); got != "" {
		t.Fatalf("a number for the author should be ignored, got %q", got)
	}
	if s.Bool(SpellingAsYouType) {
		t.Fatal("the valid spelling value should be used")
	}

	os.WriteFile(file, []byte(`not json`), 0o644)
	if !s.Bool(SpellingAsYouType) {
		t.Fatal("a damaged file should mean all defaults")
	}
}

func TestAllowedValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	s := New(file)
	if got := s.String(FormattingMarks); got != "hidden" {
		t.Fatalf("default formatting marks = %q, want hidden", got)
	}
	if err := s.Set(map[string]any{FormattingMarks: "sometimes"}); err == nil {
		t.Fatal("a value not in Allowed should be refused")
	}
	if err := s.Set(map[string]any{FormattingMarks: "cursor"}); err != nil {
		t.Fatal(err)
	}
	if got := s.String(FormattingMarks); got != "cursor" {
		t.Fatalf("formatting marks = %q, want cursor", got)
	}
	os.WriteFile(file, []byte(`{"editor.formatting_marks": "blink"}`), 0o644)
	if got := s.String(FormattingMarks); got != "hidden" {
		t.Fatalf("a bad value in the file should fall back to the default, got %q", got)
	}
}

func TestIntOption(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	s := New(file)
	if s.Int(BackupKeep) != 10 {
		t.Fatalf("default keep = %d", s.Int(BackupKeep))
	}
	if err := s.Set(map[string]any{BackupKeep: float64(75)}); err != nil {
		t.Fatal(err)
	}
	if New(file).Int(BackupKeep) != 75 {
		t.Fatal("75 not kept")
	}
	for _, bad := range []any{0, 1000, 2.5, "20"} {
		if err := s.Set(map[string]any{BackupKeep: bad}); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	os.WriteFile(file, []byte(`{"backup.keep": "20"}`), 0o644) // from an earlier build
	if New(file).Int(BackupKeep) != 10 {
		t.Fatal("a value of the wrong type should fall back to the default")
	}
}

func TestBookValues(t *testing.T) {
	got := DecodeBook(map[string]string{
		BackupKeep:      "25",
		FormattingMarks: `"shown"`,
		BackupInterval:  `"2w"`,     // not allowed: ignored
		AuthorName:      `"Jane"`,   // not a book option: ignored
		BackupOnExit:    "not json", // ignored
		"nonsense":      "1",
	})
	if len(got) != 2 || got[BackupKeep] != 25 || got[FormattingMarks] != "shown" {
		t.Fatalf("DecodeBook = %v", got)
	}
	if Encode(false) != "false" || Encode("15m") != `"15m"` || Encode(10) != "10" {
		t.Fatal("Encode")
	}
	if _, err := Check(BackupKeep, 0.0); err == nil {
		t.Fatal("keep 0 accepted")
	}
	for _, n := range BookOptions() {
		if n == AuthorName || n == BackupFolder {
			t.Fatalf("%s should be app-wide only", n)
		}
	}
}
