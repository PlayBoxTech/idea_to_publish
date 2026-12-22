// Package epub writes a book as an EPUB 3.3 file.
//
// Layout inside the zip (OCF):
//
//	mimetype                  first, stored uncompressed
//	META-INF/container.xml    points at the package document
//	EPUB/package.opf          metadata, manifest, spine
//	EPUB/nav.xhtml            the contents (also the visible contents page)
//	EPUB/text/*.xhtml         cover, front pages, parts, chapters, notes, back pages
//	EPUB/css/book.css
//	EPUB/images/…, EPUB/fonts/…
package epub

import (
	"archive/zip"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"ideatopress/internal/store"
)

const (
	imageDir = "images"
	fontDir  = "fonts"
)

// Footnote placement.
const (
	NotesChapter = "chapter" // at the end of each chapter (pop-up footnotes)
	NotesBook    = "book"    // one Notes section after the last chapter
)

// Page is a page of the author's own before Chapter 1 or after the last
// chapter (an epigraph, a foreword, About the Author). Text is Markdown.
type Page struct {
	Title string
	Text  string
	Kind  string // epub:type, e.g. "dedication"; "" for an ordinary page
	Class string // extra CSS class for the page
}

// Book is everything an export needs.
type Book struct {
	Title, Author string
	Language      string // BCP 47, e.g. "en-US"
	Publisher     string
	ISBN          string
	Identifier    string // a UUID URN, kept by the book so readers know it again
	Modified      time.Time

	Cover     *store.Image // nil: none
	Front     []Page       // the Front Matter's pages: title page, copyright, dedication…
	Contents  bool         // a visible contents page, after the front matter
	Back      []Page // after the last chapter (and the notes)
	Footnotes string // NotesChapter or NotesBook

	Tree   []*store.Node    // parts, chapters, scenes
	Bodies map[int64]string // scene id -> Markdown
	Images map[string]bool  // the pictures the book holds
	Image  func(name string) (*store.Image, error)
	Styles []store.TextStyle // character fonts
	Font   func(id int64) (*store.Font, error)
}

// ErrEmpty is returned for a book with no chapters.
var ErrEmpty = errors.New("the book has no chapters to export")

// page is one XHTML file in reading order.
type page struct {
	id, file, title string // file: under text/
	body            string // inside <body>
	kind            string // epub:type of the body's section, for landmarks
	inToc           bool
	tocLevel        int // 1, or 2 for a chapter inside a part
	linear          bool
	props           string // manifest properties
}

// Write writes b as an EPUB to w. Notes are things the author should know
// (pictures left out, and why).
func Write(w io.Writer, b *Book) (notes []string, err error) {
	if !hasChapter(b.Tree) {
		return nil, ErrEmpty
	}
	if b.Language == "" {
		b.Language = "en"
	}
	if b.Footnotes == "" {
		b.Footnotes = NotesChapter
	}
	c := newConverter(b.Images)

	var pages []*page
	add := func(p *page) { pages = append(pages, p) }

	if b.Cover != nil {
		add(&page{id: "cover", file: "cover.xhtml", title: "Cover", kind: "cover", linear: true,
			body: `<section class="cover" epub:type="cover"><img src="../` + imageDir + `/` + escape(coverName(b.Cover)) +
				`" alt="` + escape(b.Title) + `"/></section>`})
	}
	for i, fp := range b.Front {
		p, err := c.ownPage(fp, fmt.Sprintf("front-%d", i+1))
		if err != nil {
			return nil, err
		}
		add(p)
	}
	tocAt := len(pages) // the contents page goes here, if wanted

	// Parts and chapters.
	notesFile := "notes.xhtml"
	if b.Footnotes == NotesBook {
		c.noteHref = notesFile
	}
	var bookNotes []note
	partN, chapN := 0, 0
	var chapter func(n *store.Node, level int) error
	chapter = func(n *store.Node, level int) error {
		chapN++
		file := fmt.Sprintf("chapter-%03d.xhtml", chapN)
		if b.Footnotes == NotesChapter {
			c.noteNum = 0
		}
		var parts []string
		var chapNotes []note
		for _, s := range n.Children {
			if s.Kind != store.KindScene {
				continue
			}
			html, ns, err := c.scene(b.Bodies[s.ID], file)
			if err != nil {
				return fmt.Errorf("scene %q in %q: %w", s.Title, n.Title, err)
			}
			if html != "" {
				parts = append(parts, html)
			}
			chapNotes = append(chapNotes, ns...)
		}
		body := `<section class="chapter" epub:type="chapter" role="doc-chapter"><h1>` + escape(n.Title) + `</h1>` +
			strings.Join(parts, `<p class="scene-break" role="separator">* * *</p>`)
		if b.Footnotes == NotesChapter && len(chapNotes) > 0 {
			body += `<section class="footnotes"><hr class="footnotes-rule"/>`
			for _, nt := range chapNotes {
				body += `<aside id="note-` + fmt.Sprint(nt.Num) + `" epub:type="footnote" role="doc-footnote">` +
					backlink(nt, "") + `</aside>`
			}
			body += `</section>`
		} else {
			bookNotes = append(bookNotes, chapNotes...)
		}
		add(&page{id: strings.TrimSuffix(file, ".xhtml"), file: file, title: n.Title, kind: "chapter",
			inToc: true, tocLevel: level, linear: true, body: body + `</section>`})
		return nil
	}
	for _, n := range b.Tree {
		switch n.Kind {
		case store.KindPart:
			partN++
			file := fmt.Sprintf("part-%02d.xhtml", partN)
			add(&page{id: strings.TrimSuffix(file, ".xhtml"), file: file, title: n.Title, kind: "part", inToc: true, tocLevel: 1, linear: true,
				body: `<section class="part" epub:type="part" role="doc-part"><h1>` + escape(n.Title) + `</h1></section>`})
			for _, ch := range n.Children {
				if ch.Kind == store.KindChapter {
					if err := chapter(ch, 2); err != nil {
						return nil, err
					}
				}
			}
		case store.KindChapter:
			if err := chapter(n, 1); err != nil {
				return nil, err
			}
		}
	}
	bodyStart := pages[tocAt].file

	if len(bookNotes) > 0 {
		body := `<section class="endnotes" epub:type="endnotes" role="doc-endnotes"><h1>Notes</h1><ol>`
		for _, nt := range bookNotes {
			body += `<li id="note-` + fmt.Sprint(nt.Num) + `" epub:type="endnote" role="doc-endnote">` + backlink(nt, nt.File) + `</li>`
		}
		add(&page{id: "notes", file: notesFile, title: "Notes", kind: "endnotes", inToc: true, tocLevel: 1, linear: true,
			body: body + `</ol></section>`})
	}
	for i, bp := range b.Back {
		p, err := c.ownPage(bp, fmt.Sprintf("back-%d", i+1))
		if err != nil {
			return nil, err
		}
		p.inToc, p.tocLevel = true, 1
		add(p)
	}

	// The contents page is nav.xhtml itself, placed in reading order when
	// wanted; readers always get the contents from it either way.
	nav := navPage(b, pages, bodyStart)
	if b.Contents {
		pages = append(pages[:tocAt], append([]*page{nav}, pages[tocAt:]...)...)
	}

	for name := range c.missing {
		notes = append(notes, "A picture the text refers to is not in the book and was left out: "+name)
	}
	sort.Strings(notes)

	// Pictures and fonts.
	type res struct {
		id, href, mime string
		data           []byte
		props          string
	}
	var resources []res
	if b.Cover != nil {
		if !coreImage(b.Cover.Mime) {
			return nil, fmt.Errorf("the cover must be a JPEG, PNG, GIF or WebP picture (it is %s)", b.Cover.Mime)
		}
		resources = append(resources, res{"cover-image", imageDir + "/" + coverName(b.Cover), b.Cover.Mime, b.Cover.Data, "cover-image"})
	}
	for i, name := range c.imageOrder {
		file := c.usedImages[name]
		im, err := b.Image(name)
		if err != nil {
			return nil, fmt.Errorf("picture %s: %w", name, err)
		}
		if !coreImage(im.Mime) {
			notes = append(notes, fmt.Sprintf("A picture in a format ePub can't hold (%s) was left out: %s", im.Mime, name))
			for _, p := range pages { // take it out of the pages too
				p.body = dropImage(p.body, file)
			}
			continue
		}
		resources = append(resources, res{fmt.Sprintf("img-%d", i+1), imageDir + "/" + file, im.Mime, im.Data, ""})
	}
	css := stylesheet
	fontIDs := map[int64]string{}
	var styleCSS []string
	for _, st := range b.Styles {
		if st.FontID == 0 || !c.usedStyles[st.Class] {
			continue
		}
		family, ok := fontIDs[st.FontID]
		if !ok {
			f, err := b.Font(st.FontID)
			if err != nil {
				return nil, fmt.Errorf("font for %q: %w", st.Name, err)
			}
			family = fmt.Sprintf("itp-font-%d", st.FontID)
			fontIDs[st.FontID] = family
			href := fmt.Sprintf("%s/font-%d%s", fontDir, st.FontID, fontExt(f.Mime))
			resources = append(resources, res{fmt.Sprintf("font-%d", st.FontID), href, f.Mime, f.Data, ""})
			css += fmt.Sprintf("@font-face { font-family: %q; src: url(%q); }\n", family, "../"+href)
		}
		styleCSS = append(styleCSS, fmt.Sprintf(".cs-%s { font-family: %q, serif; }\n", st.Class, family))
	}
	css += strings.Join(styleCSS, "")

	// The zip.
	z := zip.NewWriter(w)
	if err := writeStored(z, "mimetype", []byte("application/epub+zip")); err != nil {
		return nil, err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"META-INF/container.xml", []byte(containerXML)},
		{"EPUB/css/book.css", []byte(css)},
		{"EPUB/nav.xhtml", []byte(xhtml(b, nav, true))},
	}
	for _, p := range pages {
		if p == nav {
			continue
		}
		files = append(files, struct {
			name string
			data []byte
		}{"EPUB/text/" + p.file, []byte(xhtml(b, p, false))})
	}
	for _, r := range resources {
		files = append(files, struct {
			name string
			data []byte
		}{"EPUB/" + r.href, r.data})
	}

	// The package document.
	var man, spine strings.Builder
	man.WriteString(`    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
	man.WriteString(`    <item id="css" href="css/book.css" media-type="text/css"/>` + "\n")
	for _, p := range pages {
		if p == nav {
			spine.WriteString(`    <itemref idref="nav"/>` + "\n")
			continue
		}
		props := ""
		if p.props != "" {
			props = ` properties="` + p.props + `"`
		}
		man.WriteString(fmt.Sprintf(`    <item id="%s" href="text/%s" media-type="application/xhtml+xml"%s/>`+"\n", p.id, p.file, props))
		linear := ""
		if !p.linear {
			linear = ` linear="no"`
		}
		spine.WriteString(fmt.Sprintf(`    <itemref idref="%s"%s/>`+"\n", p.id, linear))
	}
	for _, r := range resources {
		props := ""
		if r.props != "" {
			props = ` properties="` + r.props + `"`
		}
		man.WriteString(fmt.Sprintf(`    <item id="%s" href="%s" media-type="%s"%s/>`+"\n", r.id, escape(r.href), r.mime, props))
	}
	files = append(files, struct {
		name string
		data []byte
	}{"EPUB/package.opf", []byte(packageOPF(b, len(c.imageOrder) > 0 || b.Cover != nil, man.String(), spine.String()))})

	for _, f := range files {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: b.Modified})
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(f.data); err != nil {
			return nil, err
		}
	}
	return notes, z.Close()
}

// ownPage renders a page of the author's own (Markdown text under a title).
// Its footnotes, if any, are at its end, numbered from 1 apart from the
// chapters'.
func (c *converter) ownPage(p Page, id string) (*page, error) {
	href, num := c.noteHref, c.noteNum
	c.noteHref, c.noteNum = "", 0
	html, notes, err := c.scene(p.Text, id+".xhtml")
	c.noteHref, c.noteNum = href, num
	if err != nil {
		return nil, fmt.Errorf("page %q: %w", p.Title, err)
	}
	if len(notes) > 0 {
		html += `<section class="footnotes"><hr class="footnotes-rule"/>`
		for _, nt := range notes {
			html += `<aside id="note-` + fmt.Sprint(nt.Num) + `" epub:type="footnote" role="doc-footnote">` + backlink(nt, "") + `</aside>`
		}
		html += `</section>`
	}
	kind := p.Kind
	attrs := ""
	if kind != "" {
		attrs = ` epub:type="` + kind + `"`
	}
	class := "page"
	if p.Class != "" {
		class += " " + p.Class
	}
	body := `<section class="` + class + `"` + attrs + `>`
	if strings.TrimSpace(p.Title) != "" {
		body += `<h1>` + escape(p.Title) + `</h1>`
	}
	return &page{id: id, file: id + ".xhtml", title: p.Title, kind: kind, linear: true, body: body + html + `</section>`}, nil
}

// MatterPage makes a Front Matter or Back Matter page from its title and
// text. Known titles give the page its role in the ePub (readers and
// stores use it) and its look: on a title page, copyright page,
// dedication or epigraph the title is not shown.
func MatterPage(title, text string) Page {
	p := Page{Title: strings.TrimSpace(title), Text: text}
	t := strings.ToLower(p.Title)
	for _, r := range pageRoles {
		if strings.Contains(t, r.match) {
			p.Kind, p.Class = r.kind, r.class
			break
		}
	}
	return p
}

var pageRoles = []struct{ match, kind, class string }{
	{"title page", "titlepage", "titlepage"},
	{"half title", "halftitlepage", "titlepage"},
	{"copyright", "copyright-page", "copyright"},
	{"dedicat", "dedication", "dedication"},
	{"epigraph", "epigraph", "epigraph"},
	{"acknowledg", "acknowledgments", ""},
	{"foreword", "foreword", ""},
	{"preface", "preface", ""},
	{"introduction", "introduction", ""},
	{"afterword", "afterword", ""},
	{"glossary", "glossary", ""},
}

func backlink(nt note, file string) string {
	link := fmt.Sprintf(`<a class="note-back" href="%s#ref-%d" role="doc-backlink">%d.</a> `, file, nt.Num, nt.Num)
	if strings.HasPrefix(nt.HTML, "<p>") {
		return "<p>" + link + strings.TrimPrefix(nt.HTML, "<p>")
	}
	return "<p>" + link + "</p>" + nt.HTML
}

func navPage(b *Book, pages []*page, bodyStart string) *page {
	var toc strings.Builder
	toc.WriteString(`<nav epub:type="toc" id="toc" role="doc-toc"><h1>Contents</h1><ol>`)
	inPart, partList := false, false // inside a part's item; its chapter list is open
	closePart := func() {
		if partList {
			toc.WriteString("</ol>")
		}
		if inPart {
			toc.WriteString("</li>")
		}
		inPart, partList = false, false
	}
	for _, p := range pages {
		if !p.inToc {
			continue
		}
		link := `<a href="text/` + p.file + `">` + escape(p.title) + `</a>`
		switch {
		case p.tocLevel == 2 && inPart:
			if !partList {
				toc.WriteString("<ol>")
				partList = true
			}
			toc.WriteString("<li>" + link + "</li>")
		case p.kind == "part":
			closePart()
			toc.WriteString("<li>" + link)
			inPart = true
		default:
			closePart()
			toc.WriteString("<li>" + link + "</li>")
		}
	}
	closePart()
	toc.WriteString("</ol></nav>")

	land := `<nav epub:type="landmarks" id="landmarks" hidden=""><ol>`
	if b.Cover != nil {
		land += `<li><a epub:type="cover" href="text/cover.xhtml">Cover</a></li>`
	}
	if b.Contents {
		land += `<li><a epub:type="toc" href="nav.xhtml">Contents</a></li>`
	}
	land += `<li><a epub:type="bodymatter" href="text/` + bodyStart + `">Start of the book</a></li></ol></nav>`
	return &page{id: "nav", file: "nav.xhtml", title: "Contents", linear: true, body: toc.String() + land}
}

func xhtml(b *Book, p *page, nav bool) string {
	css := "../css/book.css"
	if nav {
		css = "css/book.css"
	}
	lang := escape(b.Language)
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="` + lang + `" lang="` + lang + `">
<head>
<title>` + escape(p.title) + `</title>
<link rel="stylesheet" type="text/css" href="` + css + `"/>
</head>
<body>
` + p.body + `
</body>
</html>
`
}

func packageOPF(b *Book, visual bool, manifest, spine string) string {
	var m strings.Builder
	m.WriteString(`    <dc:identifier id="bookid">` + escape(b.Identifier) + "</dc:identifier>\n")
	if isbn := strings.ReplaceAll(strings.ReplaceAll(b.ISBN, "-", ""), " ", ""); isbn != "" {
		m.WriteString(`    <dc:identifier id="isbn">urn:isbn:` + escape(isbn) + "</dc:identifier>\n")
		m.WriteString(`    <meta refines="#isbn" property="identifier-type" scheme="onix:codelist5">15</meta>` + "\n")
	}
	m.WriteString(`    <dc:title id="title">` + escape(b.Title) + "</dc:title>\n")
	if b.Author != "" {
		m.WriteString(`    <dc:creator id="creator">` + escape(b.Author) + "</dc:creator>\n")
		m.WriteString(`    <meta refines="#creator" property="role" scheme="marc:relators">aut</meta>` + "\n")
	}
	m.WriteString(`    <dc:language>` + escape(b.Language) + "</dc:language>\n")
	if b.Publisher != "" {
		m.WriteString(`    <dc:publisher>` + escape(b.Publisher) + "</dc:publisher>\n")
	}
	m.WriteString(`    <meta property="dcterms:modified">` + b.Modified.UTC().Format("2006-01-02T15:04:05Z") + "</meta>\n")
	if b.Cover != nil {
		m.WriteString(`    <meta name="cover" content="cover-image"/>` + "\n")
	}
	// Accessibility: what a reader needs to know before buying.
	m.WriteString(`    <meta property="schema:accessMode">textual</meta>` + "\n")
	if visual {
		m.WriteString(`    <meta property="schema:accessMode">visual</meta>` + "\n")
	}
	m.WriteString(`    <meta property="schema:accessModeSufficient">textual</meta>` + "\n")
	for _, f := range []string{"structuralNavigation", "tableOfContents", "readingOrder"} {
		m.WriteString(`    <meta property="schema:accessibilityFeature">` + f + "</meta>\n")
	}
	m.WriteString(`    <meta property="schema:accessibilityHazard">none</meta>` + "\n")
	m.WriteString(`    <meta property="schema:accessibilitySummary">A novel with a navigable table of contents.</meta>` + "\n")

	return `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid" xml:lang="` + escape(b.Language) + `">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
` + m.String() + `  </metadata>
  <manifest>
` + manifest + `  </manifest>
  <spine>
` + spine + `  </spine>
</package>
`
}

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="EPUB/package.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`

// writeStored writes the mimetype file as OCF requires: first, not
// compressed, with no extra field and no data descriptor.
func writeStored(z *zip.Writer, name string, data []byte) error {
	fw, err := z.CreateRaw(&zip.FileHeader{
		Name: name, Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(len(data)),
	})
	if err != nil {
		return err
	}
	_, err = fw.Write(data)
	return err
}

func hasChapter(nodes []*store.Node) bool {
	for _, n := range nodes {
		if n.Kind == store.KindChapter || (n.Kind == store.KindPart && hasChapter(n.Children)) {
			return true
		}
	}
	return false
}

// coreImage: picture types every EPUB 3.3 reader must show.
func coreImage(mime string) bool {
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/svg+xml":
		return true
	}
	return false
}

func coverName(im *store.Image) string {
	ext := path.Ext(im.Name)
	if ext == "" {
		ext = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}[im.Mime]
	}
	return "cover" + ext
}

func fontExt(mime string) string {
	switch mime {
	case "font/otf":
		return ".otf"
	case "font/woff":
		return ".woff"
	case "font/woff2":
		return ".woff2"
	}
	return ".ttf"
}

// dropImage removes a picture from rendered XHTML.
func dropImage(html, file string) string {
	src := `src="../` + imageDir + `/` + file + `"`
	for {
		i := strings.Index(html, src)
		if i < 0 {
			return html
		}
		start := strings.LastIndex(html[:i], "<img")
		end := strings.Index(html[i:], "/>")
		if start < 0 || end < 0 {
			return html
		}
		html = html[:start] + html[i+end+2:]
	}
}
