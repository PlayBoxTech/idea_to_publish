package main

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/settings"
	"ideatopress/internal/theme"
)

// The first-run wizard: shown once, when settings.json does not exist yet.
// Finishing or skipping it writes the file (even with every choice left
// at its default), so it does not come back. See CLAUDE.md.

// NeedsSetup reports whether the first-run wizard should be shown.
func (a *App) NeedsSetup() bool { return !a.settings.Exists() }

// FinishSetup saves the wizard's choices (none when it was skipped).
func (a *App) FinishSetup(values map[string]any) error {
	if values == nil {
		values = map[string]any{}
	}
	if err := a.settings.Set(values); err != nil {
		return err
	}
	a.themeChanged()
	return nil
}

// themeMode is light or dark: the appearance.theme option, or the
// system's when it says to follow the system.
func (a *App) themeMode() string {
	switch a.settings.String(settings.Theme) {
	case "light":
		return theme.Light
	case "dark":
		return theme.Dark
	}
	return theme.Detect()
}

// themeChanged tells the page the light/dark mode to show, after the
// option changed.
func (a *App) themeChanged() {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "theme:changed", a.themeMode())
	}
}

// booksFolder is where New Book and Open start: the books.folder option,
// if that folder exists ("" lets the system dialog choose).
func (a *App) booksFolder() string {
	f := strings.TrimSpace(a.settings.String(settings.BooksFolder))
	if f == "" {
		return ""
	}
	if st, err := os.Stat(f); err != nil || !st.IsDir() {
		return ""
	}
	return f
}

// ChooseBooksFolder asks for the folder where books are usually kept.
// "" means cancelled.
func (a *App) ChooseBooksFolder(current string) (string, error) {
	if st, err := os.Stat(current); err != nil || !st.IsDir() {
		current = ""
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "Folder for your books",
		DefaultDirectory:     current,
		CanCreateDirectories: true,
	})
}

// SystemTheme is the system's own light or dark, whatever appearance.theme
// says (the wizard previews "Follow the system" with it).
func (a *App) SystemTheme() string { return theme.Detect() }
