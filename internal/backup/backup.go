// Package backup makes and prunes backup copies of book files.
//
// A backup is a full copy of the book made with VACUUM INTO (compacted and
// consistent while the book is open), named <title>-<yyyymmdd-hhmmss>.itp in
// the backup folder. Pruning keeps the newest few of each book plus the
// newest of each of the last seven days, and deletes the rest.
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Ext is the extension of backup files (they are book files).
const Ext = ".itp"

const stamp = "20060102-150405"

// Source is what is backed up: the open book.
type Source interface {
	BackupTo(path string) error
}

// DefaultFolder is where backups go when the author has not chosen a
// folder: "Idea to Press Backups" in the Documents folder.
func DefaultFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	docs := filepath.Join(home, "Documents")
	if fi, err := os.Stat(docs); err != nil || !fi.IsDir() {
		docs = home
	}
	return filepath.Join(docs, "Idea to Press Backups")
}

var unsafeChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// FileTitle is the book title as used in backup file names.
func FileTitle(title string) string {
	t := strings.TrimSpace(unsafeChars.ReplaceAllString(title, " "))
	t = strings.Join(strings.Fields(t), " ")
	t = strings.TrimRight(t, ". ")
	if r := []rune(t); len(r) > 60 {
		t = strings.TrimSpace(string(r[:60]))
	}
	if t == "" {
		t = "Untitled"
	}
	return t
}

// Make backs src up into folder (created if missing) and returns the new
// file's path.
func Make(src Source, folder, title string, now time.Time) (string, error) {
	if folder == "" {
		return "", fmt.Errorf("no backup folder")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(folder, FileTitle(title)+"-"+now.Format(stamp))
	path := base + Ext
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = fmt.Sprintf("%s-%d%s", base, i, Ext)
	}
	if err := src.BackupTo(path); err != nil {
		os.Remove(path) // a half-written copy is no backup
		return "", err
	}
	return path, nil
}

// File is one backup of a book.
type File struct {
	Path string
	Time time.Time
}

// List returns the backups of the book titled title in folder, newest first.
func List(folder, title string) ([]File, error) {
	entries, err := os.ReadDir(folder)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prefix := FileTitle(title) + "-"
	var out []File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, Ext) {
			continue
		}
		rest := strings.TrimSuffix(strings.TrimPrefix(name, prefix), Ext)
		if len(rest) < len(stamp) {
			continue
		}
		if tail := rest[len(stamp):]; tail != "" && !regexp.MustCompile(`^-\d+$`).MatchString(tail) {
			continue // another book whose title starts like this one
		}
		t, err := time.ParseInLocation(stamp, rest[:len(stamp)], time.Local)
		if err != nil {
			continue
		}
		out = append(out, File{Path: filepath.Join(folder, name), Time: t})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.After(out[j].Time)
		}
		// Same second: "-2", "-3" were made later.
		if len(out[i].Path) != len(out[j].Path) {
			return len(out[i].Path) > len(out[j].Path)
		}
		return out[i].Path > out[j].Path
	})
	return out, nil
}

// Prune deletes the book's old backups, keeping the newest keep and the
// newest of each of the last seven days. It returns how many it deleted.
func Prune(folder, title string, keep int, now time.Time) (int, error) {
	files, err := List(folder, title)
	if err != nil {
		return 0, err
	}
	weekAgo := now.AddDate(0, 0, -7)
	days := map[string]bool{}
	deleted := 0
	for i, f := range files {
		day := f.Time.Format("20060102")
		keepIt := i < keep
		if !days[day] && f.Time.After(weekAgo) {
			keepIt = true
		}
		days[day] = true
		if keepIt {
			continue
		}
		if err := os.Remove(f.Path); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
