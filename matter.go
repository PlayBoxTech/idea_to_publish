package main

import (
	"encoding/json"
	"strings"
	"time"

	"ideatopress/internal/store"
)

// Front Matter and Back Matter: every book has both folders (made by the
// book file's schema). A new book starts with a Title page and a Copyright
// page in Front Matter; the author adds the rest.

// starterPages adds a new book's Title page and Copyright page.
func starterPages(b *store.Book, title, author string) error {
	front, _, err := b.MatterIDs()
	if err != nil {
		return err
	}
	if _, err := b.AddPage(front, "Title Page", titlePageText(title, author)); err != nil {
		return err
	}
	_, err = b.AddPage(front, "Copyright", defaultCopyright(author, time.Now().Year()))
	return err
}

// titlePageText is a title page's Markdown: the title in bold and the
// author, centred.
func titlePageText(title, author string) string {
	lines := []string{"::: center"}
	if t := strings.TrimSpace(title); t != "" {
		lines = append(lines, "**"+escapeMarkdown(t)+"**", "")
	}
	if a := strings.TrimSpace(author); a != "" {
		lines = append(lines, escapeMarkdown(a))
	}
	return strings.Join(append(lines, ":::"), "\n")
}

var markdownMarks = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, "`", "\\`")

func escapeMarkdown(s string) string { return markdownMarks.Replace(s) }

// legacyExport is what the Export ePub window kept before the matter
// folders existed: its pages move into the folders when a book is
// upgraded.
type legacyExport struct {
	TitlePage      *bool `json:"titlePage"`
	Copyright      *bool `json:"copyright"`
	CopyrightText  string
	Dedication     bool
	DedicationText string
	Pages          []struct {
		Title string
		Text  string
		Back  bool
		On    bool
	}
}

// matterFromExport fills the folders of a book just upgraded to have them:
// the pages its ePub export used to make (a title page and a copyright
// page unless they were switched off, the dedication, the author's own
// pages), so the next export looks the same. Pages that were switched off
// are kept too, so no text is lost; their notes say so.
func matterFromExport(b *store.Book) error {
	front, back, err := b.MatterIDs()
	if err != nil {
		return err
	}
	m, err := b.Meta()
	if err != nil {
		return err
	}
	raw, err := b.MetaValue(store.EpubSettingsKey)
	if err != nil {
		return err
	}
	var old legacyExport
	if raw != "" {
		json.Unmarshal([]byte(raw), &old) // a damaged value: start from the defaults
	}
	type page struct {
		folder      int64
		title, text string
		off         bool
	}
	var pages []page
	if old.TitlePage == nil || *old.TitlePage {
		pages = append(pages, page{front, "Title Page", titlePageText(m.Title, m.Author), false})
	}
	copyright := old.CopyrightText
	if strings.TrimSpace(copyright) == "" {
		copyright = defaultCopyright(m.Author, time.Now().Year())
	}
	if old.Copyright == nil || *old.Copyright {
		pages = append(pages, page{front, "Copyright", copyright, false})
	} else if old.CopyrightText != "" {
		pages = append(pages, page{front, "Copyright", copyright, true})
	}
	if strings.TrimSpace(old.DedicationText) != "" {
		pages = append(pages, page{front, "Dedication", old.DedicationText, !old.Dedication})
	}
	for _, p := range old.Pages {
		if strings.TrimSpace(p.Title) == "" && strings.TrimSpace(p.Text) == "" {
			continue
		}
		folder := front
		if p.Back {
			folder = back
		}
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = "Page"
		}
		pages = append(pages, page{folder, title, p.Text, !p.On})
	}
	for _, p := range pages {
		n, err := b.AddPage(p.folder, p.title, p.text)
		if err != nil {
			return err
		}
		if p.off {
			if err := b.SetNotes(n.ID, "This page was switched off in Export ePub before pages moved here, so it was not in the ePub. Delete it if it isn't wanted."); err != nil {
				return err
			}
		}
	}
	if raw == "" {
		return nil
	}
	// Keep the rest of the export settings, without the pages.
	var s EpubSettings
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return b.SetMetaValue(store.EpubSettingsKey, string(data))
}
