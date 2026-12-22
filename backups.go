package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/backup"
	"ideatopress/internal/settings"
)

// How backups work (see internal/backup): while a book is open, it is
// backed up every backup.interval if it changed since its last backup, and
// on closing it (closing, opening another book, quitting) if backup.on_exit
// is on. A failed backup is reported to the page ("backup" event) and never
// stops writing.

// backupCheckEvery is how often the timer looks whether a backup is due.
const backupCheckEvery = 30 * time.Second

// BackupStatus is the last backup, for the page.
type BackupStatus struct {
	OK    bool   `json:"ok"`
	Time  string `json:"time"`  // when, RFC 3339
	Path  string `json:"path"`  // the backup file, when OK
	Error string `json:"error"` // why it failed, when not OK
}

// BackupInfo describes the backup settings in effect, for App Options.
type BackupInfo struct {
	Folder        string       `json:"folder"`        // the folder in use
	DefaultFolder string       `json:"defaultFolder"` // used when none is chosen
	SameDrive     bool         `json:"sameDrive"`     // folder is on the open book's drive
	Count         int          `json:"count"`         // backups of the open book there
	Last          BackupStatus `json:"last"`
}

type backupState struct {
	last    time.Time // last backup of the open book (or when it was opened)
	changes int64     // the book's change count at that time; -1 = back up when due
	status  BackupStatus
}

// backupFolder is the folder in use: the App Option, or the default.
func (a *App) backupFolder() string {
	if f := strings.TrimSpace(a.settings.String(settings.BackupFolder)); f != "" {
		return f
	}
	return backup.DefaultFolder()
}

// backupOpened is called with a.mu held when a book has been opened: it is
// backed up when the interval has passed and it has changed, or at the next
// check if it has no backup yet.
func (a *App) backupOpened() {
	a.backup = backupState{last: time.Now(), changes: -1}
	if a.book == nil {
		return
	}
	if n, err := a.book.Changes(); err == nil {
		a.backup.changes = n
	}
	m, err := a.book.Meta()
	if err != nil {
		return
	}
	if files, _ := backup.List(a.backupFolder(), m.Title); len(files) == 0 {
		a.backup.changes, a.backup.last = -1, time.Time{}
	}
}

// backupLocked backs the open book up, with a.mu held. Unless force, it
// does nothing when the book has not changed since its last backup.
func (a *App) backupLocked(force bool) *BackupStatus {
	if a.book == nil {
		return nil
	}
	n, err := a.book.Changes()
	if err == nil && !force && n == a.backup.changes {
		return nil
	}
	now := time.Now()
	st := BackupStatus{Time: now.Format(time.RFC3339)}
	m, merr := a.book.Meta()
	if merr != nil {
		err = merr
	}
	if err == nil {
		folder := a.backupFolder()
		st.Path, err = backup.Make(a.book, folder, m.Title, now)
		if err == nil {
			keep := a.optInt(settings.BackupKeep)
			if keep < 1 {
				keep = 10
			}
			backup.Prune(folder, m.Title, keep, now) // a failed clean-up is no failed backup
		}
	}
	if err != nil {
		st.Error = fmt.Sprintf("The book could not be backed up: %v. Your writing is still saved in the book file; check the backup folder in App Options.", err)
	} else {
		st.OK = true
		a.backup.changes = n
	}
	a.backup.last = now // also after a failure, so it is retried at the next interval, not every check
	a.backup.status = st
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "backup", st)
	}
	return &st
}

// backupOnClose backs up the open book before it is closed, if
// backup.on_exit is on. a.mu must be held.
func (a *App) backupOnClose() {
	if a.optBool(settings.BackupOnExit) {
		a.backupLocked(false)
	}
}

// backupTimer runs for the life of the app, backing up the open book when
// its interval has passed.
func (a *App) backupTimer() {
	t := time.NewTicker(backupCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			a.backupIfDue(time.Now())
		}
	}
}

func (a *App) backupIfDue(now time.Time) {
	every, err := time.ParseDuration(a.optString(settings.BackupInterval))
	if err != nil || every <= 0 { // "off"
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book != nil && now.Sub(a.backup.last) >= every {
		a.backupLocked(false)
	}
}

// BackupNow backs the open book up at once, changed or not (File > Back Up
// Now). The status says whether it worked.
func (a *App) BackupNow() (*BackupStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	return a.backupLocked(true), nil
}

// BackupInfo returns the backup folder in use and the last backup.
func (a *App) BackupInfo() BackupInfo {
	info := BackupInfo{Folder: a.backupFolder(), DefaultFolder: backup.DefaultFolder()}
	a.mu.Lock()
	defer a.mu.Unlock()
	info.Last = a.backup.status
	if a.book != nil {
		info.SameDrive = backup.SameVolume(info.Folder, a.book.Path())
		if m, err := a.book.Meta(); err == nil {
			files, _ := backup.List(info.Folder, m.Title)
			info.Count = len(files)
		}
	}
	return info
}

// SameDriveAsBook reports whether folder is on the open book's drive (App
// Options warns: a backup there is lost with the drive).
func (a *App) SameDriveAsBook(folder string) bool {
	if strings.TrimSpace(folder) == "" {
		folder = backup.DefaultFolder()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.book != nil && backup.SameVolume(folder, a.book.Path())
}

// ChooseBackupFolder asks for a folder; "" means cancelled.
func (a *App) ChooseBackupFolder(current string) (string, error) {
	if strings.TrimSpace(current) == "" {
		current = backup.DefaultFolder()
	}
	if _, err := os.Stat(current); err != nil {
		current = ""
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "Backup folder",
		DefaultDirectory:     current,
		CanCreateDirectories: true,
	})
}

// RestoreBackup asks for a backup, then where to save it as a book of its
// own, and opens that copy. The backup and the open book are left as they
// are. nil means cancelled.
func (a *App) RestoreBackup() (*BookInfo, error) {
	folder := a.backupFolder()
	if _, err := os.Stat(folder); err != nil {
		folder = ""
	}
	src, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Restore from backup",
		DefaultDirectory: folder,
		Filters:          openFilters,
	})
	if err != nil || src == "" {
		return nil, err
	}
	dir := ""
	a.mu.Lock()
	if a.book != nil {
		dir = filepath.Dir(a.book.Path())
	}
	a.mu.Unlock()
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + " (restored)" + FileExt
	dst, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Save the restored book as",
		DefaultDirectory: dir,
		DefaultFilename:  name,
		Filters:          saveFilters,
	})
	if err != nil || dst == "" {
		return nil, err
	}
	return a.RestoreBackupTo(src, withExt(dst))
}

// RestoreBackupTo copies the backup src to dst (which must not be src or
// the open book) and opens the copy.
func (a *App) RestoreBackupTo(src, dst string) (*BookInfo, error) {
	same := func(x, y string) bool {
		ax, _ := filepath.Abs(x)
		ay, _ := filepath.Abs(y)
		return strings.EqualFold(ax, ay)
	}
	a.mu.Lock()
	open := ""
	if a.book != nil {
		open = a.book.Path()
	}
	a.mu.Unlock()
	if same(src, dst) || (open != "" && same(dst, open)) {
		return nil, fmt.Errorf("choose a new file for the restored book, not the backup or the open book")
	}
	if err := copyFile(src, dst); err != nil {
		return nil, err
	}
	return a.OpenBookAt(dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}
