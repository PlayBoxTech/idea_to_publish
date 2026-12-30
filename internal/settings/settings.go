// Package settings holds the App Options: settings that apply to every book.
// They are kept in a small JSON file in the user's config folder, next to the
// recent-books list (e.g. ~/.config/idea-to-press/settings.json on Linux,
// %AppData%\idea-to-press\settings.json on Windows). Only values that differ
// from the default are written, so a missing entry means "the default".
//
// Every option the app knows is listed in Known, with its type and default.
// A value in the file that does not fit (wrong type, unknown name) is ignored
// and the default is used, so a damaged file never stops the app.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"ideatopress/internal/dictionary"
)

// Option types.
const (
	TypeBool   = "bool"
	TypeString = "string"
	TypeInt    = "int" // a whole number from Min to Max
)

// Option names.
const (
	AuthorName          = "author.name"
	SpellingAsYouType   = "spelling.as_you_type"
	FormattingMarks     = "editor.formatting_marks"
	BackupFolder        = "backup.folder"
	BackupInterval      = "backup.interval"
	BackupOnExit        = "backup.on_exit"
	BackupKeep          = "backup.keep"
	RevisionsAutoDelete = "revisions.auto_delete"
	BooksFolder         = "books.folder"
	SpellingLanguage    = "spelling.language"
	Theme               = "appearance.theme"
)

// Themes are the choices for appearance.theme.
var Themes = []string{"system", "light", "dark"}

// RevisionAges are the choices for revisions.auto_delete: scene versions
// older than this are deleted when a book is opened (each scene's newest
// version is always kept).
var RevisionAges = []string{"never", "30d", "90d", "1y"}

// BackupIntervals are the choices for backup.interval, as Go durations
// ("off" = only on closing, if backup.on_exit is on).
var BackupIntervals = []string{"off", "10m", "15m", "30m", "1h", "2h"}

// Option describes one setting the app knows.
type Option struct {
	Name    string
	Type    string
	Default any
	Allowed []string          // for a string option: the only values it may take (none = any)
	Valid   func(string) bool // for a string option: whether a value will do (nil = any)
	Min     int               // for an int option: the smallest value allowed
	Max     int               // for an int option: the largest value allowed
	Book    bool              // a book can override it (Book Options)
}

// Known lists every option, with its type and default.
var Known = []Option{
	{Name: AuthorName, Type: TypeString, Default: ""},
	{Name: SpellingAsYouType, Type: TypeBool, Default: true, Book: true},
	// Markdown marks in the editor: hidden (like Word), shown only for the
	// formatted piece at the cursor, or always shown.
	{Name: FormattingMarks, Type: TypeString, Default: "hidden", Allowed: []string{"hidden", "cursor", "shown"}, Book: true},
	// Backups: the folder ("" = Documents/Idea to Press Backups), how often
	// a changed book is backed up while open, whether also on closing it,
	// and how many of each book's newest backups to keep (one a day for
	// the last week is kept as well).
	{Name: BackupFolder, Type: TypeString, Default: ""},
	{Name: BackupInterval, Type: TypeString, Default: "15m", Allowed: BackupIntervals, Book: true},
	{Name: BackupOnExit, Type: TypeBool, Default: true, Book: true},
	{Name: BackupKeep, Type: TypeInt, Default: 10, Min: 1, Max: 999, Book: true},
	{Name: RevisionsAutoDelete, Type: TypeString, Default: "never", Allowed: RevisionAges, Book: true},
	// Where New Book and Open start ("" = wherever the system dialog does).
	{Name: BooksFolder, Type: TypeString, Default: ""},
	// The spell checker's language: US English, or one downloaded in Tools >
	// Dictionaries. Any language code will do, installed or not: Check
	// Spelling offers to get a missing one rather than use another.
	{Name: SpellingLanguage, Type: TypeString, Default: dictionary.BuiltIn, Valid: dictionary.ValidCode, Book: true},
	// Light or dark: follow the system, or always one of them.
	{Name: Theme, Type: TypeString, Default: "system", Allowed: Themes},
}

// ErrUnknown is returned when setting an option that is not in Known.
var ErrUnknown = errors.New("unknown option")

func lookup(name string) (Option, bool) {
	for _, o := range Known {
		if o.Name == name {
			return o, true
		}
	}
	return Option{}, false
}

// fits reports whether v is a valid value for o, returning it cleaned up.
func (o Option) fits(v any) (any, bool) {
	switch o.Type {
	case TypeBool:
		b, ok := v.(bool)
		return b, ok
	case TypeString:
		s, ok := v.(string)
		s = strings.TrimSpace(s)
		if ok && len(o.Allowed) > 0 && !slices.Contains(o.Allowed, s) {
			return nil, false
		}
		if ok && o.Valid != nil && !o.Valid(s) {
			return nil, false
		}
		return s, ok
	case TypeInt:
		var n float64
		switch x := v.(type) {
		case int:
			n = float64(x)
		case float64: // JSON numbers, from the file or the page
			n = x
		default:
			return nil, false
		}
		if n != math.Trunc(n) || n < float64(o.Min) || n > float64(o.Max) {
			return nil, false
		}
		return int(n), true
	}
	return nil, false
}

// Settings is the settings file.
type Settings struct {
	mu   sync.Mutex
	file string
}

// DefaultFile is where the settings live for this user.
func DefaultFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "idea-to-press", "settings.json"), nil
}

// New uses file to store the settings. The file is created on the first Set.
func New(file string) *Settings { return &Settings{file: file} }

// All returns every known option's current value (the default when unset).
func (s *Settings) All() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := s.load()
	all := make(map[string]any, len(Known))
	for _, o := range Known {
		all[o.Name] = o.Default
		if v, ok := saved[o.Name]; ok {
			all[o.Name] = v
		}
	}
	return all
}

// Exists reports whether the settings file has been written yet (it is
// not there before the first-run wizard).
func (s *Settings) Exists() bool {
	_, err := os.Stat(s.file)
	return err == nil
}

// String returns a string option's value.
func (s *Settings) String(name string) string {
	v, _ := s.All()[name].(string)
	return v
}

// Int returns an int option's value.
func (s *Settings) Int(name string) int {
	v, _ := s.All()[name].(int)
	return v
}

// Bool returns a bool option's value.
func (s *Settings) Bool(name string) bool {
	v, _ := s.All()[name].(bool)
	return v
}

// Set changes several options at once. Nothing is saved if any value is
// unknown or of the wrong type. A value equal to the default is removed from
// the file rather than written.
func (s *Settings) Set(values map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := s.load()
	for name, v := range values {
		clean, err := Check(name, v)
		if err != nil {
			return err
		}
		if o, _ := lookup(name); clean == o.Default {
			delete(saved, name)
		} else {
			saved[name] = clean
		}
	}
	return s.save(saved)
}

// load reads the changed values, keeping only known options with valid values.
func (s *Settings) load() map[string]any {
	saved := map[string]any{}
	b, err := os.ReadFile(s.file)
	if err != nil {
		return saved
	}
	var raw map[string]any
	if json.Unmarshal(b, &raw) != nil {
		return saved // a damaged file is treated as all defaults
	}
	for name, v := range raw {
		if o, ok := lookup(name); ok {
			if clean, ok := o.fits(v); ok {
				saved[name] = clean
			}
		}
	}
	return saved
}

func (s *Settings) save(saved map[string]any) error {
	b, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	// Write to a temp file and rename, so a crash never leaves half a file.
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// BookOptions are the names of the options a book can override.
func BookOptions() []string {
	var out []string
	for _, o := range Known {
		if o.Book {
			out = append(out, o.Name)
		}
	}
	return out
}

// Check returns v cleaned up if it is a valid value for option name, or an
// error saying what is wrong.
func Check(name string, v any) (any, error) {
	o, ok := lookup(name)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknown, name)
	}
	clean, ok := o.fits(v)
	if !ok {
		if o.Type == TypeInt {
			return nil, fmt.Errorf("option %s needs a whole number from %d to %d, not %v", name, o.Min, o.Max, v)
		}
		return nil, fmt.Errorf("option %s needs a %s value, not %v", name, o.Type, v)
	}
	return clean, nil
}

// Encode turns a book option's value into the text stored in the book file.
func Encode(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// DecodeBook reads a book's stored option values, keeping only options a
// book can override with valid values; anything else is ignored, so the
// App Options apply instead and a bad row never breaks a book.
func DecodeBook(stored map[string]string) map[string]any {
	out := map[string]any{}
	for name, text := range stored {
		o, ok := lookup(name)
		if !ok || !o.Book {
			continue
		}
		var v any
		if json.Unmarshal([]byte(text), &v) != nil {
			continue
		}
		if clean, ok := o.fits(v); ok {
			out[name] = clean
		}
	}
	return out
}
