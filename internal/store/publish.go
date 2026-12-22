package store

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// Publishing settings (the ePub export's) are kept in the meta table as
// JSON under these keys, so no schema change is needed.
const (
	EpubSettingsKey = "epub.settings"
	EpubIDKey       = "epub.identifier" // a UUID URN made once, so readers know the book again
)

// MetaValue reads a meta key ("" if not set).
func (b *Book) MetaValue(key string) (string, error) { return b.getMeta(key) }

// SetMetaValue writes a meta key.
func (b *Book) SetMetaValue(key, value string) error { return b.setMeta(key, value) }

// SceneBodies returns every scene's and page's Markdown by id.
func (b *Book) SceneBodies() (map[int64]string, error) {
	rows, err := b.db.Query(`SELECT id, body FROM nodes WHERE kind IN ('scene', 'page')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var body string
		if err := rows.Scan(&id, &body); err != nil {
			return nil, err
		}
		out[id] = body
	}
	return out, rows.Err()
}

// ImageNames lists the names of the pictures the book holds.
func (b *Book) ImageNames() (map[string]bool, error) {
	rows, err := b.db.Query(`SELECT name FROM images`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

// AddImage stores a picture under name, or name-2, name-3… if that is
// taken, and returns the name used.
func (b *Book) AddImage(name, mime string, data []byte) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", ErrImageName
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		try := name
		if i > 1 {
			try = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		var n int
		if err := b.db.QueryRow(`SELECT COUNT(*) FROM images WHERE name = ?`, try).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			_, err := b.db.Exec(`INSERT INTO images(name, mime, data, created) VALUES(?, ?, ?, ?)`, try, mime, data, now())
			return try, err
		}
	}
	return "", ErrImageName
}

// ErrImageUsed is returned when deleting a picture the text still shows.
var ErrImageUsed = errors.New("the picture is still used in the text")

// DeleteImage removes a picture, unless a scene still refers to it.
func (b *Book) DeleteImage(name string) error {
	var n int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE kind IN ('scene', 'page') AND instr(body, ?) > 0`,
		ImagePrefix+name+")").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrImageUsed
	}
	_, err := b.db.Exec(`DELETE FROM images WHERE name = ?`, name)
	return err
}
