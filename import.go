package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ideatopress/internal/importer"
	"ideatopress/internal/store"
)

// ImportPreview tells the author what importing a file will make, before
// the book is created.
type ImportPreview struct {
	Path   string `json:"path"`
	Name   string `json:"name"` // file name, shown in the dialog
	Title  string `json:"title"`
	Author string `json:"author"`
	importer.Summary
}

// ImportFormats lists the kinds of file that can be imported (File >
// Import From and the New book dialog are built from it).
func (a *App) ImportFormats() []importer.Format { return importer.Formats() }

// ChooseImportFile asks for a file to import (formatID "" = any known
// format) and reads it. nil means the user cancelled.
func (a *App) ChooseImportFile(formatID string) (*ImportPreview, error) {
	title := "Import a file"
	if f := importer.FormatByID(formatID); f != nil {
		title = "Import " + f.Name
	}
	// The filter also shows files that can't be imported yet (.doc), so
	// choosing one explains what to do; its label names only real formats.
	var patterns, shown []string
	for _, ext := range importer.DialogExtensions(formatID) {
		patterns = append(patterns, "*"+ext)
	}
	for _, f := range importer.Formats() {
		if formatID == "" || f.ID == formatID {
			for _, ext := range f.Extensions {
				shown = append(shown, "*"+ext)
			}
		}
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: title,
		Filters: []runtime.FileFilter{
			{DisplayName: "Files that can be imported (" + strings.Join(shown, ", ") + ")", Pattern: strings.Join(patterns, ";")},
			{DisplayName: "All files", Pattern: "*"},
		},
	})
	if err != nil || path == "" {
		return nil, err
	}
	return a.PreviewImport(path)
}

// PreviewImport reads a file to import and says what it will make.
func (a *App) PreviewImport(path string) (*ImportPreview, error) {
	res, err := a.readImport(path)
	if err != nil {
		return nil, err
	}
	return &ImportPreview{Path: path, Name: filepath.Base(path), Title: res.Title, Author: res.Author, Summary: res.Summary}, nil
}

// readImport reads and builds a file, keeping the result so Import need
// not read it twice.
func (a *App) readImport(path string) (*importer.Result, error) {
	a.mu.Lock()
	if a.lastImport != nil && a.lastImportPath == path {
		res := a.lastImport
		a.mu.Unlock()
		return res, nil
	}
	a.mu.Unlock()
	doc, err := importer.Read(path)
	if err != nil {
		return nil, err
	}
	res := importer.Build(doc)
	a.mu.Lock()
	a.lastImport, a.lastImportPath = res, path
	a.mu.Unlock()
	return res, nil
}

// ImportBook asks where to save a new book, then makes it from the file at
// srcPath with the given title and author. nil means the user cancelled.
func (a *App) ImportBook(srcPath, title, author string) (*BookInfo, error) {
	if _, err := a.readImport(srcPath); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(title)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Save the imported book",
		DefaultFilename:  name + FileExt,
		DefaultDirectory: filepath.Dir(srcPath),
		Filters:          saveFilters,
	})
	if err != nil || path == "" {
		return nil, err
	}
	return a.ImportBookAt(srcPath, withExt(path), title, author)
}

// ImportBookAt makes a new book at path from the file at srcPath and opens it.
func (a *App) ImportBookAt(srcPath, path, title, author string) (*BookInfo, error) {
	res, err := a.readImport(srcPath)
	if err != nil {
		return nil, err
	}
	b, err := store.Create(path, store.Meta{Title: title, Author: author})
	if err != nil {
		return nil, err
	}
	err = b.AddTree(0, res.Nodes, res.Images)
	if err == nil {
		err = starterPages(b, title, author)
	}
	if err != nil {
		b.Close()
		os.Remove(path) // nothing was imported: don't leave an empty book behind
		return nil, err
	}
	a.mu.Lock()
	a.lastImport, a.lastImportPath = nil, ""
	a.mu.Unlock()
	return a.swap(b)
}
