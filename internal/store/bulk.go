package store

import (
	"errors"
	"strings"
)

// NewNode is a part, chapter or scene to add with AddTree, with everything
// inside it.
type NewNode struct {
	Kind     string
	Title    string
	Body     string // scenes only
	Children []*NewNode
}

// Image is a picture stored in the book file. Scene Markdown refers to it
// as images/<Name>.
type Image struct {
	Name string
	Mime string
	Data []byte
}

// ImagePrefix is how scene Markdown refers to an image in the book file.
const ImagePrefix = "images/"

// ErrImageName is returned for an empty image name or one already taken.
var ErrImageName = errors.New("image name is empty or already used")

// AddTree adds nodes (with everything inside them) at the end of parentID
// (0 = top level), and images, all in one transaction: either everything
// is added or nothing is. Used by import, which may add hundreds of scenes.
func (b *Book) AddTree(parentID int64, nodes []*NewNode, images []Image) error {
	parentKind := ""
	if parentID != 0 {
		p, err := b.node(parentID)
		if err != nil {
			return err
		}
		parentKind = p.Kind
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := now()

	var add func(parentID int64, parentKind string, nodes []*NewNode) error
	add = func(parentID int64, parentKind string, nodes []*NewNode) error {
		var pos int
		if err := tx.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM nodes WHERE parent_id IS ?`,
			nullID(parentID)).Scan(&pos); err != nil {
			return err
		}
		for _, n := range nodes {
			if !allowedParent(n.Kind, parentKind) {
				return ErrBadParent
			}
			body := ""
			if n.Kind == KindScene {
				body = n.Body
			}
			title := n.Title
			if strings.TrimSpace(title) == "" {
				title = DefaultTitle(n.Kind)
			}
			res, err := tx.Exec(`INSERT INTO nodes(parent_id, kind, title, body, position, created, modified)
				VALUES(?, ?, ?, ?, ?, ?, ?)`, nullID(parentID), n.Kind, title, body, pos, t, t)
			if err != nil {
				return err
			}
			pos++
			id, _ := res.LastInsertId()
			if err := add(id, n.Kind, n.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := add(parentID, parentKind, nodes); err != nil {
		return err
	}
	for _, im := range images {
		if strings.TrimSpace(im.Name) == "" {
			return ErrImageName
		}
		if _, err := tx.Exec(`INSERT INTO images(name, mime, data, created) VALUES(?, ?, ?, ?)`,
			im.Name, im.Mime, im.Data, t); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return ErrImageName
			}
			return err
		}
	}
	return tx.Commit()
}

// GetImage returns the image stored under name.
func (b *Book) GetImage(name string) (*Image, error) {
	im := &Image{Name: name}
	err := b.db.QueryRow(`SELECT mime, data FROM images WHERE name = ?`, name).Scan(&im.Mime, &im.Data)
	if err != nil {
		return nil, ErrNotFound
	}
	return im, nil
}

// ImageCount is how many images the book holds.
func (b *Book) ImageCount() (int, error) {
	var n int
	err := b.db.QueryRow(`SELECT COUNT(*) FROM images`).Scan(&n)
	return n, err
}
