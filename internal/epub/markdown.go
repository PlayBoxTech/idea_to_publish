package epub

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// Scene Markdown is what the editor writes: CommonMark (GFM strikethrough)
// plus a few Pandoc forms the editor and importers use. Unlike in
// CommonMark, every line is its own paragraph (see lineParagraphs).
//
//	[^1] … [^1]: note        footnotes (a note runs to the next blank line)
//	[text]{.dragon-speech}   a character font (text style)
//	::: center … :::         centred (or right-aligned) paragraphs
//	* * *                    a scene break inside a scene
//	![](images/name.png)     a picture stored in the book
//	% a note                 the author's note to self (novelWriter's), left out
//
// The Pandoc forms are turned into XHTML here, before goldmark renders the
// rest. Anything the author typed that looks like HTML is escaped first, so
// the only raw HTML goldmark passes through is ours.

var (
	footDefLine = regexp.MustCompile(`^\[\^([^\]\s]+)\]:[ \t]?(.*)$`)
	noteLine    = regexp.MustCompile(`^[ \t]*%`)
	footRef     = regexp.MustCompile(`\[\^([^\]\s]+)\]`)
	span        = regexp.MustCompile(`\[([^\[\]\n]*)\]\{\.([a-z0-9][a-z0-9-]*)\}`)
	fenceOpen   = regexp.MustCompile(`^:::\s*(center|right)\s*$`)
	fenceClose  = regexp.MustCompile(`^:::\s*$`)
	breakLine   = regexp.MustCompile(`^[\s*#~•·⁂◆◇❖§\-–—]+$`) // not ".": "..." alone is dialogue
	imageRef    = regexp.MustCompile(`!\[([^\]]*)\]\(images/([^)\s]+)\)`)
)

// markdown renders Markdown to XHTML: strikethrough, typographic quotes and
// dashes (as characters, since XHTML has no named entities), and our own
// raw HTML passed through.
var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.Strikethrough,
		extension.NewTypographer(extension.WithTypographicSubstitutions(extension.TypographicSubstitutions{
			extension.LeftSingleQuote:  []byte("‘"),
			extension.RightSingleQuote: []byte("’"),
			extension.LeftDoubleQuote:  []byte("“"),
			extension.RightDoubleQuote: []byte("”"),
			extension.EnDash:           []byte("—"), // "--": writers typing plain text mean an em dash
			extension.EmDash:           []byte("—"),
			extension.Ellipsis:         []byte("…"),
			extension.LeftAngleQuote:   []byte("«"),
			extension.RightAngleQuote:  []byte("»"),
			extension.Apostrophe:       []byte("’"),
		})),
	),
	goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(lineParagraphs{}, 100))),
	goldmark.WithRendererOptions(html.WithXHTML(), html.WithUnsafe()),
)

// note is a footnote found in a scene, numbered for the export.
type note struct {
	Num  int
	HTML string // the note's text, rendered
	File string // the page its reference is on (for the backlink)
}

// converter turns the scenes of one book into XHTML, numbering footnotes
// and remembering which pictures and character fonts are used.
type converter struct {
	images     map[string]bool   // pictures the book holds (name -> true)
	usedImages map[string]string // picture name -> its file in the ePub
	imageOrder []string
	usedStyles map[string]bool
	missing    map[string]bool // pictures referred to but not in the book
	noteNum    int             // the last footnote number given out
	noteHref   string          // where a reference points: "" = same page, else a page name
}

func newConverter(images map[string]bool) *converter {
	return &converter{images: images, usedImages: map[string]string{}, usedStyles: map[string]bool{}, missing: map[string]bool{}}
}

// scene renders one scene's Markdown, on page file, and returns its notes.
func (c *converter) scene(md, file string) (string, []note, error) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")

	// Take the footnotes out: "[^x]: text" and the lines after it up to a
	// blank. Lines starting with % are the author's notes, never exported.
	defs := map[string]string{}
	var body []string
	for i := 0; i < len(lines); i++ {
		if noteLine.MatchString(lines[i]) {
			continue
		}
		m := footDefLine.FindStringSubmatch(lines[i])
		if m == nil {
			body = append(body, lines[i])
			continue
		}
		text := []string{m[2]}
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" && !footDefLine.MatchString(lines[i+1]) {
			i++
			text = append(text, lines[i])
		}
		defs[m[1]] = strings.Join(text, "\n")
	}

	// Number the references in reading order; a reference with no note
	// stays as typed.
	var notes []note
	nums := map[string]int{}
	text := c.inline(strings.Join(body, "\n"))
	text = footRef.ReplaceAllStringFunc(text, func(ref string) string {
		label := footRef.FindStringSubmatch(ref)[1]
		def, ok := defs[label]
		if !ok {
			return ref
		}
		n, seen := nums[label]
		if !seen {
			c.noteNum++
			n = c.noteNum
			nums[label] = n
			h, err := c.render(c.inline(def))
			if err != nil {
				h = "<p>" + escape(def) + "</p>"
			}
			notes = append(notes, note{Num: n, HTML: h, File: file})
		}
		return fmt.Sprintf(`<a class="noteref" epub:type="noteref" role="doc-noteref" id="ref-%d" href="%s#note-%d">%d</a>`,
			n, c.noteHref, n, n)
	})

	html, err := c.render(c.blocks(text))
	return html, notes, err
}

// inline escapes what the author typed and turns spans and pictures into
// XHTML or Markdown the page can use.
func (c *converter) inline(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = span.ReplaceAllStringFunc(s, func(m string) string {
		g := span.FindStringSubmatch(m)
		c.usedStyles[g[2]] = true
		return `<span class="cs-` + g[2] + `">` + g[1] + `</span>`
	})
	return imageRef.ReplaceAllStringFunc(s, func(m string) string {
		g := imageRef.FindStringSubmatch(m)
		name := strings.ReplaceAll(g[2], "&amp;", "&")
		if n, err := url.PathUnescape(name); err == nil {
			name = n
		}
		if !c.images[name] {
			c.missing[name] = true
			return ""
		}
		file, ok := c.usedImages[name]
		if !ok {
			// Its own plain name in the ePub: no spaces or signs to escape.
			file = fmt.Sprintf("image-%03d%s", len(c.imageOrder)+1, strings.ToLower(path.Ext(name)))
			c.usedImages[name] = file
			c.imageOrder = append(c.imageOrder, name)
		}
		return "![" + g[1] + "](../" + imageDir + "/" + file + ")"
	})
}

// blocks turns fence lines and scene-break lines into HTML blocks, with the
// blank lines around them that Markdown needs.
func (c *converter) blocks(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case fenceOpen.MatchString(t):
			out = append(out, "", `<div class="align-`+fenceOpen.FindStringSubmatch(t)[1]+`">`, "")
		case fenceClose.MatchString(t):
			out = append(out, "", "</div>", "")
		case t != "" && breakLine.MatchString(t):
			out = append(out, "", `<p class="scene-break" role="separator">* * *</p>`, "")
		default:
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// trailingSpace is taken off before rendering: two spaces at a line's end
// are a line break in Markdown, but here they are only a typing habit.
var trailingSpace = regexp.MustCompile(`(?m)[ \t]+$`)

func (c *converter) render(s string) (string, error) {
	s = trailingSpace.ReplaceAllString(s, "")
	var buf bytes.Buffer
	if err := markdown.Convert([]byte(s), &buf); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}

// escape makes plain text safe in XHTML.
func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return strings.ReplaceAll(s, `"`, "&quot;")
}

// CountFootnotes counts the footnotes in a scene's Markdown (their
// "[^1]: …" lines; ones inside a % note line don't count).
func CountFootnotes(md string) int {
	n := 0
	for _, l := range strings.Split(md, "\n") {
		if footDefLine.MatchString(strings.TrimRight(l, "\r")) {
			n++
		}
	}
	return n
}
