package importer

import (
	"strings"
	"testing"
)

func TestDOCXAlignment(t *testing.T) {
	jc := func(v, text string) string {
		return `<w:p><w:pPr><w:jc w:val="` + v + `"/></w:pPr>` + run(text) + `</w:p>`
	}
	body := para("Heading1", run("Chapter One")) +
		para("Epigraph", run("Hope is the thing with feathers.")) +
		para("Epigraph", run("— Emily Dickinson")) +
		para("", run("It began at dawn.")) +
		jc("center", "A sign on the door") +
		jc("both", "Justified stays left.") +
		jc("center", "THE END")
	res := importFile(t, writeDOCX(t, body, nil))
	got := res.Nodes[0].Children[0].Body
	want := "::: right\nHope is the thing with feathers.\n\n— Emily Dickinson\n:::\n\n" +
		"It began at dawn.\n\n::: center\nA sign on the door\n:::\n\nJustified stays left.\n\n::: center\nTHE END\n:::\n"
	if got != want {
		t.Fatalf("scene =\n%q\nwant\n%q", got, want)
	}
}

func TestODTAlignment(t *testing.T) {
	auto := `<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Text_20_body"><style:paragraph-properties fo:text-align="center"/></style:style>
	<style:style style:name="P2" style:family="paragraph"><style:paragraph-properties fo:text-align="end"/></style:style>
	<style:style style:name="P3" style:family="paragraph"><style:paragraph-properties fo:text-align="justify"/></style:style>`
	body := `<text:h text:outline-level="1">Chapter One</text:h>
<text:p text:style-name="P1">Centred.</text:p>
<text:p text:style-name="P2">To the right.</text:p>
<text:p text:style-name="P3">Justified.</text:p>`
	res := importFile(t, writeODT(t, auto, body, nil))
	got := res.Nodes[0].Children[0].Body
	for _, want := range []string{"::: center\nCentred.\n:::", "::: right\nTo the right.\n:::", "\n\nJustified.\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("scene = %q, missing %q", got, want)
		}
	}
}
