// Package spelling keeps the word lists the spell checker accepts besides
// its dictionary: the author's personal list (a words.txt file, for every
// book) and a book's own list (stored in the book file by the caller). The checking itself happens in the frontend.
package spelling

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxWord is the longest word a list accepts, in characters.
const MaxWord = 100

// ErrBadWord is returned for something that can't be a word in a list:
// empty, too long, or holding spaces or control characters.
var ErrBadWord = errors.New("not a single word")

// Clean checks a word and returns it trimmed, with curly apostrophes made
// straight (the checker compares words that way).
func Clean(word string) (string, error) {
	w := strings.TrimSpace(strings.ReplaceAll(word, "’", "'"))
	if w == "" || utf8.RuneCountInString(w) > MaxWord || !utf8.ValidString(w) {
		return "", ErrBadWord
	}
	for _, r := range w {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", ErrBadWord
		}
	}
	return w, nil
}

// Parse reads a list: one word per line. Blank lines and lines that aren't
// a single word are skipped, and repeats dropped, so a list edited by hand
// can't break anything.
func Parse(text string) []string {
	seen := map[string]bool{}
	var words []string
	for _, line := range strings.Split(text, "\n") {
		w, err := Clean(line)
		if err != nil || seen[w] {
			continue
		}
		seen[w] = true
		words = append(words, w)
	}
	return words
}

// Format writes a list back: sorted (ignoring case), one word per line.
func Format(words []string) string {
	sorted := append([]string(nil), words...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := strings.ToLower(sorted[i]), strings.ToLower(sorted[j])
		if a != b {
			return a < b
		}
		return sorted[i] < sorted[j]
	})
	if len(sorted) == 0 {
		return ""
	}
	return strings.Join(sorted, "\n") + "\n"
}

// Add returns the list with word added (if it isn't there already) and
// whether it changed.
func Add(words []string, word string) ([]string, bool, error) {
	w, err := Clean(word)
	if err != nil {
		return words, false, err
	}
	for _, x := range words {
		if x == w {
			return words, false, nil
		}
	}
	return append(words, w), true, nil
}

// Load reads the list at path; a missing file is an empty list.
func Load(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(b)), nil
}

// AddToFile adds word to the list at path, making the file (and its
// folder) if needed. It is written to a temporary file first, then
// renamed, so a failed write never loses the list.
func AddToFile(path, word string) error {
	words, err := Load(path)
	if err != nil {
		return err
	}
	words, changed, err := Add(words, word)
	if err != nil || !changed {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, []byte(Format(words)), 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
