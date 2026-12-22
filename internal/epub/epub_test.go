package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"regexp"
	"strings"
	"testing"
	"time"

	"ideatopress/internal/store"
)

var png1x1 = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func testBook() *Book {
	scene := func(id int64) *store.Node { return &store.Node{ID: id, Kind: store.KindScene, Title: "Scene"} }
	return &Book{
		Title: "The Case of Hansel & Gretel", Author: "Corbin Aidan Moody", Language: "en-US",
		Identifier: "urn:uuid:00000000-0000-4000-8000-000000000001",
		Modified:   time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
		Cover:      &store.Image{Name: "cover.png", Mime: "image/png", Data: png1x1},
		Contents:   true,
		Front: []Page{
			MatterPage("Title Page", "::: center\n**The Case**\n\nCorbin\n:::"),
			MatterPage("Copyright", "Copyright © 2026 Corbin\n\nAll rights reserved."),
			MatterPage("Dedication", "For *Mom*.[^1]\n\n[^1]: She knows why."),
		},
		Back: []Page{{Title: "About the Author", Text: "Corbin writes <stories> & more."}},
		Tree: []*store.Node{
			{ID: 1, Kind: store.KindChapter, Title: "Prologue", Children: []*store.Node{scene(10)}},
			{ID: 2, Kind: store.KindPart, Title: "Part One", Children: []*store.Node{
				{ID: 3, Kind: store.KindChapter, Title: "Chapter 1", Children: []*store.Node{scene(11), scene(12)}},
				{ID: 4, Kind: store.KindChapter, Title: "Chapter 2", Children: []*store.Node{scene(13)}},
			}},
			{ID: 5, Kind: store.KindPart, Title: "Empty Part"},
			{ID: 6, Kind: store.KindChapter, Title: "Epilogue", Children: []*store.Node{scene(14)}},
		},
		Bodies: map[int64]string{
			10: "It was \"dark\" -- and stormy...",
			11: "![](images/my%20map.png)\n\n**Bold** and *italic*.[^1] A [Hrrrk]{.dragon-speech} roar.\n\n::: center\nCentred line\n:::\n\n* * *\n\nAfter the break.\n\n![](images/map.png)\n\n![](images/gone.png)\n\n[^1]: A note with *style*\ncontinued.",
			12: "% Check this against chapter 3.\nSecond scene.[^1]\n\n[^1]: Another note.",
			13: "",
			14: "The end. <script>alert(1)</script>",
		},
		Images: map[string]bool{"map.png": true, "my map.png": true},
		Image: func(name string) (*store.Image, error) {
			return &store.Image{Name: name, Mime: "image/png", Data: png1x1}, nil
		},
		Styles: []store.TextStyle{{Class: "dragon-speech", Name: "Dragon", FontID: 7}, {Class: "unused", Name: "Unused", FontID: 8}},
		Font: func(id int64) (*store.Font, error) {
			return &store.Font{ID: id, Mime: "font/ttf", Data: []byte("\x00\x01\x00\x00font")}, nil
		},
	}
}

// epubFiles writes b and returns the zip's files, after checking what an
// EPUB checker would.
func epubFiles(t *testing.T, b *Book) (map[string]string, []string) {
	t.Helper()
	var buf bytes.Buffer
	notes, err := Write(&buf, b)
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	// OCF: mimetype first, stored, its name at 30 and content at 38.
	if string(raw[30:38]) != "mimetype" || string(raw[38:58]) != "application/epub+zip" {
		t.Fatalf("mimetype is not first and uncompressed: %q", raw[30:58])
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store || len(zr.File[0].Extra) != 0 {
		t.Fatalf("first entry %s method %d extra %d", zr.File[0].Name, zr.File[0].Method, len(zr.File[0].Extra))
	}
	files := map[string]string{}
	for _, f := range zr.File {
		r, _ := f.Open()
		data, _ := io.ReadAll(r)
		r.Close()
		files[f.Name] = string(data)
	}
	checkEPUB(t, files)
	return files, notes
}

var (
	hrefAttr = regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	idAttr   = regexp.MustCompile(` id="([^"]+)"`)
	itemTag  = regexp.MustCompile(`<item id="([^"]+)" href="([^"]+)" media-type="([^"]+)"`)
	itemref  = regexp.MustCompile(`<itemref idref="([^"]+)"`)
)

func checkEPUB(t *testing.T, files map[string]string) {
	t.Helper()
	for name, data := range files {
		if strings.HasSuffix(name, ".xhtml") || strings.HasSuffix(name, ".opf") || strings.HasSuffix(name, ".xml") {
			d := xml.NewDecoder(strings.NewReader(data))
			d.Strict = true
			for {
				_, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s is not well-formed XML: %v\n%s", name, err, data)
				}
			}
		}
	}
	opf := files["EPUB/package.opf"]
	if opf == "" || !strings.Contains(files["META-INF/container.xml"], `full-path="EPUB/package.opf"`) {
		t.Fatal("no package document")
	}
	ids := map[string]bool{}
	listed := map[string]bool{}
	for _, m := range itemTag.FindAllStringSubmatch(opf, -1) {
		ids[m[1]] = true
		full := "EPUB/" + m[2]
		listed[full] = true
		if _, ok := files[full]; !ok {
			t.Errorf("manifest lists %s, not in the zip", m[2])
		}
	}
	for name := range files {
		if name != "mimetype" && !strings.HasPrefix(name, "META-INF/") && name != "EPUB/package.opf" && !listed[name] {
			t.Errorf("%s is not in the manifest", name)
		}
	}
	for _, m := range itemref.FindAllStringSubmatch(opf, -1) {
		if !ids[m[1]] {
			t.Errorf("spine refers to unknown item %s", m[1])
		}
	}
	// Every link and picture inside the pages leads somewhere real.
	for name, data := range files {
		if !strings.HasSuffix(name, ".xhtml") {
			continue
		}
		for _, m := range hrefAttr.FindAllStringSubmatch(data, -1) {
			target, frag, _ := strings.Cut(m[1], "#")
			file := name
			if target != "" {
				file = path.Clean(path.Join(path.Dir(name), target))
			}
			doc, ok := files[file]
			if !ok {
				t.Errorf("%s links to missing %s", name, m[1])
				continue
			}
			if frag != "" && !strings.Contains(doc, ` id="`+frag+`"`) {
				t.Errorf("%s links to missing id %s in %s", name, frag, file)
			}
		}
		seen := map[string]bool{}
		for _, m := range idAttr.FindAllStringSubmatch(data, -1) {
			if seen[m[1]] {
				t.Errorf("%s has id %s twice", name, m[1])
			}
			seen[m[1]] = true
		}
	}
}

func TestWriteEPUB(t *testing.T) {
	files, notes := epubFiles(t, testBook())

	opf := files["EPUB/package.opf"]
	for _, want := range []string{
		`<dc:title id="title">The Case of Hansel &amp; Gretel</dc:title>`,
		`<dc:language>en-US</dc:language>`,
		`<meta property="dcterms:modified">2026-12-20T12:00:00Z</meta>`,
		`properties="cover-image"`, `properties="nav"`, `media-type="font/ttf"`,
	} {
		if !strings.Contains(opf, want) {
			t.Errorf("package.opf lacks %s", want)
		}
	}
	if strings.Contains(opf, "font-8") {
		t.Error("a font no text uses was included")
	}
	// Reading order: cover, title page, copyright, dedication, contents, prologue…
	spine := itemref.FindAllStringSubmatch(opf, -1)
	var order []string
	for _, m := range spine {
		order = append(order, m[1])
	}
	want := "cover front-1 front-2 front-3 nav chapter-001 part-01 chapter-002 chapter-003 part-02 chapter-004 back-1"
	if strings.Join(order, " ") != want {
		t.Errorf("spine\n got %s\nwant %s", strings.Join(order, " "), want)
	}

	ch1 := files["EPUB/text/chapter-002.xhtml"]
	for _, want := range []string{
		`<h1>Chapter 1</h1>`, `<strong>Bold</strong>`, `<em>italic</em>`,
		`<span class="cs-dragon-speech">Hrrrk</span>`,
		`<div class="align-center">`, `<p class="scene-break" role="separator">* * *</p>`,
		`<img src="../images/image-001.png" alt=""`, `<img src="../images/image-002.png" alt=""`,
		`href="#note-1">1</a>`, `href="#note-2">2</a>`, // per chapter, in order
		`<aside id="note-1" epub:type="footnote" role="doc-footnote"><p><a class="note-back" href="#ref-1" role="doc-backlink">1.</a> A note with <em>style</em>`,
	} {
		if !strings.Contains(ch1, want) {
			t.Errorf("chapter 1 lacks %s\n%s", want, ch1)
		}
	}
	if strings.Contains(ch1, "Check this") {
		t.Error("a % note line was exported")
	}
	if !strings.Contains(files["EPUB/text/chapter-001.xhtml"], "“dark” — and stormy…") {
		t.Errorf("no typographic quotes:\n%s", files["EPUB/text/chapter-001.xhtml"])
	}
	if strings.Contains(files["EPUB/text/chapter-004.xhtml"], "<script") {
		t.Error("typed HTML got through")
	}
	if !strings.Contains(files["EPUB/css/book.css"], `.cs-dragon-speech { font-family: "itp-font-7", serif; }`) {
		t.Error("no CSS for the character font")
	}
	nav := files["EPUB/nav.xhtml"]
	if !strings.Contains(nav, `<li><a href="text/part-01.xhtml">Part One</a><ol><li><a href="text/chapter-002.xhtml">Chapter 1</a></li>`) ||
		!strings.Contains(nav, `<li><a href="text/part-02.xhtml">Empty Part</a></li>`) {
		t.Errorf("contents:\n%s", nav)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "gone.png") {
		t.Errorf("notes %q", notes)
	}
}

func TestWriteEPUBEndnotesNoExtras(t *testing.T) {
	b := testBook()
	b.Footnotes, b.Cover, b.Contents, b.Front, b.Back = NotesBook, nil, false, nil, nil
	files, _ := epubFiles(t, b)
	notes := files["EPUB/text/notes.xhtml"]
	if !strings.Contains(notes, `<li id="note-2" epub:type="endnote"`) ||
		!strings.Contains(notes, `href="chapter-002.xhtml#ref-2"`) {
		t.Errorf("notes page:\n%s", notes)
	}
	if !strings.Contains(files["EPUB/text/chapter-002.xhtml"], `href="notes.xhtml#note-1"`) {
		t.Error("reference doesn't point at the notes page")
	}
	if strings.Contains(files["EPUB/package.opf"], `idref="nav"`) {
		t.Error("contents page in the reading order though switched off")
	}
	if _, ok := files["EPUB/text/cover.xhtml"]; ok {
		t.Error("cover page without a cover")
	}
}

func TestWriteEPUBEmpty(t *testing.T) {
	b := testBook()
	b.Tree = []*store.Node{{ID: 1, Kind: store.KindPart, Title: "Only a part"}}
	if _, err := Write(io.Discard, b); err != ErrEmpty {
		t.Errorf("err = %v, want ErrEmpty", err)
	}
}

func TestCountFootnotes(t *testing.T) {
	if n := CountFootnotes("Text.[^1] More.[^b]\r\n\n[^1]: One.\n[^b]: Two\nand on.\n% [^3]: not one"); n != 2 {
		t.Errorf("got %d, want 2", n)
	}
	if n := CountFootnotes("No notes [^here]."); n != 0 {
		t.Errorf("got %d, want 0", n)
	}
}

func TestMatterPages(t *testing.T) {
	files, _ := epubFiles(t, testBook())
	title := files["EPUB/text/front-1.xhtml"]
	if !strings.Contains(title, `<section class="page titlepage" epub:type="titlepage">`) ||
		!strings.Contains(title, `<div class="align-center">`) {
		t.Errorf("title page:\n%s", title)
	}
	ded := files["EPUB/text/front-3.xhtml"]
	if !strings.Contains(ded, `epub:type="dedication"`) || !strings.Contains(ded, `<aside id="note-1"`) {
		t.Errorf("dedication with its footnote:\n%s", ded)
	}
	// The page's note doesn't change the chapters' numbering.
	if !strings.Contains(files["EPUB/text/chapter-002.xhtml"], `href="#note-1">1</a>`) {
		t.Error("chapter footnotes renumbered by a page's")
	}
	for title, kind := range map[string]string{"Acknowledgements": "acknowledgments", "About the Author": "", "Copyright Page": "copyright-page"} {
		if got := MatterPage(title, "").Kind; got != kind {
			t.Errorf("%s: kind %q, want %q", title, got, kind)
		}
	}
}
