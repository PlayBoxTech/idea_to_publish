package importer

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"golang.org/x/text/encoding/charmap"
)

// Markdown files, plain or from Obsidian. The text is tidied line by line
// first (prepare: what Markdown has no word for, such as Obsidian's links,
// comments and embeds), then parsed with goldmark and turned into blocks.
//
// Two things differ from ordinary Markdown, because authors' files do:
//   - A single line break starts a new paragraph, as in our editor and in
//     Obsidian, unless the file's lines are wrapped at a fixed width; then
//     they are joined again (isWrapped).
//   - Lines starting with spaces or a tab are ordinary paragraphs, not code.

// ReadMarkdown reads one Markdown file.
func ReadMarkdown(name string) (*Document, error) {
	src, err := readText(name)
	if err != nil {
		return nil, err
	}
	doc := newDocument()
	r := &mdReader{doc: doc, find: pictureFinder(name)}
	meta, blocks := r.read(src, name, "")
	doc.Title, doc.Author = meta.title, meta.author
	markTitle(blocks, meta.title)
	doc.Blocks = notesAfterHeading(blocks)
	r.addNotes()
	return doc, nil
}

func newDocument() *Document {
	return &Document{Footnotes: map[string][]Block{}, Images: map[string]Image{}}
}

// markTitle: a first heading that repeats the file's title is the book's
// title, not a chapter, as long as there are other headings.
func markTitle(blocks []Block, title string) {
	first, headings := firstText(blocks), 0
	for _, b := range blocks {
		if b.Kind == Heading {
			headings++
		}
	}
	if title != "" && headings > 1 && blocks[first].Kind == Heading &&
		strings.EqualFold(strings.TrimSpace(blocks[first].PlainText()), title) {
		blocks[first].Style = "Title"
	}
}

// notesAfterHeading moves the author's notes at the very top of a file under
// its first heading, so they don't become a chapter of their own.
func notesAfterHeading(blocks []Block) []Block {
	n := 0
	for n < len(blocks) && blocks[n].Note {
		n++
	}
	if n == 0 || n == len(blocks) || blocks[n].Kind != Heading {
		return blocks
	}
	// Past a title too: nothing but headings before the notes' new place.
	h := n
	for h < len(blocks) && blocks[h].Kind == Heading {
		h++
	}
	out := append([]Block{}, blocks[n:h]...)
	out = append(out, blocks[:n]...)
	return append(out, blocks[h:]...)
}

// readText reads a text file as UTF-8 with plain line ends. Files saved as
// UTF-16 or Windows-1252 (old Windows editors) are converted.
func readText(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		big := b[0] == 0xFE
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			lo, hi := b[i], b[i+1]
			if big {
				lo, hi = hi, lo
			}
			u = append(u, uint16(hi)<<8|uint16(lo))
		}
		b = []byte(string(utf16.Decode(u)))
	case bytes.IndexByte(b, 0) >= 0:
		return "", errors.New("this isn't a text file")
	case !utf8.Valid(b):
		if b, err = charmap.Windows1252.NewDecoder().Bytes(b); err != nil {
			return "", err
		}
	}
	s := strings.TrimPrefix(string(b), "\uFEFF")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n"), nil
}

// mdReader reads one or more Markdown files into one Document, counting what
// it could not bring across.
type mdReader struct {
	doc  *Document
	find func(file, target string) string // a picture's path, "" = not found

	defs  map[string]bool // footnotes defined in the file being read
	notes []string        // the author's notes, as typed (see noteMark)

	links, highlights, tables, code, spans, tags, properties int
	joined, unusedNotes                                      int
	missing, embeds                                          []string
}

// mdMeta is what the properties at the top of a file say.
type mdMeta struct{ title, author string }

// Marks put in by prepare, found again after parsing. They are from Unicode's
// private use area, so they can't be in the text.
const (
	breakMark = "\uE000" // a scene break
	noteMark  = "\uE001" // the author's note: its number in mdReader.notes follows
)

var (
	mdComment = regexp.MustCompile(`(?s)%%(.*?)%%|<!--(.*?)-->`)
	// novelWriter's own lines at the top of its files ("%%~name: Scene").
	mdNovelWriter = regexp.MustCompile(`(?m)^%%~.*\n?`)
	mdEmbed       = regexp.MustCompile(`!\[\[([^\[\]\n]+)\]\]`)
	mdWikiLink    = regexp.MustCompile(`\[\[([^\[\]\n]+)\]\]`)
	mdInline      = regexp.MustCompile(`\^\[([^\[\]\n]+)\]`) // ^[a footnote in the text]
	mdBlockID     = regexp.MustCompile(`(^|[ \t])\^[A-Za-z0-9-]+[ \t]*$`)
	mdMarked      = regexp.MustCompile(`==([^=\s](?:[^=\n]*[^=\s])?)==`)
	mdCallout     = regexp.MustCompile(`^([ \t]*(?:>[ \t]*)+)\[![^\]\n]+\][+-]?[ \t]*`)
	mdTagLine     = regexp.MustCompile(`^[ \t]*(?:#[\p{L}\d_/-]*[\p{L}_][\p{L}\d_/-]*[ \t]*)+$`)
	mdSpan        = regexp.MustCompile(`\[([^\[\]\n]*)\]\{[^{}\n]*\}`)
	mdHeadAttr    = regexp.MustCompile(`^(#{1,6}[ \t].*?)[ \t]*\{[^{}\n]*\}[ \t]*$`)
	mdFootDef     = regexp.MustCompile(`^ {0,3}\[\^([^\]\s]+)\]:[ \t]?(.*)$`)
	mdFootRef     = regexp.MustCompile(`\[\^([^\]\s]+)\]`)
	mdCodeLine    = regexp.MustCompile("^ {0,3}```")
	mdFence       = regexp.MustCompile(`^:::+\s*(?:\{\s*\.)?(center|centre|right)\b.*$`)
	mdFenceEnd    = regexp.MustCompile(`^:::+\s*$`)
	mdNotProse    = regexp.MustCompile(`^\s*(?:$|#{1,6}\s|>|[-+*]\s|\d+[.)]\s|\||:::|%|` + breakMark + `|` + noteMark + `)`)
	mdTag         = regexp.MustCompile(`(?s)<[^>]*>`)
	mdLineTag     = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|h[1-6]|li|center)>`)
)

// markdownParser is goldmark without indented code: authors indent
// paragraphs with spaces or a tab.
var markdownParser = func() parser.Parser {
	var blocks []util.PrioritizedValue
	indented := parser.NewCodeBlockParser()
	for _, v := range parser.DefaultBlockParsers() {
		if fmt.Sprintf("%T", v.Value) != fmt.Sprintf("%T", indented) {
			blocks = append(blocks, v)
		}
	}
	return goldmark.New(
		goldmark.WithParser(parser.NewParser(
			parser.WithBlockParsers(blocks...),
			parser.WithInlineParsers(parser.DefaultInlineParsers()...),
			parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
		)),
		goldmark.WithExtensions(extension.Strikethrough, extension.Table),
	).Parser()
}()

// read turns one file's text into blocks. prefix keeps its footnotes apart
// from other files'.
func (r *mdReader) read(src, file, prefix string) (mdMeta, []Block) {
	meta, src := r.frontMatter(src)
	lines, defs := r.prepare(src)
	wrapped := isWrapped(lines)
	if wrapped {
		r.joined++
	}

	r.defs = map[string]bool{}
	for _, d := range defs {
		r.defs[d.label] = true
	}
	w := &mdWalker{r: r, file: file, prefix: prefix, wrapped: wrapped}
	blocks := w.parse(strings.Join(lines, "\n"))
	used := map[string]bool{}
	for _, b := range blocks {
		for _, run := range b.Runs {
			used[run.Footnote] = true
		}
	}
	for _, d := range defs {
		if !used[prefix+d.label] {
			r.unusedNotes++
			continue
		}
		if _, ok := r.doc.Footnotes[prefix+d.label]; ok {
			continue
		}
		note := &mdWalker{r: r, file: file, prefix: prefix, wrapped: true}
		r.doc.Footnotes[prefix+d.label] = note.parse(d.text)
	}
	return meta, blocks
}

// frontMatter takes the properties off the top of a file ("---", lines of
// "name: value", "---") and reads the title and author from them.
func (r *mdReader) frontMatter(src string) (mdMeta, string) {
	var m mdMeta
	if !strings.HasPrefix(src, "---\n") {
		return m, src
	}
	lines := strings.Split(src, "\n")
	end := -1
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimRight(lines[i], " \t"); t == "---" || t == "..." {
			end = i
			break
		}
	}
	if end < 0 {
		return m, src
	}
	// A scene break on the first line is not the start of properties.
	key, named := "", false
	values := map[string][]string{}
	for _, l := range lines[1:end] {
		t := strings.TrimSpace(l)
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasPrefix(t, "- ") && key != "":
			values[key] = append(values[key], unquote(t[2:]))
		case l[0] == ' ' || l[0] == '\t': // the rest of a longer value
		default:
			k, v, ok := strings.Cut(t, ":")
			if !ok || (v != "" && v[0] != ' ') || len(strings.Fields(k)) > 3 {
				return m, src
			}
			named = true
			key = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") && !strings.HasPrefix(v, "[[") {
				for _, p := range strings.Split(v[1:len(v)-1], ",") {
					values[key] = append(values[key], unquote(p))
				}
			} else if v != "" {
				values[key] = []string{unquote(v)}
			}
		}
	}
	if !named && end > 1 {
		return m, src
	}
	for k, v := range values {
		switch k {
		case "title":
			m.title = strings.Join(v, " ")
		case "author", "authors":
			m.author = strings.Join(v, ", ")
		default:
			r.properties++
		}
	}
	return m, strings.Join(lines[end+1:], "\n")
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if n := len(s); n >= 2 && (s[0] == '"' || s[0] == '\'') && s[n-1] == s[0] {
		s = s[1 : n-1]
	}
	return strings.TrimSpace(mdWikiLink.ReplaceAllStringFunc(s, linkText))
}

type mdNote struct{ label, text string }

// note keeps a note's text out of the parser's way, so it stays as typed.
func (r *mdReader) note(s string) string {
	r.notes = append(r.notes, s)
	return noteMark + strconv.Itoa(len(r.notes)-1)
}

// prepare turns what goldmark doesn't know into something it does, and takes
// the footnotes' texts out.
func (r *mdReader) prepare(src string) (lines []string, defs []mdNote) {
	src = mdNovelWriter.ReplaceAllString(src, "")
	// Comments are the author's notes to self: each line becomes a % line.
	src = mdComment.ReplaceAllStringFunc(src, func(m string) string {
		g := mdComment.FindStringSubmatch(m)
		out := ""
		for _, l := range strings.Split(g[1]+g[2], "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out += "\n\n" + r.note(l)
			}
		}
		if out == "" {
			return ""
		}
		return out + "\n\n"
	})

	in := strings.Split(src, "\n")
	code := false
	// apart adds a line with blank lines around it, so it stands alone.
	apart := func(l string) { lines = append(lines, "", l, "") }
	for i := 0; i < len(in); i++ {
		l := in[i]
		if mdCodeLine.MatchString(l) {
			code = !code
			lines = append(lines, l)
			continue
		}
		if code || strings.HasPrefix(l, noteMark) {
			lines = append(lines, l)
			continue
		}
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "%") {
			if t = strings.TrimSpace(strings.TrimLeft(t, "%")); t != "" {
				apart(r.note(t))
			}
			continue
		}
		if m := mdFootDef.FindStringSubmatch(l); m != nil {
			note := []string{m[2]}
			for i+1 < len(in) && !mdFootDef.MatchString(in[i+1]) {
				next := in[i+1]
				if strings.TrimSpace(next) == "" {
					// A blank line, then an indented one: still the note.
					if i+2 >= len(in) || strings.TrimSpace(in[i+2]) == "" || !strings.HasPrefix(strings.ReplaceAll(in[i+2], "\t", "    "), "  ") {
						break
					}
				}
				i++
				note = append(note, strings.TrimSpace(next))
			}
			defs = append(defs, mdNote{m[1], r.inlineForms(strings.Join(note, "\n"))})
			continue
		}
		if t != "" && r.isBreakLine(t, lines) {
			apart(breakMark)
			continue
		}
		if mdFence.MatchString(t) || mdFenceEnd.MatchString(t) {
			apart(t)
			continue
		}
		if mdTagLine.MatchString(l) {
			r.tags++
			continue
		}
		l = mdBlockID.ReplaceAllString(l, "")
		l = mdCallout.ReplaceAllString(l, "$1")
		l = mdHeadAttr.ReplaceAllString(l, "$1")
		l = mdInline.ReplaceAllStringFunc(l, func(m string) string {
			label := fmt.Sprintf("inline-%d", len(defs)+1)
			defs = append(defs, mdNote{label, r.inlineForms(mdInline.FindStringSubmatch(m)[1])})
			return "[^" + label + "]"
		})
		lines = append(lines, r.inlineForms(l))
	}
	return lines, defs
}

// isBreakLine: a line of only ***, ---, #, ~~~ and the like is a scene
// break. "---" or "===" right under a short line is that line's heading
// underline in Markdown; under a sentence it is meant as a break.
func (r *mdReader) isBreakLine(t string, before []string) bool {
	if len([]rune(t)) > 80 || !sceneBreakText.MatchString(t) || strings.Trim(t, ".-–—_+= ") == "" && len(strings.ReplaceAll(t, " ", "")) < 3 {
		return false
	}
	if strings.Trim(t, ".") == "" { // "..." is dialogue
		return false
	}
	if strings.Trim(t, "-") != "" && strings.Trim(t, "=") != "" {
		return true
	}
	n := len(before)
	if n == 0 || mdNotProse.MatchString(before[n-1]) {
		return true
	}
	above := strings.TrimSpace(before[n-1])
	alone := n == 1 || strings.TrimSpace(before[n-2]) == ""
	heading := alone && len(strings.Fields(above)) <= 10 && !strings.ContainsRune(".!?,;:…\"”’'", lastRune(above))
	return !heading
}

func lastRune(s string) rune {
	c, _ := utf8.DecodeLastRuneInString(s)
	return c
}

// inlineForms rewrites Obsidian's and Pandoc's forms inside a line.
func (r *mdReader) inlineForms(l string) string {
	l = mdEmbed.ReplaceAllStringFunc(l, func(m string) string {
		target := strings.TrimSpace(strings.SplitN(mdEmbed.FindStringSubmatch(m)[1], "|", 2)[0])
		if imageMime(target) == "" {
			r.embeds = append(r.embeds, target)
			return ""
		}
		return "![](<" + strings.ReplaceAll(target, "%", "%25") + ">)"
	})
	l = mdWikiLink.ReplaceAllStringFunc(l, linkText)
	l = mdSpan.ReplaceAllStringFunc(l, func(m string) string {
		r.spans++
		return mdSpan.FindStringSubmatch(m)[1]
	})
	return mdMarked.ReplaceAllStringFunc(l, func(m string) string {
		r.highlights++
		return m[2 : len(m)-2]
	})
}

// linkText is what [[Page#Heading|shown]] shows.
func linkText(m string) string {
	s := mdWikiLink.FindStringSubmatch(m)[1]
	if page, shown, ok := strings.Cut(s, "|"); ok {
		if shown = strings.TrimSpace(shown); shown != "" {
			return shown
		}
		s = page
	}
	if page, heading, ok := strings.Cut(s, "#"); ok {
		if s = page; page == "" {
			s = strings.TrimPrefix(heading, "^")
		}
	}
	return strings.TrimSpace(path.Base(s))
}

// isWrapped says whether the file's paragraphs were broken into lines at a
// fixed width (70 or 80 characters, by an editor), rather than by the author.
// In a wrapped file nearly every broken line is as full as it could be: the
// next line's first word would not have fitted.
func isWrapped(lines []string) bool {
	var lens, need []int
	ends := 0
	for i := 0; i+1 < len(lines); i++ {
		if mdNotProse.MatchString(lines[i]) || mdNotProse.MatchString(lines[i+1]) {
			continue
		}
		l := strings.TrimSpace(lines[i])
		n := utf8.RuneCountInString(l)
		lens = append(lens, n)
		need = append(need, n+1+utf8.RuneCountInString(strings.Fields(lines[i+1])[0]))
		if strings.ContainsRune(".!?…\"”", lastRune(l)) {
			ends++
		}
	}
	if len(lens) == 0 {
		return false
	}
	sorted := append([]int{}, lens...)
	sort.Ints(sorted)
	width := sorted[(len(sorted)-1)*95/100]
	if width < 40 || width > 140 || ends*10 > len(lens)*6 {
		return false
	}
	full := 0
	for _, n := range need {
		if n >= width-2 {
			full++
		}
	}
	return full*100 >= len(lens)*85
}

// mdWalker turns a parsed file into blocks.
type mdWalker struct {
	r       *mdReader
	file    string
	prefix  string
	wrapped bool

	src    []byte
	blocks []Block
	align  string
}

func (w *mdWalker) parse(s string) []Block {
	w.src = []byte(s)
	w.children(markdownParser.Parse(text.NewReader(w.src)), Block{})
	return w.blocks
}

// children walks blocks; like carries what surrounds them (a quote, a list).
func (w *mdWalker) children(n ast.Node, like Block) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		w.block(c, like)
	}
}

func (w *mdWalker) block(n ast.Node, like Block) {
	switch t := n.(type) {
	case *ast.Heading:
		b := Block{Kind: Heading, Level: t.Level, Runs: w.runs(t)}
		if strings.TrimSpace(b.PlainText()) == "" {
			return
		}
		if like.Quote || like.List {
			b.Kind, b.Level, b.Quote, b.List = Paragraph, 0, like.Quote, like.List
		}
		w.blocks = append(w.blocks, b)
	case *ast.Blockquote:
		like.Quote = true
		w.children(t, like)
	case *ast.List, *ast.ListItem:
		like.List = true
		w.children(t, like)
	case *ast.ThematicBreak:
		w.blocks = append(w.blocks, Block{Kind: SceneBreak})
	case *ast.FencedCodeBlock:
		w.r.code++
		w.plainLines(blockText(t, w.src), like)
	case *ast.HTMLBlock:
		s := blockText(t, w.src)
		if t.HasClosure() {
			s += string(t.ClosureLine.Value(w.src))
		}
		s = mdTag.ReplaceAllString(mdLineTag.ReplaceAllString(s, "\n"), "")
		w.plainLines(html.UnescapeString(s), like)
	case *extast.Table:
		w.r.tables++
		for row := t.FirstChild(); row != nil; row = row.NextSibling() {
			b := like
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				if len(b.Runs) > 0 {
					b.Runs = append(b.Runs, Run{Text: " | "})
				}
				b.Runs = append(b.Runs, w.runs(cell)...)
			}
			w.paragraph(b)
		}
	default:
		if n.Type() == ast.TypeBlock {
			b := like
			b.Runs = w.runs(n)
			w.paragraph(b)
		}
	}
}

func blockText(n ast.Node, src []byte) string {
	var sb strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		s := n.Lines().At(i)
		sb.Write(s.Value(src))
	}
	return sb.String()
}

func (w *mdWalker) plainLines(s string, like Block) {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			b := like
			b.Runs = []Run{{Text: l}}
			w.paragraph(b)
		}
	}
}

// softBreak marks a line break in the file inside a paragraph.
const softBreak = "\n"

// paragraph adds a paragraph, or one for each of its lines.
func (w *mdWalker) paragraph(b Block) {
	t := strings.TrimSpace(b.PlainText())
	switch {
	case strings.HasPrefix(t, breakMark):
		w.blocks = append(w.blocks, Block{Kind: SceneBreak})
		return
	case strings.HasPrefix(t, noteMark):
		if n, err := strconv.Atoi(strings.TrimPrefix(t, noteMark)); err == nil && n < len(w.r.notes) {
			w.blocks = append(w.blocks, Block{Note: true, Runs: []Run{{Text: w.r.notes[n]}}})
		}
		return
	case mdFenceEnd.MatchString(t):
		w.align = ""
		return
	}
	if m := mdFence.FindStringSubmatch(t); m != nil {
		w.align = normAlign(m[1])
		return
	}
	b.Align = w.align
	line := b
	line.Runs = nil
	add := func() {
		line.Runs = w.footnotes(mergeRuns(line.Runs))
		if len(line.Runs) > 0 {
			w.blocks = append(w.blocks, line)
		}
		line.Runs = nil
	}
	for _, r := range b.Runs {
		if r.Text != softBreak {
			line.Runs = append(line.Runs, r)
		} else if w.wrapped {
			r.Text = " "
			line.Runs = append(line.Runs, r)
		} else {
			add()
		}
	}
	add()
}

// footnotes finds [^1] in the text, for the footnotes this file defines.
func (w *mdWalker) footnotes(runs []Run) []Run {
	var out []Run
	for _, r := range runs {
		s, at := r.Text, 0
		for _, m := range mdFootRef.FindAllStringSubmatchIndex(s, -1) {
			label := s[m[2]:m[3]]
			if !w.r.defs[label] {
				continue
			}
			before := r
			before.Text = s[at:m[0]]
			out = append(out, before, Run{Footnote: w.prefix + label})
			at = m[1]
		}
		if at > 0 {
			r.Text = s[at:]
		}
		out = append(out, r)
	}
	return mergeRuns(out)
}

// runs flattens a block's inline content.
func (w *mdWalker) runs(n ast.Node) []Run {
	var out []Run
	var walk func(n ast.Node, f Run)
	walk = func(n ast.Node, f Run) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			add := func(s string) {
				r := f
				r.Text = s
				out = append(out, r)
			}
			switch t := c.(type) {
			case *ast.Text:
				v := t.Segment.Value(w.src)
				if !t.IsRaw() {
					v = util.UnescapePunctuations(util.ResolveEntityNames(util.ResolveNumericReferences(v)))
				}
				add(string(v))
				if t.HardLineBreak() {
					out = append(out, Run{LineBreak: true})
				} else if t.SoftLineBreak() {
					add(softBreak)
				}
			case *ast.String:
				add(string(t.Value))
			case *ast.Emphasis:
				g := f
				if t.Level >= 2 {
					g.Bold = true
				} else {
					g.Italic = true
				}
				walk(t, g)
			case *extast.Strikethrough:
				g := f
				g.Strike = true
				walk(t, g)
			case *ast.Image:
				if key := w.r.picture(w.file, string(t.Destination)); key != "" {
					out = append(out, Run{Image: key})
				}
			case *ast.AutoLink:
				add(string(t.Label(w.src)))
			case *ast.RawHTML:
				var tag []byte
				for i := 0; i < t.Segments.Len(); i++ {
					s := t.Segments.At(i)
					tag = append(tag, s.Value(w.src)...)
				}
				if strings.HasPrefix(strings.ToLower(string(tag)), "<br") {
					out = append(out, Run{LineBreak: true})
				}
			case *ast.Link:
				w.r.links++
				walk(t, f)
			default:
				walk(c, f)
			}
		}
	}
	walk(n, Run{})
	return out
}

// maxPicture is the largest picture brought in, so a stray huge file isn't.
const maxPicture = 50 << 20

// picture reads a picture the text shows and returns its key, "" if the file
// can't be found or a book can't show it.
func (r *mdReader) picture(file, target string) string {
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	target = strings.TrimPrefix(strings.ReplaceAll(target, `\`, "/"), "./")
	p := ""
	if imageMime(target) != "" && !strings.Contains(target, "://") {
		p = r.find(file, target)
	}
	if p == "" {
		if !strings.HasPrefix(target, "data:") {
			r.missing = append(r.missing, path.Base(target))
		} else {
			r.missing = append(r.missing, "a picture inside the text")
		}
		return ""
	}
	if _, ok := r.doc.Images[p]; ok {
		return p
	}
	info, err := os.Stat(p)
	if err != nil || info.Size() > maxPicture {
		r.missing = append(r.missing, path.Base(target))
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		r.missing = append(r.missing, path.Base(target))
		return ""
	}
	r.doc.Images[p] = Image{Name: pictureName(filepath.Base(p)), Mime: imageMime(p), Data: data}
	return p
}

// pictureName makes a file name that works in ![](images/name): no spaces
// (Obsidian's "Pasted image 2026.png") or brackets.
var notInPictureName = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

func pictureName(name string) string {
	ext := path.Ext(name)
	base := strings.Trim(notInPictureName.ReplaceAllString(strings.TrimSuffix(name, ext), "-"), "-")
	if base == "" {
		base = "image"
	}
	return base + strings.ToLower(ext)
}

// addNotes says what was left out or changed.
func (r *mdReader) addNotes() {
	add := func(n int, one, many string) {
		if n == 1 {
			r.doc.Notes = append(r.doc.Notes, one)
		} else if n > 1 {
			r.doc.Notes = append(r.doc.Notes, strings.ReplaceAll(many, "%d", fmt.Sprint(n)))
		}
	}
	if r.joined > 0 {
		r.doc.Notes = append(r.doc.Notes, "The text was wrapped at a fixed width, so its lines were joined back into paragraphs.")
	}
	add(len(unique(r.missing)), "1 picture was not found: "+names(r.missing), "%d pictures were not found: "+names(r.missing))
	add(len(unique(r.embeds)), "1 embedded note was left out: "+names(r.embeds), "%d embedded notes were left out: "+names(r.embeds))
	add(r.links, "1 link was turned into plain text.", "%d links were turned into plain text.")
	add(r.tables, "1 table was turned into plain paragraphs.", "%d tables were turned into plain paragraphs.")
	add(r.code, "1 code block was turned into plain paragraphs.", "%d code blocks were turned into plain paragraphs.")
	add(r.highlights, "1 highlight was removed (its text was kept).", "%d highlights were removed (their text was kept).")
	add(r.spans, "1 piece of text in a character font or style was made plain.", "%d pieces of text in a character font or style were made plain.")
	add(r.unusedNotes, "1 footnote that nothing refers to was left out.", "%d footnotes that nothing refers to were left out.")
	if r.tags > 0 || r.properties > 0 {
		r.doc.Notes = append(r.doc.Notes, "Tags and properties were left out.")
	}
}

func unique(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// names lists up to five names.
func names(list []string) string {
	list = unique(list)
	if len(list) > 5 {
		return strings.Join(list[:5], ", ") + fmt.Sprintf(" and %d more", len(list)-5)
	}
	return strings.Join(list, ", ")
}
