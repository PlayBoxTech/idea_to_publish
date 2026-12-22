package store

// Book Options: the book's own settings, overriding the App Options. Values
// are stored as text (JSON, so true, 10 and "15m" keep their types); the
// settings package says which names and values are valid. A missing row
// means "not changed for this book".

// Options returns the book's own option values by name.
func (b *Book) Options() (map[string]string, error) {
	rows, err := b.db.Query(`SELECT option_name, option_value FROM options`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetOptions replaces the book's own option values with values, in one step:
// options not in values follow the App Options again.
func (b *Book) SetOptions(values map[string]string) error {
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM options`); err != nil {
		return err
	}
	for k, v := range values {
		if _, err := tx.Exec(`INSERT INTO options(option_name, option_value) VALUES(?, ?)`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
