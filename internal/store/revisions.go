package store

import (
	"database/sql"
	"errors"
	"time"
)

// Revision is a saved version of a scene's text.
type Revision struct {
	ID      int64  `json:"id"`
	NodeID  int64  `json:"nodeId"`
	Body    string `json:"body,omitempty"` // left out of lists
	Words   int    `json:"words"`
	Note    string `json:"note"`
	Created string `json:"created"` // RFC 3339, UTC
}

// AddRevision saves body as a version of scene id, made at t.
func (b *Book) AddRevision(id int64, body string, t time.Time) (*Revision, error) {
	n, err := b.node(id)
	if err != nil {
		return nil, err
	}
	if !HoldsText(n.Kind) {
		return nil, ErrNotScene
	}
	r := &Revision{NodeID: id, Body: body, Words: CountWords(body), Created: t.UTC().Format(time.RFC3339)}
	res, err := b.db.Exec(`INSERT INTO revisions(node_id, body, words, created) VALUES(?, ?, ?, ?)`,
		id, body, r.Words, r.Created)
	if err != nil {
		return nil, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

// Revisions lists scene id's versions, newest first, without their text.
func (b *Book) Revisions(id int64) ([]Revision, error) {
	rows, err := b.db.Query(`SELECT id, node_id, words, note, created FROM revisions
		WHERE node_id = ? ORDER BY created DESC, id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Revision{}
	for rows.Next() {
		var r Revision
		if err := rows.Scan(&r.ID, &r.NodeID, &r.Words, &r.Note, &r.Created); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Revision returns one version with its text.
func (b *Book) Revision(revID int64) (*Revision, error) {
	var r Revision
	err := b.db.QueryRow(`SELECT id, node_id, body, words, note, created FROM revisions WHERE id = ?`, revID).
		Scan(&r.ID, &r.NodeID, &r.Body, &r.Words, &r.Note, &r.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &r, err
}

// LatestRevision returns scene id's newest version, or nil if it has none.
func (b *Book) LatestRevision(id int64) (*Revision, error) {
	var revID int64
	err := b.db.QueryRow(`SELECT id FROM revisions WHERE node_id = ? ORDER BY created DESC, id DESC LIMIT 1`, id).Scan(&revID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b.Revision(revID)
}

// SetRevisionNote gives a version a note ("" removes it).
func (b *Book) SetRevisionNote(revID int64, note string) error {
	return b.exec1(`UPDATE revisions SET note = ? WHERE id = ?`, note, revID)
}

// PruneRevisions deletes versions made before cutoff, always keeping each
// scene's newest version. It returns how many it deleted.
func (b *Book) PruneRevisions(cutoff time.Time) (int64, error) {
	res, err := b.db.Exec(`DELETE FROM revisions WHERE created < ? AND id NOT IN (
		SELECT (SELECT r2.id FROM revisions r2 WHERE r2.node_id = r.node_id ORDER BY r2.created DESC, r2.id DESC LIMIT 1)
		FROM revisions r GROUP BY r.node_id)`, cutoff.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
