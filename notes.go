package main

import "ideatopress/internal/store"

// GetNotes returns the notes on a part, chapter or scene, or on the whole
// book when id is 0.
func (a *App) GetNotes(id int64) (string, error) {
	var notes string
	err := a.with(func(b *store.Book) (err error) {
		notes, err = b.Notes(id)
		return err
	})
	return notes, err
}

// SaveNotes replaces the notes on item id (0: the book).
func (a *App) SaveNotes(id int64, notes string) error {
	return a.with(func(b *store.Book) error { return b.SetNotes(id, notes) })
}
