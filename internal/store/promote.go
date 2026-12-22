package store

import "strings"

// PromoteToPart turns chapter id into a part, like promoting a heading in
// Word's outline: the chapters after it, up to the next part, move inside
// it. A chapter inside a part becomes a part of its own right after that
// part, taking the rest of that part's chapters with it.
//
// A part holds no scenes. With keepScenes, the chapter's scenes go into a
// new first chapter of the part, titled as the chapter was; otherwise they
// are deleted (with their versions). All in one transaction; it returns
// the part.
func (b *Book) PromoteToPart(id int64, keepScenes bool) (*Node, error) {
	n, err := b.node(id)
	if err != nil {
		return nil, err
	}
	if n.Kind != KindChapter {
		return nil, ErrBadKind
	}
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := now()

	// The chapters that follow it at its level, until the next part.
	siblings, err := childIDsTx(tx, n.ParentID)
	if err != nil {
		return nil, err
	}
	var follow []int64
	for _, sid := range siblings[indexOf(siblings, id)+1:] {
		var kind string
		if err := tx.QueryRow(`SELECT kind FROM nodes WHERE id = ?`, sid).Scan(&kind); err != nil {
			return nil, err
		}
		if kind != KindChapter {
			break
		}
		follow = append(follow, sid)
	}

	// Inside a part: move to the top level, right after that part.
	if n.ParentID != 0 {
		var partPos int
		if err := tx.QueryRow(`SELECT position FROM nodes WHERE id = ?`, n.ParentID).Scan(&partPos); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE nodes SET position = position + 1 WHERE parent_id IS NULL AND position > ?`,
			partPos); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE nodes SET parent_id = NULL, position = ? WHERE id = ?`, partPos+1, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE nodes SET kind = ?, modified = ? WHERE id = ?`, KindPart, t, id); err != nil {
		return nil, err
	}

	// Its own scenes: into a new first chapter, or deleted.
	scenes, err := childIDsTx(tx, id)
	if err != nil {
		return nil, err
	}
	next := 0
	if len(scenes) > 0 {
		if keepScenes {
			res, err := tx.Exec(`INSERT INTO nodes(parent_id, kind, title, position, created, modified)
				VALUES(?, ?, ?, 0, ?, ?)`, id, KindChapter, n.Title, t, t)
			if err != nil {
				return nil, err
			}
			chap, _ := res.LastInsertId()
			if _, err := tx.Exec(`UPDATE nodes SET parent_id = ? WHERE parent_id = ? AND kind = ?`,
				chap, id, KindScene); err != nil {
				return nil, err
			}
			next = 1
		} else if _, err := tx.Exec(`DELETE FROM nodes WHERE parent_id = ? AND kind = ?`, id, KindScene); err != nil {
			return nil, err
		}
	}

	for i, cid := range follow {
		if _, err := tx.Exec(`UPDATE nodes SET parent_id = ?, position = ?, modified = ? WHERE id = ?`,
			id, next+i, t, cid); err != nil {
			return nil, err
		}
	}
	if n.ParentID != 0 {
		if err := renumber(tx, n.ParentID); err != nil {
			return nil, err
		}
	}
	if err := renumber(tx, 0); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return b.node(id)
}

// DemoteToChapter turns part id back into a chapter, the reverse of
// PromoteToPart. A chapter can't hold chapters, so the part's chapters move
// out to the top level right after it. If its first chapter has the part's
// own title (as PromoteToPart's keepScenes leaves it), that chapter's
// scenes come back into the new chapter and the emptied chapter goes, so
// the two undo each other. Otherwise the chapter starts with no scenes.
// All in one transaction; it returns the chapter.
func (b *Book) DemoteToChapter(id int64) (*Node, error) {
	n, err := b.node(id)
	if err != nil {
		return nil, err
	}
	if n.Kind != KindPart {
		return nil, ErrBadKind
	}
	tx, err := b.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := now()

	chapters, err := childIDsTx(tx, id)
	if err != nil {
		return nil, err
	}
	if len(chapters) > 0 {
		var first string
		if err := tx.QueryRow(`SELECT title FROM nodes WHERE id = ?`, chapters[0]).Scan(&first); err != nil {
			return nil, err
		}
		if strings.TrimSpace(first) == strings.TrimSpace(n.Title) {
			if _, err := tx.Exec(`UPDATE nodes SET parent_id = ?, modified = ? WHERE parent_id = ?`,
				id, t, chapters[0]); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`DELETE FROM nodes WHERE id = ?`, chapters[0]); err != nil {
				return nil, err
			}
			chapters = chapters[1:]
		}
	}

	// The other chapters go to the top level, right after it.
	if _, err := tx.Exec(`UPDATE nodes SET position = position + ? WHERE parent_id IS NULL AND position > ?`,
		len(chapters), n.Position); err != nil {
		return nil, err
	}
	for i, cid := range chapters {
		if _, err := tx.Exec(`UPDATE nodes SET parent_id = NULL, position = ?, modified = ? WHERE id = ?`,
			n.Position+1+i, t, cid); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE nodes SET kind = ?, modified = ? WHERE id = ?`, KindChapter, t, id); err != nil {
		return nil, err
	}
	if err := renumber(tx, id); err != nil {
		return nil, err
	}
	if err := renumber(tx, 0); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return b.node(id)
}
