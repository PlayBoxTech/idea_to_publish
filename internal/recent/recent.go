// Package recent remembers the books opened most recently, so they can be
// reopened without searching for the file. The list is a small JSON file in
// the user's config folder (e.g. ~/.config/idea-to-press/recent.json on
// Linux, %AppData%\idea-to-press\recent.json on Windows).
package recent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Max is how many books the list keeps.
const Max = 10

// Entry is one remembered book.
type Entry struct {
	Path   string    `json:"path"`
	Title  string    `json:"title"`
	Opened time.Time `json:"opened"`
	Exists bool      `json:"exists"` // filled in by List, not stored
}

// List is the recent-books file.
type List struct {
	mu   sync.Mutex
	file string
}

// DefaultFile is where the list lives for this user.
func DefaultFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "idea-to-press", "recent.json"), nil
}

// New uses file to store the list. The file is created on the first Add.
func New(file string) *List { return &List{file: file} }

// Entries returns the books, most recent first, marking ones whose file is gone.
func (l *List) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	es := l.load()
	for i := range es {
		_, err := os.Stat(es[i].Path)
		es[i].Exists = err == nil
	}
	return es
}

// Add puts path at the top of the list (or moves it there).
func (l *List) Add(path, title string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	path = clean(path)
	es := []Entry{{Path: path, Title: title, Opened: time.Now()}}
	for _, e := range l.load() {
		if !same(e.Path, path) {
			es = append(es, e)
		}
	}
	if len(es) > Max {
		es = es[:Max]
	}
	return l.save(es)
}

// SetTitle updates the remembered title of path, if it is in the list.
func (l *List) SetTitle(path, title string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	path = clean(path)
	es := l.load()
	for i := range es {
		if same(es[i].Path, path) {
			if es[i].Title == title {
				return nil
			}
			es[i].Title = title
			return l.save(es)
		}
	}
	return nil
}

// Remove takes path off the list. The book file itself is not touched.
func (l *List) Remove(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	path = clean(path)
	var es []Entry
	for _, e := range l.load() {
		if !same(e.Path, path) {
			es = append(es, e)
		}
	}
	return l.save(es)
}

func (l *List) load() []Entry {
	b, err := os.ReadFile(l.file)
	if err != nil {
		return []Entry{}
	}
	var es []Entry
	if json.Unmarshal(b, &es) != nil {
		return []Entry{} // a damaged list is simply started again
	}
	return es
}

func (l *List) save(es []Entry) error {
	if es == nil {
		es = []Entry{}
	}
	for i := range es {
		es[i].Exists = false
	}
	b, err := json.MarshalIndent(es, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.file), 0o755); err != nil {
		return err
	}
	// Write to a temp file and rename, so a crash never leaves half a file.
	tmp := l.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func clean(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// same compares paths; Windows paths are not case-sensitive.
func same(a, b string) bool {
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}
