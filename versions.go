package main

import (
	"time"

	"ideatopress/internal/settings"
	"ideatopress/internal/store"
)

// Scene versions: a version of a scene is saved when the author leaves it
// (another scene or page, closing the book, opening another, quitting)
// with its text changed while it was open. The first time a scene with no
// versions is changed, its text as it was when opened is saved first, so
// nothing written before is lost. See CLAUDE.md, Scene versions.

// openScene is the scene being written in, and its text when it was opened.
type openScene struct {
	id     int64
	start  string
	opened time.Time
}

// sceneOpened is called with a.mu held when scene n is opened in the
// editor: the scene open before it, if another, is left first.
func (a *App) sceneOpened(n *store.Node) {
	if a.scene.id == n.ID {
		return
	}
	a.leaveSceneLocked()
	a.scene = openScene{id: n.ID, start: n.Body, opened: time.Now()}
}

// leaveSceneLocked saves a version of the open scene if its text changed
// while it was open. a.mu must be held.
func (a *App) leaveSceneLocked() {
	s := a.scene
	a.scene = openScene{}
	if s.id == 0 || a.book == nil {
		return
	}
	n, err := a.book.GetScene(s.id)
	if err != nil || n.Body == s.start {
		return // deleted, or not changed
	}
	latest, err := a.book.LatestRevision(s.id)
	if err != nil {
		return
	}
	if latest == nil && s.start != "" {
		a.book.AddRevision(s.id, s.start, s.opened)
	}
	if latest == nil || latest.Body != n.Body {
		a.book.AddRevision(s.id, n.Body, time.Now())
	}
}

// pruneVersions deletes scene versions older than revisions.auto_delete
// (never each scene's newest). Called with a.mu held when a book opens.
func (a *App) pruneVersions() {
	days := map[string]int{"30d": 30, "90d": 90, "1y": 365}[a.optString(settings.RevisionsAutoDelete)]
	if days == 0 || a.book == nil {
		return
	}
	a.book.PruneRevisions(time.Now().AddDate(0, 0, -days))
}

// LeaveScene is called by the editor when it stops showing scene id (after
// saving its text): a version is saved if the text changed.
func (a *App) LeaveScene(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.scene.id == id {
		a.leaveSceneLocked()
	}
}

// SceneVersions lists a scene's versions, newest first (without text).
func (a *App) SceneVersions(id int64) ([]store.Revision, error) {
	var out []store.Revision
	err := a.with(func(b *store.Book) (err error) {
		out, err = b.Revisions(id)
		return err
	})
	return out, err
}

// SceneVersion returns one version with its text.
func (a *App) SceneVersion(revID int64) (*store.Revision, error) {
	var r *store.Revision
	err := a.with(func(b *store.Book) (err error) {
		r, err = b.Revision(revID)
		return err
	})
	return r, err
}

// SetVersionNote gives a version a note, e.g. "before beta readers".
func (a *App) SetVersionNote(revID int64, note string) error {
	return a.with(func(b *store.Book) error { return b.SetRevisionNote(revID, note) })
}

// RestoreVersion puts a version's text back into its scene. The scene's
// text as it is now is saved as a version first (unless the newest version
// already holds it), so restoring never loses anything. Returns the scene.
func (a *App) RestoreVersion(revID int64) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) error {
		r, err := b.Revision(revID)
		if err != nil {
			return err
		}
		cur, err := b.GetScene(r.NodeID)
		if err != nil {
			return err
		}
		if cur.Body != r.Body {
			latest, err := b.LatestRevision(r.NodeID)
			if err != nil {
				return err
			}
			if latest == nil || latest.Body != cur.Body {
				saved, err := b.AddRevision(r.NodeID, cur.Body, time.Now())
				if err != nil {
					return err
				}
				b.SetRevisionNote(saved.ID, "Before restoring an earlier version")
			}
			if err := b.SetSceneText(r.NodeID, r.Body); err != nil {
				return err
			}
		}
		if a.scene.id == r.NodeID {
			a.scene.start = r.Body // not changed again until the author writes
		}
		n, err = b.GetScene(r.NodeID)
		return err
	})
	return n, err
}
