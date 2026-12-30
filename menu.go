package main

import (
	"path/filepath"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/importer"
)

// Menu commands are sent to the frontend as a "menu" event with one of these
// names; the frontend runs the same code as its own buttons.
const (
	cmdNew    = "new"
	cmdOpen   = "open"
	cmdSaveAs = "saveAs"
	cmdClose  = "close"

	cmdBackupNow = "backupNow"
	cmdRestore   = "restoreBackup"

	cmdAppOptions  = "appOptions"
	cmdBookOptions = "bookOptions"

	cmdExportEpub = "exportEpub"

	cmdCheckSpelling = "checkSpelling"
	cmdDictionaries  = "dictionaries"
)

// buildMenu makes the application menu. Items that need an open book are
// kept on the App so they can be enabled and disabled.
func (a *App) buildMenu() *menu.Menu {
	m := menu.NewMenu()
	if goruntime.GOOS == "darwin" {
		m.Append(menu.AppMenu()) // the macOS application menu (About, Quit)
	}

	send := func(cmd string) menu.Callback {
		return func(*menu.CallbackData) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "menu", cmd)
			}
		}
	}

	file := m.AddSubmenu("File")
	file.AddText("New Book…", keys.CmdOrCtrl("n"), send(cmdNew))
	// Import From: one item per format, from the importer's list. Choosing
	// one sends "menu:import" with the format's id; the frontend opens the
	// New book dialog set to import that kind of file.
	imp := file.AddSubmenu("Import From")
	for _, f := range importer.Formats() {
		id := f.ID
		imp.AddText(f.Name+"…", nil, func(*menu.CallbackData) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "menu:import", id)
			}
		})
	}
	file.AddText("Open…", keys.CmdOrCtrl("o"), send(cmdOpen))
	a.recentMenu = file.AddSubmenu("Open Recent")
	a.fillRecentMenu()
	file.AddSeparator()
	a.bookItems = []*menu.MenuItem{
		file.AddText("Save As…", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), send(cmdSaveAs)),
		file.AddText("Close Book", keys.CmdOrCtrl("w"), send(cmdClose)),
	}
	file.AddSeparator()
	a.bookItems = append(a.bookItems, file.AddText("Back Up Now", keys.Combo("b", keys.CmdOrCtrlKey, keys.ShiftKey), send(cmdBackupNow)))
	file.AddText("Restore from Backup…", nil, send(cmdRestore))
	if goruntime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })
	}
	if goruntime.GOOS == "darwin" {
		m.Append(menu.EditMenu()) // copy and paste need this on macOS
	} else {
		a.addEditMenu(m)
	}

	// Tools: Check Spelling and its dictionaries (more later: search).
	tools := m.AddSubmenu("Tools")
	a.bookItems = append(a.bookItems, tools.AddText("Check Spelling…", keys.Key("f7"), send(cmdCheckSpelling)))
	tools.AddText("Dictionaries…", nil, send(cmdDictionaries))

	// Publish: the exports (ePub now; LaTeX and PDF later).
	publish := m.AddSubmenu("Publish")
	a.bookItems = append(a.bookItems, publish.AddText("Export ePub…", nil, send(cmdExportEpub)))

	opts := m.AddSubmenu("Options")
	if goruntime.GOOS == "windows" {
		// Wails names the comma key "OEMComma" in Windows menus, so write the
		// shortcut into the label instead (text after a tab is shown right
		// aligned, like a real shortcut). The frontend catches Ctrl+, itself.
		opts.AddText("App Options…\tCtrl+,", nil, send(cmdAppOptions))
	} else {
		opts.AddText("App Options…", keys.CmdOrCtrl(","), send(cmdAppOptions))
	}
	a.bookItems = append(a.bookItems, opts.AddText("Book Options…", nil, send(cmdBookOptions)))
	a.setBookItems(false)
	return m
}

// setBookItems enables the menu items that need an open book.
func (a *App) setBookItems(open bool) {
	for _, it := range a.bookItems {
		it.Disabled = !open
	}
	a.updateMenu()
}

// updateMenu shows changes to the menu. On macOS Wails builds the whole
// menu again, with the native Edit items enabled, so they are greyed out
// again from the last edit state.
func (a *App) updateMenu() {
	if a.ctx == nil {
		return
	}
	runtime.MenuUpdateApplicationMenu(a.ctx)
	a.editMu.Lock()
	can := a.editCan
	a.editMu.Unlock()
	setNativeEditMenu(can)
}

// fillRecentMenu lists the recent books that still exist. Choosing one sends
// a "menu:openRecent" event with its path, so the frontend can save the open
// scene before switching books.
func (a *App) fillRecentMenu() {
	m := a.recentMenu
	if m == nil {
		return
	}
	m.Items = nil
	n := 0
	for _, e := range a.recent.Entries() {
		if !e.Exists {
			continue
		}
		path := e.Path
		label := e.Title
		if label == "" {
			label = filepath.Base(path)
		}
		m.AddText(label+"  ("+filepath.Base(path)+")", nil, func(*menu.CallbackData) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "menu:openRecent", path)
			}
		})
		n++
	}
	if n == 0 {
		it := m.AddText("No recent books", nil, nil)
		it.Disabled = true
	}
}

// refreshRecentMenu rebuilds File > Open Recent after the list changes.
func (a *App) refreshRecentMenu() {
	a.fillRecentMenu()
	a.updateMenu()
}

// addEditMenu adds Edit (Undo, Redo, Cut, Copy, Paste, Select All) on
// Windows and Linux. Its items have no real shortcuts: a menu shortcut
// would take the key before the page sees it, and the editor's own keys
// (with its Word-like copy and paste) must keep working. The shortcut is
// written into the label instead, and clicking an item sends an "edit"
// event that the page runs on the scene (or the text box) in use.
func (a *App) addEditMenu(m *menu.Menu) {
	edit := m.AddSubmenu("Edit")
	a.editItems = map[string]*menu.MenuItem{}
	item := func(label, shortcut, cmd string) {
		it := edit.AddText(shortcutLabel(label, shortcut), nil, func(*menu.CallbackData) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "edit", cmd)
			}
		})
		it.Disabled = true // until the page says what can be done (SetEditState)
		a.editItems[cmd] = it
	}
	item("Undo", "Ctrl+Z", "undo")
	item("Redo", "Ctrl+Y", "redo")
	edit.AddSeparator()
	item("Cut", "Ctrl+X", "cut")
	item("Copy", "Ctrl+C", "copy")
	item("Paste", "Ctrl+V", "paste")
	edit.AddSeparator()
	item("Select All", "Ctrl+A", "selectAll")
}

// shortcutLabel writes a shortcut into a menu label: after a tab on
// Windows (shown right-aligned, like a real shortcut), in brackets on Linux.
func shortcutLabel(label, shortcut string) string {
	if goruntime.GOOS == "windows" {
		return label + "\t" + shortcut
	}
	return label + "   (" + shortcut + ")"
}

// SetEditState greys out the Edit menu's items that cannot be used now; the
// page calls it when that changes (a selection made or cleared, nothing
// left to undo, no text to edit). can maps a command ("undo", "redo",
// "cut", "copy", "paste", "selectAll") to whether it can be used.
//
// "dialog" is set when that is a text box in a dialog. The Windows/Linux
// Edit menu can't reach one (its clicks go to the page, which leaves
// dialogs alone), so there everything is off. macOS's native Edit menu acts
// on whatever has the focus and also gives every text box its Cmd+C, Cmd+V…
// keys, so there it follows the text box (setNativeEditMenu).
func (a *App) SetEditState(can map[string]bool) {
	a.editMu.Lock()
	a.editCan = can
	a.editMu.Unlock()
	setNativeEditMenu(can) // macOS; its menu has no editItems
	changed := false
	for cmd, it := range a.editItems {
		if off := !can[cmd] || can["dialog"]; it.Disabled != off {
			it.Disabled = off
			changed = true
		}
	}
	if changed && a.ctx != nil {
		runtime.MenuUpdateApplicationMenu(a.ctx)
	}
}
