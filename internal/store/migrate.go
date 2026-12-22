package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// SchemaVersion is the book file layout this code writes. It is stored in
// meta.schema_version; older files are upgraded when opened, newer ones are
// refused.
const SchemaVersion = 6

// schemaV1 is the layout of 0.0.1 alpha. Never change it: new books start
// from it and then go through every migration, so a new book and an upgraded
// old one end up exactly the same.
const schemaV1 = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS nodes (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	parent_id INTEGER REFERENCES nodes(id) ON DELETE CASCADE,
	kind      TEXT NOT NULL CHECK (kind IN ('part', 'chapter', 'scene')),
	title     TEXT NOT NULL DEFAULT '',
	body      TEXT NOT NULL DEFAULT '',
	position  INTEGER NOT NULL,
	created   TEXT NOT NULL,
	modified  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS nodes_parent ON nodes(parent_id, position);
`

// migrations[i] upgrades a file from version i+1 to version i+2. Append new
// ones at the end and raise SchemaVersion; never edit one that has shipped.
var migrations = []string{
	// 1 → 2: Book Options and scene versions.
	`
CREATE TABLE options (
	option_name  TEXT PRIMARY KEY,
	option_value TEXT NOT NULL
);
CREATE TABLE revisions (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
	body    TEXT NOT NULL,
	words   INTEGER NOT NULL,
	note    TEXT NOT NULL DEFAULT '',
	created TEXT NOT NULL
);
CREATE INDEX revisions_node ON revisions(node_id, created);
`,
	// 2 → 3: images, e.g. from an imported Word file. Scene Markdown
	// refers to them by name: ![](images/picture1.png).
	`
CREATE TABLE images (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	name    TEXT NOT NULL UNIQUE,
	mime    TEXT NOT NULL,
	data    BLOB NOT NULL,
	created TEXT NOT NULL
);
`,
	// 3 → 4: character fonts. A text style ("Dragon speech") gives the
	// text marked with it, [Hrrrk]{.dragon-speech} in scene Markdown, a
	// font stored in the book.
	`
CREATE TABLE fonts (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	name    TEXT NOT NULL,
	mime    TEXT NOT NULL,
	data    BLOB NOT NULL,
	created TEXT NOT NULL
);
CREATE TABLE text_styles (
	class    TEXT PRIMARY KEY,
	name     TEXT NOT NULL,
	font_id  INTEGER REFERENCES fonts(id) ON DELETE SET NULL,
	position INTEGER NOT NULL
);
`,
	// 4 → 5: the author's notes on a part, chapter or scene, never part
	// of the book's text. The book's own notes are the meta key "notes".
	`
ALTER TABLE nodes ADD COLUMN notes TEXT NOT NULL DEFAULT '';
`,
	// 5 → 6: Front Matter and Back Matter. Two new kinds of folder, one
	// of each in every book (added here), holding pages: title page,
	// copyright, dedication, acknowledgements… The kinds are checked by
	// the table, so it is made again (foreign keys are off meanwhile, see
	// migrate) with the same rows.
	`
CREATE TABLE nodes_new (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	parent_id INTEGER REFERENCES nodes(id) ON DELETE CASCADE,
	kind      TEXT NOT NULL CHECK (kind IN ('part', 'chapter', 'scene', 'front', 'back', 'page')),
	title     TEXT NOT NULL DEFAULT '',
	body      TEXT NOT NULL DEFAULT '',
	position  INTEGER NOT NULL,
	created   TEXT NOT NULL,
	modified  TEXT NOT NULL,
	notes     TEXT NOT NULL DEFAULT ''
);
INSERT INTO nodes_new(id, parent_id, kind, title, body, position, created, modified, notes)
	SELECT id, parent_id, kind, title, body, position, created, modified, notes FROM nodes;
DROP TABLE nodes;
ALTER TABLE nodes_new RENAME TO nodes;
CREATE INDEX nodes_parent ON nodes(parent_id, position);
INSERT INTO nodes(parent_id, kind, title, position, created, modified) VALUES
	(NULL, 'front', 'Front Matter', -1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	(NULL, 'back', 'Back Matter', 1000000, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
`,
}

func init() {
	if len(migrations) != SchemaVersion-1 {
		panic("store: SchemaVersion and migrations do not match")
	}
}

// schemaVersion reads the file's version from meta.
func schemaVersion(db *sql.DB) (int, error) {
	var v string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v); err != nil {
		return 0, fmt.Errorf("not a book file: %w", err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("not a book file: bad schema version %q", v)
	}
	return n, nil
}

// migrate brings the file from version `from` up to SchemaVersion, all in one
// transaction: if any step fails the file is left as it was.
//
// Foreign keys are off while it runs (SQLite's way to make a table again
// without its ON DELETE CASCADE emptying the tables that point at it) and
// checked before the upgrade is kept. The pragma can't change inside a
// transaction, and the book has one connection, so it is set around it.
func migrate(db *sql.DB, from int) (err error) {
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() {
		if _, e := db.Exec(`PRAGMA foreign_keys = ON`); e != nil && err == nil {
			err = e
		}
	}()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for v := from; v < SchemaVersion; v++ {
		if _, err := tx.Exec(migrations[v-1]); err != nil {
			return fmt.Errorf("upgrading book file from version %d: %w", v, err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES('schema_version', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, strconv.Itoa(SchemaVersion)); err != nil {
		return err
	}
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	bad := rows.Next()
	rows.Close()
	if bad {
		return fmt.Errorf("upgrading book file from version %d: broken links between items", from)
	}
	return tx.Commit()
}

// backupBeforeUpgrade writes a consistent copy of the file next to it, named
// <file>.v<version>.bak (with a number added if that name is taken), and
// returns its path.
func backupBeforeUpgrade(db *sql.DB, path string, version int) (string, error) {
	base := fmt.Sprintf("%s.v%d", path, version)
	dst := base + ".bak"
	for i := 2; fileExists(dst); i++ {
		dst = fmt.Sprintf("%s-%d.bak", base, i)
	}
	if _, err := db.Exec(`VACUUM INTO ?`, dst); err != nil {
		return "", fmt.Errorf("could not save a copy before upgrading the book file: %w", err)
	}
	return dst, nil
}
