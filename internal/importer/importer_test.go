package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ideatopress/internal/store"
)

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`

const testStyles = `<?xml version="1.0"?>
<w:styles ` + wNS + `>
  <w:style w:type="paragraph" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/></w:rPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>
  <w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/></w:style>
  <w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/></w:style>
  <w:style w:type="paragraph" w:styleId="Epigraph"><w:name w:val="Epigraph"/><w:pPr><w:jc w:val="right"/></w:pPr></w:style>
  <w:style w:type="character" w:styleId="Emphasis"><w:name w:val="Emphasis"/><w:rPr><w:i/></w:rPr></w:style>
</w:styles>`

// para makes a paragraph; style "" = Normal.
func para(style, runs string) string {
	ppr := ""
	if style != "" {
		ppr = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return `<w:p>` + ppr + runs + `</w:p>`
}

func run(text string) string { return `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r>` }

func runWith(rpr, text string) string {
	return `<w:r><w:rPr>` + rpr + `</w:rPr><w:t xml:space="preserve">` + text + `</w:t></w:r>`
}

// writeDOCX makes a .docx with the given body and extra zip files.
func writeDOCX(t *testing.T, body string, extra map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "test.docx")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	files := map[string]string{
		"word/document.xml": `<?xml version="1.0"?><w:document ` + wNS + `><w:body>` + body +
			`<w:sectPr/></w:body></w:document>`,
		"word/styles.xml": testStyles,
	}
	for k, v := range extra {
		files[k] = v
	}
	for k, v := range files {
		w, err := zw.Create(k)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(v))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return name
}

func importFile(t *testing.T, name string) *Result {
	t.Helper()
	doc, err := Read(name)
	if err != nil {
		t.Fatal(err)
	}
	return Build(doc)
}

func titlesOf(nodes []*store.NewNode) []string {
	var s []string
	for _, n := range nodes {
		s = append(s, n.Title)
	}
	return s
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%s = %q, want %q", what, got, want)
	}
}

func TestDOCXChaptersScenesAndFormatting(t *testing.T) {
	body := para("Title", run("The Long Road")) +
		para("Heading1", run("Chapter One")) +
		para("", run("It was a ")+runWith(`<w:i/>`, "dark ")+run("and ")+runWith(`<w:b/>`, "stormy")+run(" night.")) +
		para("", runWith(`<w:rStyle w:val="Emphasis"/>`, "Emphasised")+run(" via a style.")) +
		para("", run("* * *")) +
		para("", run("Second scene")+`<w:r><w:footnoteReference w:id="2"/></w:r>`+run(" with a note.")) +
		para("Quote", run("A quoted line.")) +
		para("", `<w:r><w:drawing><a:blip r:embed="rIdImg"/></w:drawing></w:r>`) +
		para("", `<w:commentRangeStart w:id="0"/>`+run("Commented.")+`<w:r><w:commentReference w:id="0"/></w:r>`) +
		para("Heading1", run("Chapter Two")) +
		para("", run("Only scene."))
	extra := map[string]string{
		"docProps/core.xml": `<?xml version="1.0"?><cp:coreProperties xmlns:cp="x" xmlns:dc="http://purl.org/dc/elements/1.1/">` +
			`<dc:title></dc:title><dc:creator>Jane Writer</dc:creator></cp:coreProperties>`,
		"word/footnotes.xml": `<?xml version="1.0"?><w:footnotes ` + wNS + `>` +
			`<w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote>` +
			`<w:footnote w:id="2"><w:p><w:r><w:footnoteRef/></w:r>` + run(" A footnote.") + `</w:p></w:footnote></w:footnotes>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rIdImg" Type="image" Target="media/image1.png"/></Relationships>`,
		"word/media/image1.png": "PNGDATA",
	}
	res := importFile(t, writeDOCX(t, body, extra))

	if res.Title != "The Long Road" || res.Author != "Jane Writer" {
		t.Fatalf("title/author = %q / %q", res.Title, res.Author)
	}
	same(t, "chapters", titlesOf(res.Nodes), []string{"Chapter One", "Chapter Two"})
	ch1 := res.Nodes[0]
	same(t, "scenes", titlesOf(ch1.Children), []string{"Scene 1", "Scene 2"})

	s1 := ch1.Children[0].Body
	for _, want := range []string{"It was a *dark* and **stormy** night.", "*Emphasised* via a style."} {
		if !strings.Contains(s1, want) {
			t.Errorf("scene 1 = %q, missing %q", s1, want)
		}
	}
	s2 := ch1.Children[1].Body
	for _, want := range []string{"Second scene[^1] with a note.", "> A quoted line.", "![](images/image1.png)", "[^1]: A footnote."} {
		if !strings.Contains(s2, want) {
			t.Errorf("scene 2 = %q, missing %q", s2, want)
		}
	}
	if len(res.Images) != 1 || res.Images[0].Name != "image1.png" || string(res.Images[0].Data) != "PNGDATA" {
		t.Fatalf("images = %+v", res.Images)
	}
	if res.Chapters != 2 || res.Scenes != 3 || res.Images[0].Mime != "image/png" {
		t.Fatalf("summary = %+v", res.Summary)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "1 comment") {
		t.Fatalf("notes = %q", res.Notes)
	}
}

func TestDOCXWithoutHeadingStyles(t *testing.T) {
	body := para("", run("Some front matter.")) +
		para("", run("Chapter 1")) + para("", run("First.")) +
		para("", run("#")) + para("", run("Second.")) +
		para("", run("Epilogue")) + para("", run("The end."))
	res := importFile(t, writeDOCX(t, body, nil))
	same(t, "chapters", titlesOf(res.Nodes), []string{"Before the first chapter", "Chapter 1", "Epilogue"})
	if n := len(res.Nodes[1].Children); n != 2 {
		t.Fatalf("Chapter 1 has %d scenes, want 2", n)
	}
}

func TestDOCXPartsAndBookTitleHeading(t *testing.T) {
	parts := para("Heading1", run("Part One")) + para("Heading2", run("Ch 1")) + para("", run("a")) +
		para("Heading1", run("Part Two")) + para("Heading2", run("Ch 2")) + para("", run("b"))
	res := importFile(t, writeDOCX(t, parts, nil))
	same(t, "parts", titlesOf(res.Nodes), []string{"Part One", "Part Two"})
	same(t, "part 1 chapters", titlesOf(res.Nodes[0].Children), []string{"Ch 1"})

	// Heading 1 used once for the book's name, Heading 2 for chapters.
	titled := para("Heading1", run("My Novel")) + para("Heading2", run("One")) + para("", run("a")) +
		para("Heading2", run("Two")) + para("", run("b"))
	res = importFile(t, writeDOCX(t, titled, nil))
	if res.Title != "My Novel" {
		t.Fatalf("title = %q", res.Title)
	}
	same(t, "chapters", titlesOf(res.Nodes), []string{"One", "Two"})

	// Heading 1 chapters with Heading 2 inside: titled scenes.
	scenes := para("Heading1", run("One")) + para("Heading2", run("Morning")) + para("", run("a")) +
		para("Heading2", run("Night")) + para("", run("b")) + para("Heading1", run("Two")) + para("", run("c"))
	res = importFile(t, writeDOCX(t, scenes, nil))
	same(t, "chapters", titlesOf(res.Nodes), []string{"One", "Two"})
	same(t, "scenes", titlesOf(res.Nodes[0].Children), []string{"Morning", "Night"})
}

func TestMarkdownEscaping(t *testing.T) {
	body := para("Heading1", run("One")) +
		para("", run("2 * 3 = 6, file_name and [brackets]")) +
		para("", run("# not a heading")) +
		para("", runWith(`<w:i/>`, "spaced ")+run("word")) +
		para("", run("Line one")+`<w:r><w:br/></w:r>`+run("line two"))
	body2 := importFile(t, writeDOCX(t, body, nil)).Nodes[0].Children[0].Body
	for _, want := range []string{
		`2 \* 3 = 6, file\_name and \[brackets\]`,
		`\# not a heading`,
		`*spaced* word`,
		"Line one\\\nline two",
	} {
		if !strings.Contains(body2, want) {
			t.Errorf("body = %q, missing %q", body2, want)
		}
	}
}

func TestReadRefusesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "old.doc")
	os.WriteFile(doc, []byte("binary"), 0o644)
	if _, err := Read(doc); err == nil || !strings.Contains(err.Error(), "save it as a Word Document (.docx)") {
		t.Fatalf(".doc: err = %v", err)
	}
	bad := filepath.Join(dir, "bad.docx")
	os.WriteFile(bad, []byte("not a zip"), 0o644)
	if _, err := Read(bad); err == nil {
		t.Fatal("a broken .docx should fail")
	}
	if _, err := Read(filepath.Join(dir, "x.pages")); err != ErrUnknownFormat {
		t.Fatalf(".pages: err = %v", err)
	}
}

func TestDialogExtensions(t *testing.T) {
	same(t, "all", DialogExtensions(""), []string{".docx", ".odt", ".md", ".markdown", ".doc"})
	same(t, "odt", DialogExtensions("odt"), []string{".odt"})
	same(t, "docx", DialogExtensions("docx"), []string{".docx", ".doc"})
}

// novelWriter's DOCX export: the title is a heading in the Title style at
// the chapters' level, with a byline and word count under it.
func TestDOCXTitleStyleHeading(t *testing.T) {
	styles := strings.Replace(testStyles,
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/></w:style>`,
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>`, 1)
	body := para("Title", run("The Case of Hansel &amp; Gretel")) +
		para("", run("By Corbin Aidan Moody")) + para("", run("Word Count: 2,308")) +
		para("Heading1", run("Chapter 1")) + para("", run("In the northern reaches of Schattendorf.")) +
		para("Heading1", run("Chapter 2")) + para("", run("b"))
	core := `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Hansel-Gretel</dc:title><dc:creator>Corbin</dc:creator></cp:coreProperties>`
	res := importFile(t, writeDOCX(t, body, map[string]string{"word/styles.xml": styles, "docProps/core.xml": core}))
	if res.Title != "The Case of Hansel & Gretel" || res.Author != "Corbin Aidan Moody" {
		t.Fatalf("title %q, author %q", res.Title, res.Author)
	}
	same(t, "chapters", titlesOf(res.Nodes), []string{"Chapter 1", "Chapter 2"})
	if len(res.Notes) == 0 || !strings.Contains(res.Notes[0], "Word Count: 2,308") {
		t.Errorf("notes %q", res.Notes)
	}

	// A longer paragraph under the title is the book's text, kept.
	body = para("Title", run("My Book")) + para("", run("This prologue has more than eight words in it, so it stays.")) +
		para("Heading1", run("Chapter 1")) + para("", run("a"))
	res = importFile(t, writeDOCX(t, body, map[string]string{"word/styles.xml": styles}))
	same(t, "chapters", titlesOf(res.Nodes), []string{"Before the first chapter", "Chapter 1"})
}
