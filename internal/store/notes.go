package store

import "fmt"

// bookNotesKey is the meta key holding the notes on the whole book.
const bookNotesKey = "notes"

// Notes returns the author's notes on a part, chapter or scene, or on the
// whole book when id is 0. Notes are never part of the book's text.
func (b *Book) Notes(id int64) (string, error) {
	if id == 0 {
		return b.getMeta(bookNotesKey)
	}
	var notes string
	err := b.db.QueryRow(`SELECT notes FROM nodes WHERE id = ?`, id).Scan(&notes)
	if err != nil {
		return "", fmt.Errorf("notes of item %d: %w", id, err)
	}
	return notes, nil
}

// SetNotes replaces the notes on item id (0: the book).
func (b *Book) SetNotes(id int64, notes string) error {
	if id == 0 {
		return b.setMeta(bookNotesKey, notes)
	}
	res, err := b.db.Exec(`UPDATE nodes SET notes = ? WHERE id = ?`, notes, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("item %d not found", id)
	}
	return nil
}
