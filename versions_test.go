package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSceneVersions(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	a.SetAppOptions(map[string]any{"backup.folder": filepath.Join(dir, "backups")})
	info, err := a.CreateBookAt(filepath.Join(dir, "Book.itp"), "Book", "")
	if err != nil {
		t.Fatal(err)
	}
	s1 := storyOf(info.Tree)[0].Children[0].ID
	ch := storyOf(info.Tree)[0].ID
	s2n, _ := a.AddNode("scene", ch, "")
	s2 := s2n.ID
	bodies := func(id int64) []string {
		list, _ := a.SceneVersions(id)
		var out []string
		for _, r := range list {
			v, _ := a.SceneVersion(r.ID)
			out = append(out, v.Body)
		}
		return out
	}

	a.SaveScene(s1, "First draft.") // written before versions existed
	// Opening and leaving without a change saves nothing.
	a.GetScene(s1)
	a.GetScene(s2)
	if v := bodies(s1); len(v) != 0 {
		t.Fatalf("unchanged scene has versions %q", v)
	}
	// Changing it, then leaving: the text it had when opened, and the new text.
	a.GetScene(s1)
	a.SaveScene(s1, "Second draft.")
	a.LeaveScene(s1)
	if v := bodies(s1); len(v) != 2 || v[0] != "Second draft." || v[1] != "First draft." {
		t.Fatalf("after first change: %q", v)
	}
	// Another change, left by opening another scene.
	a.GetScene(s1)
	a.SaveScene(s1, "Third draft.")
	a.GetScene(s2)
	if v := bodies(s1); len(v) != 3 || v[0] != "Third draft." {
		t.Fatalf("after second change: %q", v)
	}
	// Restoring saves nothing new when the newest version is the text now,
	// and leaving afterwards saves nothing either.
	list, _ := a.SceneVersions(s1)
	a.GetScene(s1)
	n, err := a.RestoreVersion(list[2].ID) // "First draft."
	if err != nil || n.Body != "First draft." {
		t.Fatalf("restore: %v %+v", err, n)
	}
	a.LeaveScene(s1)
	if v := bodies(s1); len(v) != 3 {
		t.Fatalf("after restore: %q", v)
	}
	// Restoring over unsaved-as-version text keeps that text as a version.
	a.GetScene(s1)
	a.SaveScene(s1, "Edited after restoring.")
	if _, err := a.RestoreVersion(list[0].ID); err != nil {
		t.Fatal(err)
	}
	v := bodies(s1)
	if len(v) != 4 || v[0] != "Edited after restoring." {
		t.Fatalf("after second restore: %q", v)
	}
	vs, _ := a.SceneVersions(s1)
	if vs[0].Note == "" {
		t.Fatal("the version saved by restoring should say so")
	}
	a.SetVersionNote(vs[1].ID, "before beta readers")
	// Closing the book counts as leaving.
	a.SaveScene(s1, "Last words.")
	a.CloseBook()
	a.OpenBookAt(filepath.Join(dir, "Book.itp"))
	if v := bodies(s1); len(v) != 5 || v[0] != "Last words." {
		t.Fatalf("after closing: %q", v)
	}
	if vs, _ := a.SceneVersions(s1); vs[2].Note != "before beta readers" {
		t.Fatalf("note lost: %+v", vs)
	}
	a.CloseBook()
}

func TestPruneVersionsOnOpen(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(filepath.Join(dir, "recent.json"), filepath.Join(dir, "settings.json"))
	a.SetAppOptions(map[string]any{"backup.folder": filepath.Join(dir, "backups"), "revisions.auto_delete": "30d"})
	info, _ := a.CreateBookAt(filepath.Join(dir, "Book.itp"), "Book", "")
	s := storyOf(info.Tree)[0].Children[0].ID
	old := time.Now().AddDate(0, -3, 0)
	a.book.AddRevision(s, "old 1", old)
	a.book.AddRevision(s, "old 2", old.Add(time.Minute))
	a.CloseBook()
	a.OpenBookAt(filepath.Join(dir, "Book.itp"))
	if l, _ := a.SceneVersions(s); len(l) != 1 {
		t.Fatalf("%d versions left, want the newest only", len(l))
	}
	if err := a.SetAppOptions(map[string]any{"revisions.auto_delete": "2w"}); err == nil {
		t.Fatal("2w accepted")
	}
	a.CloseBook()
}
