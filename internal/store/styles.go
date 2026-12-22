package store

import (
	"regexp"
	"strings"
)

// Character fonts: a text style ("Dragon speech") gives the text marked
// with it a font stored in the book. Scene Markdown marks the text with a
// Pandoc bracketed span, [Hrrrk]{.dragon-speech}, so the exports can read
// it; the class (dragon-speech) is the style's key and never changes, even
// when the style is renamed.

// Font is a font file stored in the book. Data is only filled by GetFont.
type Font struct {
	ID   int64  `json:"id"`
	Name string `json:"name"` // the file name it was added from
	Mime string `json:"mime"`
	Size int    `json:"size"`
	Data []byte `json:"-"`
}

// TextStyle is a named style with its font (FontID 0: none chosen, the
// normal font).
type TextStyle struct {
	Class  string `json:"class"`
	Name   string `json:"name"`
	FontID int64  `json:"fontId"`
}

// ClassPattern is what a style's class may hold.
var ClassPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// spanPattern finds the span of a class in scene Markdown; the text inside
// is $1. Brackets inside a span are not allowed (the editor writes none).
func spanPattern(class string) *regexp.Regexp {
	return regexp.MustCompile(`\[([^\[\]\n]*)\]\{\.` + regexp.QuoteMeta(class) + `\}`)
}

// AddFont stores a font file and returns it (without its data).
func (b *Book) AddFont(name, mime string, data []byte) (*Font, error) {
	res, err := b.db.Exec(`INSERT INTO fonts(name, mime, data, created) VALUES(?, ?, ?, ?)`, name, mime, data, now())
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Font{ID: id, Name: name, Mime: mime, Size: len(data)}, nil
}

// Fonts lists the book's fonts, without their data.
func (b *Book) Fonts() ([]Font, error) {
	rows, err := b.db.Query(`SELECT id, name, mime, length(data) FROM fonts ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Font{}
	for rows.Next() {
		var f Font
		if err := rows.Scan(&f.ID, &f.Name, &f.Mime, &f.Size); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetFont returns a font with its data.
func (b *Book) GetFont(id int64) (*Font, error) {
	f := &Font{ID: id}
	err := b.db.QueryRow(`SELECT name, mime, data FROM fonts WHERE id = ?`, id).Scan(&f.Name, &f.Mime, &f.Data)
	if err != nil {
		return nil, ErrNotFound
	}
	f.Size = len(f.Data)
	return f, nil
}

// TextStyles lists the book's text styles in their order.
func (b *Book) TextStyles() ([]TextStyle, error) {
	rows, err := b.db.Query(`SELECT class, name, COALESCE(font_id, 0) FROM text_styles ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TextStyle{}
	for rows.Next() {
		var s TextStyle
		if err := rows.Scan(&s.Class, &s.Name, &s.FontID); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// StyleUses counts the spans of class in every scene.
func (b *Book) StyleUses(class string) (int, error) {
	re := spanPattern(class)
	rows, err := b.db.Query(`SELECT body FROM nodes WHERE kind IN ('scene', 'page') AND instr(body, ?) > 0`, "{."+class+"}")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return 0, err
		}
		n += len(re.FindAllStringIndex(body, -1))
	}
	return n, rows.Err()
}

// SetTextStyles replaces the book's text styles with styles, in one step.
// A style left out is deleted, and its spans are taken out of every scene
// (the text stays, in the normal font). Fonts no style uses any more are
// deleted. Classes must be valid and unique.
func (b *Book) SetTextStyles(styles []TextStyle) (changed []int64, err error) {
	seen := map[string]bool{}
	for _, s := range styles {
		if !ClassPattern.MatchString(s.Class) || seen[s.Class] {
			return nil, ErrBadStyle
		}
		seen[s.Class] = true
	}
	old, err := b.TextStyles()
	if err != nil {
		return nil, err
	}
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Take the spans of deleted styles out of the scenes.
	for _, s := range old {
		if seen[s.Class] {
			continue
		}
		re := spanPattern(s.Class)
		rows, err := tx.Query(`SELECT id, body FROM nodes WHERE kind IN ('scene', 'page') AND instr(body, ?) > 0`, "{."+s.Class+"}")
		if err != nil {
			return nil, err
		}
		type scene struct {
			id   int64
			body string
		}
		var hits []scene
		for rows.Next() {
			var sc scene
			if err := rows.Scan(&sc.id, &sc.body); err != nil {
				rows.Close()
				return nil, err
			}
			hits = append(hits, sc)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, sc := range hits {
			body := re.ReplaceAllString(sc.body, "$1")
			if body == sc.body {
				continue
			}
			if _, err := tx.Exec(`UPDATE nodes SET body = ?, modified = ? WHERE id = ?`, body, now(), sc.id); err != nil {
				return nil, err
			}
			changed = append(changed, sc.id)
		}
	}

	if _, err := tx.Exec(`DELETE FROM text_styles`); err != nil {
		return nil, err
	}
	for i, s := range styles {
		var font any
		if s.FontID != 0 {
			font = s.FontID
		}
		if _, err := tx.Exec(`INSERT INTO text_styles(class, name, font_id, position) VALUES(?, ?, ?, ?)`,
			s.Class, strings.TrimSpace(s.Name), font, i); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM fonts WHERE id NOT IN (SELECT font_id FROM text_styles WHERE font_id IS NOT NULL)`); err != nil {
		return nil, err
	}
	return changed, tx.Commit()
}
