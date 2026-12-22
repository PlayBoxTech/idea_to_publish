// Package store keeps a book in a single SQLite file.
//
// A book is a tree of nodes: parts, chapters and scenes. Parts are optional
// (a chapter may sit at the top level or inside a part), and scenes always
// sit inside a chapter. Only scenes hold text, stored as Markdown.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no cgo, easy cross-compiling)
)

// Node kinds.
const (
	KindPart    = "part"
	KindChapter = "chapter"
	KindScene   = "scene"

	// Every book has one Front Matter and one Back Matter folder, first
	// and last at the top level, holding pages (title page, copyright,
	// acknowledgements…). They can't be renamed, moved or deleted.
	KindFront = "front"
	KindBack  = "back"
	KindPage  = "page"
)

// IsMatter reports whether kind is one of the two matter folders.
func IsMatter(kind string) bool { return kind == KindFront || kind == KindBack }

// HoldsText reports whether a node of kind has text of its own.
func HoldsText(kind string) bool { return kind == KindScene || kind == KindPage }

// siblingOrder sorts nodes as the sidebar shows them: Front Matter first and
// Back Matter last whatever their positions, everything else by position.
const siblingOrder = `ORDER BY kind = 'front' DESC, kind = 'back', position, id`

// Errors returned for invalid tree changes.
var (
	ErrBadKind   = errors.New("unknown node kind")
	ErrBadParent = errors.New("that item cannot go there")
	ErrNotFound  = errors.New("item not found")
	ErrNotScene  = errors.New("only scenes and pages hold text")
	ErrFixed     = errors.New("the Front Matter and Back Matter folders can't be renamed, moved or deleted")
	ErrBadStyle  = errors.New("a text style's key is missing, not valid or used twice")
)

// Meta is the book's basic information.
type Meta struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}

// Node is one part, chapter or scene. Body is filled only by GetScene.
type Node struct {
	ID       int64   `json:"id"`
	ParentID int64   `json:"parentId"` // 0 = top level
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Position int     `json:"position"`
	Words    int     `json:"words"`
	Body     string  `json:"body,omitempty"`
	Children []*Node `json:"children"`
}

// Book is an open book file.
type Book struct {
	db   *sql.DB
	path string
	// upgradeBackup is the copy saved before an older file was upgraded on
	// opening ("" if no upgrade was needed).
	upgradeBackup string
	upgradedFrom  int // the file's version before Open upgraded it, or 0
}

func openDB(path string) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(DELETE)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection keeps the pragmas and avoids "database is locked".
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Create makes a new book file at path. It fails if the file exists.
func Create(path string, meta Meta) (*Book, error) {
	if fileExists(path) {
		return nil, fmt.Errorf("%s already exists", path)
	}
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	b := &Book{db: db, path: path}
	if _, err := db.Exec(schemaV1); err != nil {
		b.Close()
		return nil, err
	}
	for k, v := range map[string]string{
		"schema_version": "1", // migrate below brings it up to SchemaVersion
		"app":            "ideatopress",
		"title":          meta.Title,
		"author":         meta.Author,
		"created":        now(),
	} {
		if err := b.setMeta(k, v); err != nil {
			b.Close()
			return nil, err
		}
	}
	if err := migrate(db, 1); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

// Open opens an existing book file.
func Open(path string) (*Book, error) {
	if !fileExists(path) {
		return nil, fmt.Errorf("%s not found", path)
	}
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	b := &Book{db: db, path: path}
	v, err := schemaVersion(db)
	if err != nil {
		b.Close()
		return nil, err
	}
	if v > SchemaVersion {
		b.Close()
		return nil, fmt.Errorf("this book was saved by a newer version of Idea to Press (file version %d; this version reads up to %d)", v, SchemaVersion)
	}
	if v < SchemaVersion {
		// Older file: keep a copy as it was, then upgrade it in place.
		bak, err := backupBeforeUpgrade(db, path, v)
		if err != nil {
			b.Close()
			return nil, err
		}
		if err := migrate(db, v); err != nil {
			b.Close()
			return nil, err
		}
		b.upgradeBackup = bak
		b.upgradedFrom = v
	}
	return b, nil
}

// UpgradeBackup is the copy saved before Open upgraded an older book file,
// or "" if the file needed no upgrade.
func (b *Book) UpgradeBackup() string { return b.upgradeBackup }

// UpgradedFrom is the file's version before Open upgraded it, or 0 if it
// needed no upgrade.
func (b *Book) UpgradedFrom() int { return b.upgradedFrom }

// Path is the file the book is stored in.
func (b *Book) Path() string { return b.path }

// Close closes the file.
func (b *Book) Close() error { return b.db.Close() }

// SaveCopy writes a complete copy of the book to path (Save As).
func (b *Book) SaveCopy(path string) error {
	if fileExists(path) {
		return fmt.Errorf("%s already exists", path)
	}
	_, err := b.db.Exec(`VACUUM INTO ?`, path)
	return err
}

func (b *Book) setMeta(key, value string) error {
	_, err := b.db.Exec(`INSERT INTO meta(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (b *Book) getMeta(key string) (string, error) {
	var v string
	err := b.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// Meta returns the title and author.
func (b *Book) Meta() (Meta, error) {
	t, err := b.getMeta("title")
	if err != nil {
		return Meta{}, err
	}
	a, err := b.getMeta("author")
	return Meta{Title: t, Author: a}, err
}

// SetMeta changes the title and author.
func (b *Book) SetMeta(m Meta) error {
	if err := b.setMeta("title", m.Title); err != nil {
		return err
	}
	return b.setMeta("author", m.Author)
}

// closedKey is the meta key listing the parts and chapters closed in the
// sidebar, as comma-separated ids.
const closedKey = "sidebar.closed"

// Closed returns the ids of the parts and chapters closed in the sidebar.
// Ids that no longer exist or don't parse are left out.
func (b *Book) Closed() ([]int64, error) {
	v, err := b.getMeta(closedKey)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, s := range strings.Split(v, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			continue
		}
		if _, err := b.node(id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// SetClosed stores which parts and chapters are closed in the sidebar.
func (b *Book) SetClosed(ids []int64) error {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.FormatInt(id, 10)
	}
	return b.setMeta(closedKey, strings.Join(s, ","))
}

// Tree returns every node (without bodies), nested, in order.
func (b *Book) Tree() ([]*Node, error) {
	rows, err := b.db.Query(`SELECT id, COALESCE(parent_id, 0), kind, title, position, body
		FROM nodes `+siblingOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int64]*Node{}
	var order []*Node
	for rows.Next() {
		n := &Node{Children: []*Node{}}
		var body string
		if err := rows.Scan(&n.ID, &n.ParentID, &n.Kind, &n.Title, &n.Position, &body); err != nil {
			return nil, err
		}
		n.Words = CountWords(body)
		byID[n.ID] = n
		order = append(order, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	roots := []*Node{}
	for _, n := range order {
		if n.ParentID == 0 {
			roots = append(roots, n)
		} else if p := byID[n.ParentID]; p != nil {
			p.Children = append(p.Children, n)
		}
	}
	// Roll word counts up to chapters and parts.
	var sum func(n *Node) int
	sum = func(n *Node) int {
		for _, c := range n.Children {
			n.Words += sum(c)
		}
		return n.Words
	}
	for _, r := range roots {
		sum(r)
	}
	return roots, nil
}

func (b *Book) node(id int64) (*Node, error) {
	n := &Node{Children: []*Node{}}
	err := b.db.QueryRow(`SELECT id, COALESCE(parent_id, 0), kind, title, position, body
		FROM nodes WHERE id = ?`, id).Scan(&n.ID, &n.ParentID, &n.Kind, &n.Title, &n.Position, &n.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return n, err
}

// allowedParent reports whether a node of kind may sit under a parent of
// parentKind ("" = top level).
func allowedParent(kind, parentKind string) bool {
	switch kind {
	case KindPart:
		return parentKind == ""
	case KindChapter:
		return parentKind == "" || parentKind == KindPart
	case KindScene:
		return parentKind == KindChapter
	case KindPage:
		return IsMatter(parentKind)
	}
	return false
}

// DefaultTitle is the title a new node gets.
func DefaultTitle(kind string) string {
	switch kind {
	case KindPart:
		return "New Part"
	case KindChapter:
		return "New Chapter"
	case KindScene:
		return "New Scene"
	case KindPage:
		return "New Page"
	}
	return ""
}

// Add creates a node of kind under parentID (0 = top level), at the end.
func (b *Book) Add(kind string, parentID int64, title string) (*Node, error) {
	if kind != KindPart && kind != KindChapter && kind != KindScene && kind != KindPage {
		return nil, ErrBadKind
	}
	parentKind := ""
	if parentID != 0 {
		p, err := b.node(parentID)
		if err != nil {
			return nil, err
		}
		parentKind = p.Kind
	}
	if !allowedParent(kind, parentKind) {
		return nil, ErrBadParent
	}
	if strings.TrimSpace(title) == "" {
		title = DefaultTitle(kind)
	}
	var pos int
	if err := b.db.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM nodes WHERE parent_id IS ?`,
		nullID(parentID)).Scan(&pos); err != nil {
		return nil, err
	}
	t := now()
	res, err := b.db.Exec(`INSERT INTO nodes(parent_id, kind, title, position, created, modified)
		VALUES(?, ?, ?, ?, ?, ?)`, nullID(parentID), kind, title, pos, t, t)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return b.node(id)
}

// Rename changes a node's title.
func (b *Book) Rename(id int64, title string) error {
	if err := b.notMatter(id); err != nil {
		return err
	}
	return b.exec1(`UPDATE nodes SET title = ?, modified = ? WHERE id = ?`, title, now(), id)
}

// GetScene returns a scene with its Markdown body.
func (b *Book) GetScene(id int64) (*Node, error) {
	n, err := b.node(id)
	if err != nil {
		return nil, err
	}
	if !HoldsText(n.Kind) {
		return nil, ErrNotScene
	}
	n.Words = CountWords(n.Body)
	return n, nil
}

// SetSceneText stores a scene's Markdown text.
func (b *Book) SetSceneText(id int64, markdown string) error {
	return b.exec1(`UPDATE nodes SET body = ?, modified = ? WHERE id = ? AND kind IN ('scene', 'page')`,
		markdown, now(), id)
}

// Delete removes a node and everything inside it.
func (b *Book) Delete(id int64) error {
	n, err := b.node(id)
	if err != nil {
		return err
	}
	if IsMatter(n.Kind) {
		return ErrFixed
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM nodes WHERE id = ?`, id); err != nil {
		return err
	}
	if err := renumber(tx, n.ParentID); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveBy moves a node up (delta < 0) or down (delta > 0) among its siblings.
// Moving past either end does nothing.
func (b *Book) MoveBy(id int64, delta int) error {
	n, err := b.node(id)
	if err != nil {
		return err
	}
	if IsMatter(n.Kind) {
		return ErrFixed
	}
	ids, err := b.childIDs(n.ParentID)
	if err != nil {
		return err
	}
	i := indexOf(ids, id)
	j := i + delta
	if j < 0 {
		j = 0
	}
	if j > len(ids)-1 {
		j = len(ids) - 1
	}
	if i == j {
		return nil
	}
	ids = append(ids[:i], ids[i+1:]...)
	ids = append(ids[:j], append([]int64{id}, ids[j:]...)...)
	if n.ParentID == 0 {
		if ids, err = pinMatter(b.db, ids); err != nil {
			return err
		}
	}
	return b.writeOrder(ids)
}

// MoveTo puts a node under newParentID (0 = top level) at index
// (clamped; -1 = at the end). The kind rules still apply.
func (b *Book) MoveTo(id, newParentID int64, index int) error {
	n, err := b.node(id)
	if err != nil {
		return err
	}
	parentKind := ""
	if newParentID != 0 {
		p, err := b.node(newParentID)
		if err != nil {
			return err
		}
		parentKind = p.Kind
	}
	if IsMatter(n.Kind) {
		return ErrFixed
	}
	if !allowedParent(n.Kind, parentKind) {
		return ErrBadParent
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE nodes SET parent_id = ?, position = -1, modified = ? WHERE id = ?`,
		nullID(newParentID), now(), id); err != nil {
		return err
	}
	if err := renumber(tx, n.ParentID); err != nil {
		return err
	}
	ids, err := childIDsTx(tx, newParentID)
	if err != nil {
		return err
	}
	if i := indexOf(ids, id); i >= 0 {
		ids = append(ids[:i], ids[i+1:]...)
	}
	if index < 0 || index > len(ids) {
		index = len(ids)
	}
	ids = append(ids[:index], append([]int64{id}, ids[index:]...)...)
	if newParentID == 0 {
		if ids, err = pinMatter(tx, ids); err != nil {
			return err
		}
	}
	for pos, cid := range ids {
		if _, err := tx.Exec(`UPDATE nodes SET position = ? WHERE id = ?`, pos, cid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (b *Book) childIDs(parentID int64) ([]int64, error) {
	return childIDsTx(b.db, parentID)
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	Exec(query string, args ...any) (sql.Result, error)
}

func childIDsTx(q querier, parentID int64) ([]int64, error) {
	rows, err := q.Query(`SELECT id FROM nodes WHERE parent_id IS ? `+siblingOrder, nullID(parentID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// pinMatter puts Front Matter first and Back Matter last in a list of the
// top level's ids, whatever order a move left them in.
func pinMatter(q querier, ids []int64) ([]int64, error) {
	rows, err := q.Query(`SELECT id, kind FROM nodes WHERE parent_id IS NULL AND kind IN ('front', 'back')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var front, back int64
	for rows.Next() {
		var id int64
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, err
		}
		if kind == KindFront {
			front = id
		} else {
			back = id
		}
	}
	out := make([]int64, 0, len(ids))
	if indexOf(ids, front) >= 0 {
		out = append(out, front)
	}
	for _, id := range ids {
		if id != front && id != back {
			out = append(out, id)
		}
	}
	if indexOf(ids, back) >= 0 {
		out = append(out, back)
	}
	return out, rows.Err()
}

// notMatter refuses a change to one of the matter folders.
func (b *Book) notMatter(id int64) error {
	n, err := b.node(id)
	if err != nil {
		return err
	}
	if IsMatter(n.Kind) {
		return ErrFixed
	}
	return nil
}

func renumber(q querier, parentID int64) error {
	ids, err := childIDsTx(q, parentID)
	if err != nil {
		return err
	}
	for pos, id := range ids {
		if _, err := q.Exec(`UPDATE nodes SET position = ? WHERE id = ?`, pos, id); err != nil {
			return err
		}
	}
	return nil
}

func (b *Book) writeOrder(ids []int64) error {
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for pos, id := range ids {
		if _, err := tx.Exec(`UPDATE nodes SET position = ? WHERE id = ?`, pos, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (b *Book) exec1(query string, args ...any) error {
	res, err := b.db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// notWords matches Markdown that holds no words of the text: images and
// footnote markers ([^1] and the [^1]: starting a footnote), and the
// ::: fence lines around aligned paragraphs.
var notWords = regexp.MustCompile(`(?m:^:{3,}.*$)|(?m:^[ \t]*%.*$)|!\[[^\]]*\]\([^)]*\)|\[\^[^\]]*\]:?`)

// spanEnd is the end of a character-font span, ]{.dragon}: taken out with
// nothing in its place, so a comma after it stays with the word before.
var spanEnd = regexp.MustCompile(`\]\{\.[A-Za-z0-9_-]+\}`)

// CountWords counts words in Markdown text (markup characters, images,
// footnote markers and % note lines are ignored).
func CountWords(md string) int {
	n := 0
	for _, f := range strings.Fields(notWords.ReplaceAllString(spanEnd.ReplaceAllString(md, ""), " ")) {
		if strings.Trim(f, "#*_>-`~[]()!|") != "" {
			n++
		}
	}
	return n
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func indexOf(ids []int64, id int64) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Changes counts the rows changed through this open book since it was
// opened (SQLite's total_changes on the book's one connection). Backups
// compare it with its value at the last backup to skip unchanged books.
func (b *Book) Changes() (int64, error) {
	var n int64
	err := b.db.QueryRow(`SELECT total_changes()`).Scan(&n)
	return n, err
}

// BackupTo writes a compacted, consistent copy of the book to path (which
// must not exist yet) with VACUUM INTO, safe while the book is open.
func (b *Book) BackupTo(path string) error {
	_, err := b.db.Exec(`VACUUM INTO ?`, path)
	return err
}
