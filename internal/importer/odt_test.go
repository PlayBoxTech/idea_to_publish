package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const odtNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
	`xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" ` +
	`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" ` +
	`xmlns:xlink="http://www.w3.org/1999/xlink" ` +
	`xmlns:dc="http://purl.org/dc/elements/1.1/" ` +
	`xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"`

const odtStyles = `<?xml version="1.0"?><office:document-styles ` + odtNS + `><office:styles>
  <style:style style:name="Standard" style:family="paragraph"/>
  <style:style style:name="Text_20_body" style:display-name="Text body" style:family="paragraph" style:parent-style-name="Standard"/>
  <style:style style:name="Heading" style:family="paragraph" style:parent-style-name="Standard"/>
  <style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Heading" style:default-outline-level="1">
    <style:text-properties fo:font-weight="bold"/></style:style>
  <style:style style:name="Heading_20_2" style:display-name="Heading 2" style:family="paragraph" style:parent-style-name="Heading" style:default-outline-level="2"/>
  <style:style style:name="Title" style:family="paragraph" style:parent-style-name="Heading"/>
  <style:style style:name="Quotations" style:family="paragraph" style:parent-style-name="Standard"/>
  <style:style style:name="Emphasis" style:family="text"><style:text-properties fo:font-style="italic"/></style:style>
</office:styles></office:document-styles>`

// writeODT makes an .odt with the given automatic styles and body.
func writeODT(t *testing.T, autoStyles, body string, extra map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "test.odt")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	files := map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.text",
		"content.xml": `<?xml version="1.0"?><office:document-content ` + odtNS + `>` +
			`<office:automatic-styles>` + autoStyles + `</office:automatic-styles>` +
			`<office:body><office:text><text:sequence-decls><text:sequence-decl text:name="Figure"/></text:sequence-decls>` +
			body + `</office:text></office:body></office:document-content>`,
		"styles.xml": odtStyles,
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

func TestODTChaptersScenesAndFormatting(t *testing.T) {
	auto := `<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Quotations"/>
	<style:style style:name="T1" style:family="text"><style:text-properties fo:font-weight="bold"/></style:style>
	<style:style style:name="T2" style:family="text"><style:text-properties style:text-line-through-style="solid"/></style:style>`
	body := `<text:tracked-changes><text:changed-region text:id="c1"><text:deletion><text:p>gone</text:p></text:deletion></text:changed-region></text:tracked-changes>
<text:table-of-content><text:index-body><text:p>Chapter One ... 1</text:p></text:index-body></text:table-of-content>
<text:p text:style-name="Title">The Long Road</text:p>
<text:h text:style-name="Heading_20_1" text:outline-level="1">Chapter One</text:h>
<text:p text:style-name="Text_20_body">It was a <text:span text:style-name="Emphasis">dark</text:span> and <text:span text:style-name="T1">stormy</text:span>
night.<text:s text:c="2"/>Really <text:span text:style-name="T2">not</text:span>.<text:change text:change-id="c1"/></text:p>
<text:p text:style-name="Text_20_body">* * *</text:p>
<text:p text:style-name="Text_20_body">Second scene<text:note text:id="ftn1" text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body><text:p text:style-name="Footnote">A footnote.</text:p></text:note-body></text:note> with a note.<office:annotation><dc:creator>Ed</dc:creator><text:p>Fix this</text:p></office:annotation></text:p>
<text:p text:style-name="P1">A quoted line.</text:p>
<text:list><text:list-item><text:p>First item</text:p></text:list-item></text:list>
<text:p><draw:frame draw:name="Image 1"><draw:image xlink:href="Pictures/lamp.png"/></draw:frame></text:p>
<text:p><draw:frame><draw:image xlink:href="Pictures/old.svm"/></draw:frame><draw:frame><draw:text-box><text:p>Boxed</text:p></draw:text-box></draw:frame></text:p>
<text:p/>
<text:h text:outline-level="1">Chapter Two</text:h>
<text:p>Only scene.</text:p>`
	extra := map[string]string{
		"meta.xml": `<?xml version="1.0"?><office:document-meta ` + odtNS + `><office:meta>` +
			`<meta:initial-creator>Jane Writer</meta:initial-creator><dc:creator>Editor</dc:creator></office:meta></office:document-meta>`,
		"Pictures/lamp.png": "PNGDATA",
		"Pictures/old.svm":  "SVM",
	}
	res := importFile(t, writeODT(t, auto, body, extra))

	if res.Title != "The Long Road" || res.Author != "Jane Writer" {
		t.Fatalf("title/author = %q / %q", res.Title, res.Author)
	}
	same(t, "chapters", titlesOf(res.Nodes), []string{"Chapter One", "Chapter Two"})
	ch1 := res.Nodes[0]
	same(t, "scenes", titlesOf(ch1.Children), []string{"Scene 1", "Scene 2"})
	if s1 := ch1.Children[0].Body; !strings.Contains(s1, "It was a *dark* and **stormy** night.  Really ~~not~~.") {
		t.Errorf("scene 1 = %q", s1)
	}
	s2 := ch1.Children[1].Body
	for _, want := range []string{"Second scene[^1] with a note.", "> A quoted line.", "- First item",
		"![](images/Image-1.png)", "[^1]: A footnote."} {
		if !strings.Contains(s2, want) {
			t.Errorf("scene 2 = %q, missing %q", s2, want)
		}
	}
	for _, bad := range []string{"Boxed", "Fix this", "gone", "... 1"} {
		if strings.Contains(s2+ch1.Children[0].Body, bad) {
			t.Errorf("%q should have been left out", bad)
		}
	}
	if len(res.Images) != 1 || res.Images[0].Name != "Image-1.png" || string(res.Images[0].Data) != "PNGDATA" {
		t.Fatalf("images = %+v", res.Images)
	}
	notes := strings.Join(res.Notes, " | ")
	for _, want := range []string{"1 comment", "1 text box", "1 deletion", "1 picture in a format", "1 table of contents"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes = %q, missing %q", notes, want)
		}
	}
}

func TestODTPartsAndTitledScenes(t *testing.T) {
	body := `<text:h text:outline-level="1">Part One</text:h>
<text:h text:style-name="Heading_20_2">Arrival</text:h>
<text:p>Text.</text:p>
<text:h text:outline-level="1">Part Two</text:h>
<text:h text:outline-level="2">Storm</text:h>
<text:h text:outline-level="3">At sea</text:h>
<text:p>Waves.</text:p>`
	res := importFile(t, writeODT(t, "", body, nil))
	same(t, "parts", titlesOf(res.Nodes), []string{"Part One", "Part Two"})
	same(t, "part two chapters", titlesOf(res.Nodes[1].Children), []string{"Storm"})
	same(t, "storm scenes", titlesOf(res.Nodes[1].Children[0].Children), []string{"At sea"})
}

func TestODTRefusesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.odt")
	os.WriteFile(bad, []byte("not a zip"), 0o644)
	if _, err := Read(bad); err == nil {
		t.Fatal("a broken .odt should fail")
	}
	sheet := writeODT(t, "", "", map[string]string{"mimetype": "application/vnd.oasis.opendocument.spreadsheet"})
	if _, err := Read(sheet); err == nil || !strings.Contains(err.Error(), "not a text document") {
		t.Fatalf("spreadsheet: err = %v", err)
	}
}
