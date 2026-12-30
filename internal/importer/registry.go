package importer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Reader reads one file format into a Document.
type Reader func(path string) (*Document, error)

// Format is one kind of file that can be imported.
type Format struct {
	ID         string   `json:"id"`         // e.g. "docx"
	Name       string   `json:"name"`       // shown in menus, e.g. "Word Document (.docx)"
	Extensions []string `json:"extensions"` // lower case, with the dot
	Folder     bool     `json:"folder"`     // a folder is chosen, not a file
	read       Reader
}

// formats lists everything that can be imported, in menu order.
// Adding a format: write its Reader and add a line here.
var formats = []Format{
	{ID: "docx", Name: "Word Document (.docx)", Extensions: []string{".docx"}, read: ReadDOCX},
	{ID: "odt", Name: "OpenDocument Text (.odt)", Extensions: []string{".odt"}, read: ReadODT},
	{ID: "markdown", Name: "Markdown (.md)", Extensions: []string{".md", ".markdown"}, read: ReadMarkdown},
	{ID: "mdfolder", Name: "Folder of Markdown Files (Obsidian)", Folder: true, read: ReadMarkdownFolder},
}

// notSupported names files people may try that can't be read, with what to
// do instead. They are offered in the file dialog (alongside format With) so
// the message can be shown.
var notSupported = []struct{ Ext, With, Message string }{
	{".doc", "docx", "This is an older Word file (.doc), which can't be imported yet. " +
		"Open it in Word or LibreOffice, save it as a Word Document (.docx), and import that."},
}

// ErrUnknownFormat is returned for a file no reader handles.
var ErrUnknownFormat = errors.New("this kind of file can't be imported")

// Formats lists the formats that can be imported.
func Formats() []Format { return formats }

// FormatByID finds a format, or returns nil.
func FormatByID(id string) *Format {
	for i := range formats {
		if formats[i].ID == id {
			return &formats[i]
		}
	}
	return nil
}

// DialogExtensions lists the extensions to offer in the file dialog for
// format id ("" = every format), including the not supported ones.
func DialogExtensions(id string) []string {
	var exts []string
	for _, f := range formats {
		if id == "" || f.ID == id {
			exts = append(exts, f.Extensions...)
		}
	}
	for _, n := range notSupported {
		if id == "" || n.With == id {
			exts = append(exts, n.Ext)
		}
	}
	return exts
}

// Read reads path with the reader for its extension, or a folder with the
// reader for folders.
func Read(path string) (*Document, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		for _, f := range formats {
			if f.Folder {
				doc, err := f.read(path)
				if err != nil {
					return nil, fmt.Errorf("could not read %s: %w", filepath.Base(path), err)
				}
				return doc, nil
			}
		}
	}
	ext := strings.ToLower(filepath.Ext(path))
	for _, n := range notSupported {
		if n.Ext == ext {
			return nil, errors.New(n.Message)
		}
	}
	for _, f := range formats {
		for _, e := range f.Extensions {
			if e == ext {
				doc, err := f.read(path)
				if err != nil {
					return nil, fmt.Errorf("could not read %s: %w", filepath.Base(path), err)
				}
				return doc, nil
			}
		}
	}
	return nil, ErrUnknownFormat
}
