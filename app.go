package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/dictionary"
	"ideatopress/internal/importer"
	"ideatopress/internal/recent"
	"ideatopress/internal/settings"
	"ideatopress/internal/store"
	"ideatopress/internal/theme"
)

// FileExt is the extension of book files (an Idea to Press book is a
// SQLite database). OldFileExt is what 0.0.1 alpha used; such books still open.
const (
	FileExt    = ".itp"
	OldFileExt = ".sqlite"
)

var errNoBook = errors.New("no book is open")

// App holds the open book and is bound to the frontend: every exported
// method can be called from JavaScript.
type App struct {
	wordsFile string       // the personal spelling list, beside settings.json
	dicts     dictionaries // the downloaded spelling dictionaries, beside it too
	ctx       context.Context
	mu        sync.Mutex
	book      *store.Book

	bookItems  []*menu.MenuItem          // menu items that need an open book
	recentMenu *menu.Menu                // File > Open Recent
	editItems  map[string]*menu.MenuItem // Edit menu items by command (not on macOS)
	editMu     sync.Mutex
	editCan    map[string]bool // the page's last edit state (SetEditState)
	recent     *recent.List
	settings   *settings.Settings
	backup     backupState // the open book's backups (backups.go)
	scene      openScene   // the scene open in the editor (versions.go)
	bookOpts   bookOpts    // the open book's own options (bookoptions.go)
	startFile  string      // a book named on the command line (openfile.go)
	startAsked bool        // the page has asked for startFile (openfile.go)

	// The file last read for import, kept between preview and import.
	lastImport     *importer.Result
	lastImportPath string
}

// BookInfo describes the open book for the frontend.
type BookInfo struct {
	Path string        `json:"path"`
	Name string        `json:"name"`
	Meta store.Meta    `json:"meta"`
	Tree []*store.Node `json:"tree"`
	// Closed lists the parts and chapters closed in the sidebar.
	Closed []int64 `json:"closed"`
}

// NewApp makes the App. recentFile is where the recent-books list is kept,
// settingsFile where the App Options are.
func NewApp(recentFile, settingsFile string) *App {
	return &App{
		recent:    recent.New(recentFile),
		settings:  settings.New(settingsFile),
		wordsFile: filepath.Join(filepath.Dir(settingsFile), "words.txt"),
		dicts: dictionaries{store: dictionary.Store{
			Dir:   filepath.Join(filepath.Dir(settingsFile), "dictionaries"),
			Agent: "IdeaToPress/" + Version,
		}},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go theme.Watch(ctx, func(mode string) {
		if a.settings.String(settings.Theme) == "system" {
			runtime.EventsEmit(ctx, "theme:changed", mode)
		}
	})
	go a.backupTimer()
	setNativeEditMenu(nil) // macOS: off until the page says what can be done
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book != nil {
		a.leaveSceneLocked()
		a.backupOnClose()
		a.book.Close()
		a.book = nil
		a.bookOpts.set(nil)
	}
}

// Version returns the version as shown to people, e.g. "0.0.1 alpha".
// It comes from version.go.
func (a *App) Version() string { return VersionLabel() }

// Theme returns "light" or "dark": the appearance.theme option, or the OS
// setting when it follows the system.
func (a *App) Theme() string { return a.themeMode() }

var (
	saveFilters = []runtime.FileFilter{{DisplayName: "Idea to Press books (*" + FileExt + ")", Pattern: "*" + FileExt}}
	openFilters = []runtime.FileFilter{
		{DisplayName: "Idea to Press books (*" + FileExt + ")", Pattern: "*" + FileExt + ";*" + OldFileExt},
		{DisplayName: "All files", Pattern: "*"},
	}
)

// NewBook asks where to save a new book, then creates it. An empty path
// means the user cancelled.
func (a *App) NewBook(title, author string) (*BookInfo, error) {
	name := strings.TrimSpace(title)
	if name == "" {
		name = "Untitled"
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Create book",
		DefaultFilename:  name + FileExt,
		DefaultDirectory: a.booksFolder(),
		Filters:          saveFilters,
	})
	if err != nil || path == "" {
		return nil, err
	}
	return a.CreateBookAt(withExt(path), title, author)
}

// CreateBookAt creates a new book file at path and opens it. A new book
// starts with one chapter holding one scene, so there is somewhere to write,
// and a Title page and a Copyright page in Front Matter.
func (a *App) CreateBookAt(path, title, author string) (*BookInfo, error) {
	b, err := store.Create(path, store.Meta{Title: title, Author: author})
	if err != nil {
		return nil, err
	}
	ch, err := b.Add(store.KindChapter, 0, "Chapter 1")
	if err == nil {
		_, err = b.Add(store.KindScene, ch.ID, "Scene 1")
	}
	if err == nil {
		err = starterPages(b, title, author)
	}
	if err != nil {
		b.Close()
		return nil, err
	}
	return a.swap(b)
}

// OpenBook asks for a book file and opens it. nil means the user cancelled.
func (a *App) OpenBook() (*BookInfo, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Open book",
		Filters:          openFilters,
		DefaultDirectory: a.booksFolder(),
	})
	if err != nil || path == "" {
		return nil, err
	}
	return a.OpenBookAt(path)
}

// OpenBookAt opens the book file at path.
func (a *App) OpenBookAt(path string) (*BookInfo, error) {
	b, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	if v := b.UpgradedFrom(); v > 0 && v < 6 {
		// The book just got its Front Matter and Back Matter folders:
		// fill them with the pages its ePub export used to make.
		if err := matterFromExport(b); err != nil {
			b.Close()
			return nil, fmt.Errorf("moving the export's pages into Front Matter: %w", err)
		}
	}
	return a.swap(b)
}

// SaveBookAs asks for a new file name and writes a copy there, then keeps
// working in the copy. Edits are saved as they happen, so there is no plain
// Save.
func (a *App) SaveBookAs() (*BookInfo, error) {
	a.mu.Lock()
	b := a.book
	a.mu.Unlock()
	if b == nil {
		return nil, errNoBook
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save book as",
		DefaultFilename: strings.TrimSuffix(filepath.Base(b.Path()), filepath.Ext(b.Path())) + FileExt,
		Filters:         saveFilters,
	})
	if err != nil || path == "" {
		return nil, err
	}
	path = withExt(path)
	if err := b.SaveCopy(path); err != nil {
		return nil, err
	}
	return a.OpenBookAt(path)
}

// CloseBook closes the open book.
func (a *App) CloseBook() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil
	}
	a.leaveSceneLocked()
	a.backupOnClose()
	err := a.book.Close()
	a.book = nil
	a.bookOpts.set(nil)
	a.setTitle("")
	a.setBookItems(false)
	return err
}

func (a *App) swap(b *store.Book) (*BookInfo, error) {
	a.mu.Lock()
	if a.book != nil {
		a.leaveSceneLocked()
		a.backupOnClose()
		a.book.Close()
	}
	a.scene = openScene{}
	a.book = b
	a.loadBookOptions()
	a.backupOpened()
	a.pruneVersions()
	a.mu.Unlock()
	a.setBookItems(true)
	info, err := a.Book()
	if err == nil {
		a.recent.Add(info.Path, info.Meta.Title)
		a.refreshRecentMenu()
	}
	return info, err
}

// Book returns the open book's info and tree.
func (a *App) Book() (*BookInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	m, err := a.book.Meta()
	if err != nil {
		return nil, err
	}
	tree, err := a.book.Tree()
	if err != nil {
		return nil, err
	}
	closed, err := a.book.Closed()
	if err != nil {
		return nil, err
	}
	a.setTitle(m.Title)
	return &BookInfo{Path: a.book.Path(), Name: filepath.Base(a.book.Path()), Meta: m, Tree: tree, Closed: closed}, nil
}

// SetClosedNodes stores which parts and chapters are closed in the sidebar,
// so the book opens the same way next time.
func (a *App) SetClosedNodes(ids []int64) error {
	return a.with(func(b *store.Book) error { return b.SetClosed(ids) })
}

// AppOptions returns every App Option by name, with its current value
// (the default when it has not been changed).
func (a *App) AppOptions() map[string]any { return a.settings.All() }

// SetAppOptions changes App Options. Nothing is saved if any value is
// unknown or of the wrong type.
func (a *App) SetAppOptions(values map[string]any) error {
	if err := a.settings.Set(values); err != nil {
		return err
	}
	if _, ok := values[settings.Theme]; ok {
		a.themeChanged()
	}
	return nil
}

// RecentBooks returns the books opened most recently, newest first.
func (a *App) RecentBooks() []recent.Entry { return a.recent.Entries() }

// ForgetRecent takes a book off the recent list (the file is not touched).
func (a *App) ForgetRecent(path string) error {
	err := a.recent.Remove(path)
	a.refreshRecentMenu()
	return err
}

// SetMeta changes the book's title and author.
func (a *App) SetMeta(m store.Meta) error {
	return a.with(func(b *store.Book) error {
		if err := b.SetMeta(m); err != nil {
			return err
		}
		a.setTitle(m.Title)
		a.recent.SetTitle(b.Path(), m.Title)
		a.refreshRecentMenu()
		return nil
	})
}

// AddNode adds a part, chapter or scene under parentID (0 = top level).
func (a *App) AddNode(kind string, parentID int64, title string) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) (err error) {
		n, err = b.Add(kind, parentID, title)
		return err
	})
	return n, err
}

// RenameNode changes a node's title.
func (a *App) RenameNode(id int64, title string) error {
	return a.with(func(b *store.Book) error { return b.Rename(id, title) })
}

// DeleteNode removes a node and everything inside it.
func (a *App) DeleteNode(id int64) error {
	return a.with(func(b *store.Book) error { return b.Delete(id) })
}

// PromoteToPart turns a chapter into a part; the chapters after it, up to
// the next part, move inside it. Its scenes go into a new first chapter
// (keepScenes) or are deleted.
func (a *App) PromoteToPart(id int64, keepScenes bool) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) (err error) {
		n, err = b.PromoteToPart(id, keepScenes)
		return err
	})
	return n, err
}

// DemoteToChapter turns a part back into a chapter; its chapters move out
// after it (see store.DemoteToChapter).
func (a *App) DemoteToChapter(id int64) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) (err error) {
		n, err = b.DemoteToChapter(id)
		return err
	})
	return n, err
}

// MoveNode moves a node up (-1) or down (+1) among its siblings.
func (a *App) MoveNode(id int64, delta int) error {
	return a.with(func(b *store.Book) error { return b.MoveBy(id, delta) })
}

// MoveNodeTo puts a node under newParentID (0 = top level) at index (-1 = end).
func (a *App) MoveNodeTo(id, newParentID int64, index int) error {
	return a.with(func(b *store.Book) error { return b.MoveTo(id, newParentID, index) })
}

// GetScene returns a scene with its Markdown text.
func (a *App) GetScene(id int64) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) (err error) {
		n, err = b.GetScene(id)
		if err == nil {
			a.sceneOpened(n)
		}
		return err
	})
	return n, err
}

// SaveScene stores a scene's Markdown text and returns its word count.
func (a *App) SaveScene(id int64, markdown string) (int, error) {
	err := a.with(func(b *store.Book) error { return b.SetSceneText(id, markdown) })
	return store.CountWords(markdown), err
}

func (a *App) with(f func(b *store.Book) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return errNoBook
	}
	return f(a.book)
}

func (a *App) setTitle(bookTitle string) {
	if a.ctx == nil {
		return
	}
	t := AppName
	if strings.TrimSpace(bookTitle) != "" {
		t = bookTitle + " — " + AppName
	}
	runtime.WindowSetTitle(a.ctx, t)
}

func withExt(path string) string {
	if strings.EqualFold(filepath.Ext(path), FileExt) {
		return path
	}
	return path + FileExt
}

// SplitScene ends scene id with before and starts a new scene after it
// holding after ("Split scene here" in the editor). Returns the new scene.
func (a *App) SplitScene(id int64, before, after string) (*store.Node, error) {
	var n *store.Node
	err := a.with(func(b *store.Book) (err error) {
		n, err = b.SplitScene(id, before, after)
		return err
	})
	return n, err
}

// JoinScenes undoes SplitScene: scene first gets text back (the text as it
// was before the split) and scene second is deleted.
func (a *App) JoinScenes(first, second int64, text string) error {
	return a.with(func(b *store.Book) error { return b.JoinScenes(first, second, text) })
}
