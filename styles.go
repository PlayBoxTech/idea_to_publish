package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/store"
)

// Character fonts (Book Options → Fonts): text styles such as "Dragon
// speech", each with a font file stored in the book. See internal/store
// styles.go for how scene Markdown marks the text.

// maxFontSize is the largest font file accepted (a full CJK font is ~20 MB).
const maxFontSize = 30 << 20

// FontsInfo is what the Fonts tab shows.
type FontsInfo struct {
	Styles []store.TextStyle `json:"styles"`
	Fonts  []store.Font      `json:"fonts"`
}

// TextStyles returns the open book's text styles and fonts.
func (a *App) TextStyles() (*FontsInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	styles, err := a.book.TextStyles()
	if err != nil {
		return nil, err
	}
	fonts, err := a.book.Fonts()
	if err != nil {
		return nil, err
	}
	return &FontsInfo{Styles: styles, Fonts: fonts}, nil
}

// fontMime says what kind of font file data is, from its first bytes
// ("" if it is not one a page can use).
func fontMime(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0, 1, 0, 0}), bytes.HasPrefix(data, []byte("true")):
		return "font/ttf"
	case bytes.HasPrefix(data, []byte("OTTO")):
		return "font/otf"
	case bytes.HasPrefix(data, []byte("wOFF")):
		return "font/woff"
	case bytes.HasPrefix(data, []byte("wOF2")):
		return "font/woff2"
	}
	return ""
}

// ChooseFontFile asks for a font file and stores it in the open book (it is
// deleted again when Book Options is saved with no style using it). nil
// means the user cancelled.
func (a *App) ChooseFontFile() (*store.Font, error) {
	a.mu.Lock()
	open := a.book != nil
	a.mu.Unlock()
	if !open {
		return nil, errNoBook
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Add a font file",
		Filters: []runtime.FileFilter{
			{DisplayName: "Fonts (*.ttf, *.otf, *.woff, *.woff2)", Pattern: "*.ttf;*.otf;*.woff;*.woff2"},
			{DisplayName: "All files", Pattern: "*"},
		},
	})
	if err != nil || path == "" {
		return nil, err
	}
	return a.AddFontFile(path)
}

// AddFontFile stores the font file at path in the open book.
func (a *App) AddFontFile(path string) (*store.Font, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFontSize {
		return nil, fmt.Errorf("%s is too big for a font (%d MB; the most is %d MB)",
			filepath.Base(path), info.Size()>>20, maxFontSize>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	mime := fontMime(data)
	if mime == "" {
		return nil, fmt.Errorf("%s is not a font file this app can use (TrueType .ttf, OpenType .otf, .woff or .woff2)", filepath.Base(path))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	return a.book.AddFont(filepath.Base(path), mime, data)
}

// TextStyleUses counts how many times a style is used in the book's scenes.
func (a *App) TextStyleUses(class string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return 0, errNoBook
	}
	return a.book.StyleUses(class)
}

var notClassChars = regexp.MustCompile(`[^a-z0-9]+`)

// classFor makes the class (the key in scene Markdown) for a new style
// from its name: "Dragon speech" → dragon-speech, made unique with -2, -3.
func classFor(name string, taken map[string]bool) string {
	base := strings.Trim(notClassChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "style"
	}
	c := base
	for i := 2; taken[c]; i++ {
		c = fmt.Sprintf("%s-%d", base, i)
	}
	taken[c] = true
	return c
}

// SetTextStyles replaces the open book's text styles. A style with no
// class is new and gets one from its name; a style left out is deleted
// and its text goes back to the normal font. It returns the styles as
// saved, and the scenes whose text changed (deleted styles taken out).
func (a *App) SetTextStyles(styles []store.TextStyle) (*SavedStyles, error) {
	names := map[string]bool{}
	taken := map[string]bool{}
	for i, s := range styles {
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			return nil, errors.New("every character needs a name")
		}
		key := strings.ToLower(s.Name)
		if names[key] {
			return nil, fmt.Errorf("two characters are called %q", s.Name)
		}
		names[key] = true
		if s.Class != "" {
			if !store.ClassPattern.MatchString(s.Class) || taken[s.Class] {
				return nil, store.ErrBadStyle
			}
			taken[s.Class] = true
		}
		styles[i] = s
	}
	for i := range styles {
		if styles[i].Class == "" {
			styles[i].Class = classFor(styles[i].Name, taken)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	changed, err := a.book.SetTextStyles(styles)
	if err != nil {
		return nil, err
	}
	if changed == nil {
		changed = []int64{}
	}
	return &SavedStyles{Styles: styles, Changed: changed}, nil
}

// SavedStyles is SetTextStyles' result.
type SavedStyles struct {
	Styles  []store.TextStyle `json:"styles"`
	Changed []int64           `json:"changed"` // scenes whose text changed
}
