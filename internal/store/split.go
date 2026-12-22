package store

// SplitScene ends scene id with before and puts after in a new scene right
// after it, in the same chapter, in one transaction. It returns the new
// scene. The editor's "Split scene here" uses it.
func (b *Book) SplitScene(id int64, before, after string) (*Node, error) {
	n, err := b.node(id)
	if err != nil {
		return nil, err
	}
	if n.Kind != KindScene {
		return nil, ErrNotScene
	}
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := now()
	if _, err := tx.Exec(`UPDATE nodes SET body = ?, modified = ? WHERE id = ?`, before, t, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE nodes SET position = position + 1 WHERE parent_id IS ? AND position > ?`,
		nullID(n.ParentID), n.Position); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`INSERT INTO nodes(parent_id, kind, title, body, position, created, modified)
		VALUES(?, ?, ?, ?, ?, ?, ?)`, nullID(n.ParentID), KindScene, DefaultTitle(KindScene), after, n.Position+1, t, t)
	if err != nil {
		return nil, err
	}
	newID, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return b.GetScene(newID)
}

// JoinScenes undoes SplitScene: scene first gets text (the whole text as
// it was before the split) and scene second is deleted, in one transaction.
func (b *Book) JoinScenes(first, second int64, text string) error {
	if _, err := b.GetScene(first); err != nil {
		return err
	}
	c, err := b.GetScene(second)
	if err != nil {
		return err
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE nodes SET body = ?, modified = ? WHERE id = ?`, text, now(), first); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM nodes WHERE id = ?`, second); err != nil {
		return err
	}
	if err := renumber(tx, c.ParentID); err != nil {
		return err
	}
	return tx.Commit()
}
