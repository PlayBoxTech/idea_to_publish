package importer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ideatopress/internal/store"
)

// writeFiles makes files (and their folders) in a new folder.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func importMD(t *testing.T, text string) *Result {
	t.Helper()
	return importFile(t, filepath.Join(writeFiles(t, map[string]string{"Book.md": text}), "Book.md"))
}

// outline writes a tree as "Part[Chapter[Scene Scene]]".
func outline(nodes []*store.NewNode) string {
	var s []string
	for _, n := range nodes {
		t := n.Title
		if len(n.Children) > 0 {
			t += "[" + outline(n.Children) + "]"
		}
		s = append(s, t)
	}
	return strings.Join(s, ", ")
}

func wantOutline(t *testing.T, r *Result, want string) {
	t.Helper()
	if got := outline(r.Nodes); got != want {
		t.Errorf("outline = %s\nwant      %s", got, want)
	}
}

// firstScene is the text of the first scene.
func firstScene(t *testing.T, r *Result) string {
	t.Helper()
	n := r.Nodes[0]
	for n.Kind != store.KindScene {
		n = n.Children[0]
	}
	return n.Body
}

func hasNote(r *Result, part string) bool {
	return strings.Contains(strings.Join(r.Notes, "\n"), part)
}

func TestMarkdownBook(t *testing.T) {
	r := importMD(t, `---
title: "The Storm"
author: Ada Writer
tags: [draft]
---
# The Storm

# Chapter One

It was **dark** and *cold*, ***very*** ~~warm~~.

* * *

She ran.
#
He didn't.
---
Nor did I.

# Chapter Two

The end.
`)
	if r.Title != "The Storm" || r.Author != "Ada Writer" {
		t.Errorf("title, author = %q, %q", r.Title, r.Author)
	}
	wantOutline(t, r, "Chapter One[Scene 1, Scene 2, Scene 3, Scene 4], Chapter Two[Scene 1]")
	if got, want := firstScene(t, r), "It was **dark** and *cold*, ***very*** ~~warm~~.\n"; got != want {
		t.Errorf("scene = %q, want %q", got, want)
	}
	if !hasNote(r, "Tags and properties") {
		t.Errorf("notes = %q", r.Notes)
	}
}

func TestMarkdownPartsAndTitle(t *testing.T) {
	r := importMD(t, "# My Book\n\nBy Ada Writer\n\n## Part One\n\n### Landfall\n\nText.\n\n## Part Two\n\n### Home\n\nMore.\n")
	if r.Title != "My Book" || r.Author != "Ada Writer" {
		t.Errorf("title, author = %q, %q", r.Title, r.Author)
	}
	wantOutline(t, r, "Part One[Landfall[Scene 1]], Part Two[Home[Scene 1]]")
}

func TestMarkdownUnderlinedHeadings(t *testing.T) {
	r := importMD(t, "Chapter One\n===========\n\nText.\n\nChapter Two\n===========\n\nMore.\n")
	wantOutline(t, r, "Chapter One[Scene 1], Chapter Two[Scene 1]")
}

func TestMarkdownLineBreaks(t *testing.T) {
	// Each line is a paragraph, as in our editor and Obsidian; indented
	// lines are paragraphs, not code.
	r := importMD(t, "# One\n\n\"Run!\" she said.\n    He ran *as fast\nas* he could, down the long hill and past the old mill, never once looking back at her.\n\tThe end.\n")
	want := "\"Run!\" she said.\n\nHe ran *as fast*\n\n*as* he could, down the long hill and past the old mill, never once looking back at her.\n\nThe end.\n"
	if got := firstScene(t, r); got != want {
		t.Errorf("scene = %q, want %q", got, want)
	}

	// Lines wrapped at a fixed width are joined.
	r = importMD(t, `# One

The wind came up from the harbour a little before midnight, and by the
time the bells had finished it was strong enough to lift the slates from
the roof of the old chapel and drop them, one by one, into the square.

Nobody slept. Mrs Harker lit the lamp in the front window and sat beside
it with her hands folded, listening, the way her mother had listened, for
the sound of oars.
`)
	body := firstScene(t, r)
	if n := strings.Count(body, "\n\n"); n != 1 || !strings.Contains(body, "by the time the bells") {
		t.Errorf("wrapped text = %q", body)
	}
	if !hasNote(r, "wrapped") {
		t.Errorf("notes = %q", r.Notes)
	}

	// Two spaces or a backslash at the end: a line break in the paragraph.
	r = importMD(t, "# One\n\nRoses are red,  \nviolets\\\nare blue.\n")
	if got, want := firstScene(t, r), "Roses are red,\\\nviolets\\\nare blue.\n"; got != want {
		t.Errorf("verse = %q, want %q", got, want)
	}
}

func TestMarkdownFootnotes(t *testing.T) {
	r := importMD(t, "# One\n\nA storm.[^a] A **ship.[^b]** Oars.^[Two *pairs*.] Not one.[^x]\n\n[^a]: The *great* one,\nof 1703.\n[^b]: Lost.\n[^c]: Unused.\n\nAfter.\n")
	body := firstScene(t, r)
	for _, want := range []string{
		"A storm.[^1] A **ship.**[^2] Oars.[^3] Not one.\\[^x\\]", "\n\nAfter.",
		"[^1]: The *great* one, of 1703.\n[^2]: Lost.\n[^3]: Two *pairs*.\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in %q", want, body)
		}
	}
	if !hasNote(r, "1 footnote that nothing refers to") {
		t.Errorf("notes = %q", r.Notes)
	}
}

func TestMarkdownObsidian(t *testing.T) {
	r := importMD(t, `%% remember the weather %%
# One
#draft #chapter/one

[[Xipo]] met [[Places/The Mill|the miller]] and ==ran==. ^a1b2

> [!quote] Old saying
> Never look back.

%%
check *this*
and that
%%

![[Scene list]]
See [a site](https://example.com) <!-- cut? -->
% mine too
`)
	want := "% remember the weather\n\nXipo met the miller and ran.\n\n> Old saying\n\n> Never look back.\n\n" +
		"% check *this*\n\n% and that\n\nSee a site\n\n% cut?\n\n% mine too\n"
	if got := firstScene(t, r); got != want {
		t.Errorf("scene = %q\nwant    %q", got, want)
	}
	wantOutline(t, r, "One[Scene 1]")
	for _, n := range []string{"Scene list", "1 link", "1 highlight", "Tags"} {
		if !hasNote(r, n) {
			t.Errorf("no note about %q in %q", n, r.Notes)
		}
	}
}

func TestMarkdownOurOwnForms(t *testing.T) {
	r := importMD(t, "# One\n\n::: center\nThe End\n:::\n\nThe dragon said [Hrrrk, little thief]{.dragon-speech}.\n\n- one\n- two\n\n5 \\* 3 &amp; 2 < 4\n")
	want := "::: center\nThe End\n:::\n\nThe dragon said Hrrrk, little thief.\n\n- one\n\n- two\n\n5 \\* 3 & 2 < 4\n"
	if got := firstScene(t, r); got != want {
		t.Errorf("scene = %q\nwant    %q", got, want)
	}
}

func TestMarkdownTablesCodeHTML(t *testing.T) {
	r := importMD(t, "# One\n\n| a | b |\n|---|---|\n| c | *d* |\n\n```\nx = 1\n```\n\n<p align=\"center\">Hello<br>there &amp; all</p>\n\nA<br>b <u>c</u>.\n")
	want := "a | b\n\nc | *d*\n\nx = 1\n\nHello\n\nthere & all\n\nA\\\nb c.\n"
	if got := firstScene(t, r); got != want {
		t.Errorf("scene = %q\nwant    %q", got, want)
	}
}

func TestMarkdownPictures(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"vault/.obsidian/app.json":           "{}",
		"vault/files/Pasted image (1).png":   "png one",
		"vault/Book/pics/map.JPG":            "jpg",
		"vault/Book/One.md":                  "# One\n\n![[Pasted image (1).png|300]]\n\n![Map](pics/map.JPG) ![](gone.png) ![](https://x.org/web.png)\n\n![again](<../files/Pasted image (1).png>)\n",
		"vault/.trash/gone.png":              "deleted",
		"secret.png":                         "outside the vault",
		"vault/Book/not in the text/new.png": "unused",
	})
	r := importFile(t, filepath.Join(dir, "vault", "Book", "One.md"))
	var got []string
	for _, im := range r.Images {
		got = append(got, im.Name+"="+string(im.Data)+" "+im.Mime)
	}
	want := []string{"Pasted-image-1.png=png one image/png", "map.jpg=jpg image/jpeg"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("images = %q, want %q", got, want)
	}
	if !hasNote(r, "2 pictures were not found: gone.png, web.png") {
		t.Errorf("notes = %q", r.Notes)
	}
	if body := firstScene(t, r); strings.Count(body, "![](images/Pasted-image-1.png)") != 2 {
		t.Errorf("scene = %q", body)
	}
}

func TestMarkdownEncodings(t *testing.T) {
	for name, text := range map[string]string{
		"utf-8 with a mark": "\uFEFF# Café\r\n\r\nText.\r\n",
		"windows-1252":      "# Caf\xe9\n\nText.\n",
		"utf-16":            "\xff\xfe#\x00 \x00C\x00a\x00f\x00\xe9\x00\n\x00\n\x00T\x00e\x00x\x00t\x00.\x00",
	} {
		r := importMD(t, text)
		if got := outline(r.Nodes); got != "Café[Scene 1]" || firstScene(t, r) != "Text.\n" {
			t.Errorf("%s: %q %q", name, got, firstScene(t, r))
		}
	}
	p := filepath.Join(writeFiles(t, map[string]string{"x.md": "PK\x00\x01"}), "x.md")
	if _, err := Read(p); err == nil {
		t.Error("a file that isn't text was read")
	}
	if r := importMD(t, ""); len(r.Nodes) != 0 {
		t.Errorf("empty file = %s", outline(r.Nodes))
	}
}

func TestMarkdownFolder(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"My Book/.obsidian/app.json":                "{}",
		"My Book/00 Prologue.md":                    "---\nauthor: Ada Writer\n---\nBefore.[^1]\n\n[^1]: First.\n",
		"My Book/1 Part One/2 Landfall.md":          "Two.\n\n***\n\nThree.[^1]\n\n[^1]: Second.\n",
		"My Book/1 Part One/10 Home.md":             "# Home at Last\n\nTen.\n\n## The door\n\nIt opened.\n",
		"My Book/2 The Return/Chapter 1/Scene 2.md": "B.\n",
		"My Book/2 The Return/Chapter 1/Scene 1.md": "A.\n",
		"My Book/3 Chapters.md":                     "# Twelve\n\nx\n\n# Thirteen\n\ny\n",
		"My Book/4 Chapter 14/Morning.md":           "z\n",
		"My Book/Characters/Xipo.md":                "Tall.\n",
		"My Book/5 Empty/picture.png":               "",
		"My Book/notes.txt":                         "not Markdown",
		"My Book/.trash/Old.md":                     "gone\n",
	})
	r := importFile(t, filepath.Join(dir, "My Book"))
	if r.Title != "My Book" || r.Author != "Ada Writer" {
		t.Errorf("title, author = %q, %q", r.Title, r.Author)
	}
	wantOutline(t, r, "Prologue[Scene 1], "+
		"Part One[Landfall[Scene 1, Scene 2], Home at Last[Scene 1, The door]], "+
		"The Return[Chapter 1[Scene 1, Scene 2]], Twelve[Scene 1], Thirteen[Scene 1], Chapter 14[Morning]")
	if !hasNote(r, "look like notes: Characters") || !hasNote(r, "parts: Part One, The Return") {
		t.Errorf("notes = %q", r.Notes)
	}
	// Two files' [^1] stay apart.
	if b := firstScene(t, r); !strings.Contains(b, "[^1]: First.") {
		t.Errorf("prologue = %q", b)
	}
	if b := r.Nodes[1].Children[0].Children[1].Body; !strings.Contains(b, "[^1]: Second.") {
		t.Errorf("landfall = %q", b)
	}
}

func TestMarkdownFolderEmpty(t *testing.T) {
	if _, err := Read(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no Markdown") {
		t.Errorf("err = %v", err)
	}
}

func TestMarkdownFolderNumbers(t *testing.T) {
	r := importFile(t, writeFiles(t, map[string]string{
		"1 Part One/1 Landfall.md": "a", "1 Part One/2 Sea.md": "b", "2 Part Two/3 Home.md": "c",
	}))
	wantOutline(t, r, "Part One[Landfall[Scene 1], Sea[Scene 1]], Part Two[Home[Scene 1]]")
	r = importFile(t, writeFiles(t, map[string]string{"12 Angry Men.md": "a"}))
	wantOutline(t, r, "12 Angry Men[Scene 1]")
	r = importFile(t, writeFiles(t, map[string]string{"1984.md": "a", "Home.md": "b", "3 Bears.md": "c"}))
	wantOutline(t, r, "3 Bears[Scene 1], 1984[Scene 1], Home[Scene 1]")
}

func TestMarkdownIndex(t *testing.T) {
	files := map[string]string{
		"Arrival.md": "a", "Beginning.md": "b", "gate.md": "# The Gate\n\nc", "deep/Mill.md": "d", "Draft.md": "e",
		"Characters/Xipo.md": "Tall.",
	}
	for _, c := range []struct{ name, index, text, title, want string }{
		{"a list of links", "main.md", "[[Beginning]]\n[[Arrival]]\n[[Mill|The Old Mill]]\n[[Xipo]]\n", "",
			"Beginning[Scene 1], Arrival[Scene 1], deep[The Old Mill[Scene 1]]"},
		{"parts and scenes", "main.md", "# The Salt Road\n\nMy book.\n\n## Part One\n1. [[Beginning]]\n   - [[gate]]\n\n## Later\n- [[Arrival]]\n\n## People\n- [[Xipo]]\n", "The Salt Road",
			"Part One[Beginning[Scene 1, The Gate]], Later[Arrival[Scene 1]]"},
		{"chapters of scenes", "main.md", "- Chapter 1\n  - [[Beginning]]\n  - [[gate]]\n- Chapter 2\n  - [[Arrival]]\n", "",
			"Chapter 1[Beginning, The Gate], Chapter 2[Arrival]"},
		{"one title", "main.md", "# The Salt Road\n- [[Beginning]]\n- [[Arrival]]\n", "The Salt Road",
			"Beginning[Scene 1], Arrival[Scene 1]"},
		{"embeds", "main.md", "![[Beginning]]\n\n![[Arrival#Start]]\n", "", "Beginning[Scene 1], Arrival[Scene 1]"},
		{"mdBook", "SUMMARY.md", "# Summary\n\n[Before](Beginning.md)\n\n# The Road\n\n- [Landfall](./Arrival.md)\n  - [In](gate.md)\n- [Not written]()\n", "",
			"Before[Scene 1], The Road[Landfall[Scene 1, The Gate]]"},
		{"Longform", "Index.md", "---\nlongform:\n  format: scenes\n  title: Salt\n  workflow: Default Workflow\n  sceneFolder: /\n  scenes:\n    - Beginning\n    - - gate\n      - Mill\n    - Arrival\n  ignoredFiles: []\n---\nPlans.\n", "Salt",
			"Beginning[Scene 1, The Gate, Mill], Arrival[Scene 1]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, files)
			os.WriteFile(filepath.Join(dir, c.index), []byte(c.text), 0o644)
			r := importFile(t, dir)
			wantOutline(t, r, c.want)
			if r.Index != c.index || (c.title != "" && r.Title != c.title) {
				t.Errorf("index, title = %q, %q", r.Index, r.Title)
			}
			if !hasNote(r, "doesn't link to them: ") || !hasNote(r, "Draft.md") {
				t.Errorf("notes = %q", r.Notes)
			}
			// The author can say no.
			doc, err := ReadFolderBy(dir, ByName)
			if err != nil {
				t.Fatal(err)
			}
			if r := Build(doc); r.Index != "" || !reflect.DeepEqual(r.IndexFiles, []string{c.index}) || r.Nodes[0].Title != "Arrival" {
				t.Errorf("by name: %q %q %s", r.Index, r.IndexFiles, outline(r.Nodes))
			}
		})
	}
}

// Parts come from the folders when the index doesn't name any, and a chapter
// that only mentions others is offered but not taken for an index.
func TestMarkdownIndexFolders(t *testing.T) {
	files := map[string]string{
		"1 One/a.md": "a", "1 One/b.md": "b", "2 Two/c.md": "c", "3 End.md": "d",
		"main.md": "- [[b]]\n- [[a]]\n- [[c]]\n- [[3 End]]\n",
	}
	r := importFile(t, writeFiles(t, files))
	wantOutline(t, r, "One[b[Scene 1], a[Scene 1]], Two[c[Scene 1]], End[Scene 1]")

	// Parts from the index, chapters from the folders.
	r = importFile(t, writeFiles(t, map[string]string{
		"Chapter 1/x.md": "x", "Chapter 1/y.md": "y", "Chapter 2/z.md": "z",
		"main.md": "# Dawn\n[[y]]\n[[x]]\n# Dusk\n[[z]]\n",
	}))
	wantOutline(t, r, "Dawn[Chapter 1[y, x]], Dusk[Chapter 2[z]]")

	files["main.md"] = "It began\nwhere [[a]] had\nended, she thought,\nand not\nin [[c]].\n"
	r = importFile(t, writeFiles(t, files))
	if r.Index != "" || !reflect.DeepEqual(r.IndexFiles, []string{"main.md"}) {
		t.Errorf("index = %q of %q", r.Index, r.IndexFiles)
	}
}

func TestNaturalLess(t *testing.T) {
	names := []string{"1", "02 b", "2 c", "10 a", "Chapter 2", "Chapter 10", "chapter 10a", "Z"}
	for i := range names {
		for j := range names {
			if got := naturalLess(names[i], names[j]); got != (i < j) {
				t.Errorf("naturalLess(%q, %q) = %v", names[i], names[j], got)
			}
		}
	}
}
