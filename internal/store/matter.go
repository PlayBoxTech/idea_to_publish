package store

import "fmt"

// MatterIDs returns the ids of the book's Front Matter and Back Matter
// folders.
func (b *Book) MatterIDs() (front, back int64, err error) {
	rows, err := b.db.Query(`SELECT id, kind FROM nodes WHERE parent_id IS NULL AND kind IN ('front', 'back')`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return 0, 0, err
		}
		if kind == KindFront {
			front = id
		} else {
			back = id
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if front == 0 || back == 0 {
		return 0, 0, fmt.Errorf("the book has no Front Matter or Back Matter folder")
	}
	return front, back, nil
}

// AddPage adds a page with its text at the end of a matter folder.
func (b *Book) AddPage(folderID int64, title, text string) (*Node, error) {
	n, err := b.Add(KindPage, folderID, title)
	if err != nil {
		return nil, err
	}
	if err := b.SetSceneText(n.ID, text); err != nil {
		return nil, err
	}
	return n, nil
}
