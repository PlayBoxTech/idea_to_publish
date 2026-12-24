package epub

import (
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// lineParagraphs makes every line its own paragraph. In Markdown a single
// line break only wraps a paragraph, but the editor reads like Word: an
// author presses Enter once and sees a new paragraph, so the book has one
// too. A line ending in "\" (how the importers write Word's Shift+Enter)
// stays a line break inside its paragraph.
//
// This is done on the parsed text rather than by adding blank lines, so
// that bold or italic running over several lines is kept on each of them.
type lineParagraphs struct{}

func (lineParagraphs) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	var blocks []ast.Node
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && (n.Kind() == ast.KindParagraph || n.Kind() == ast.KindTextBlock) {
			blocks = append(blocks, n)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	for _, b := range blocks {
		lines := splitLines(b, func() ast.Node { return ast.NewParagraph() })
		// The first line stays in the block (in a list item that is a
		// TextBlock, which has no <p>); the others follow it.
		moveChildren(b, lines[0])
		var after ast.Node = b
		for _, l := range lines[1:] {
			b.Parent().InsertAfter(b.Parent(), after, l)
			after = l
		}
	}
}

// splitLines takes n's children out and deals them into one node per line,
// each made by newNode.
func splitLines(n ast.Node, newNode func() ast.Node) []ast.Node {
	cur := newNode()
	out := []ast.Node{cur}
	next := func() {
		cur = newNode()
		out = append(out, cur)
	}
	for c := n.FirstChild(); c != nil; {
		following := c.NextSibling()
		var pieces []ast.Node
		switch t := c.(type) {
		case *ast.Emphasis:
			pieces = splitLines(t, func() ast.Node { return ast.NewEmphasis(t.Level) })
		case *extast.Strikethrough:
			pieces = splitLines(t, func() ast.Node { return extast.NewStrikethrough() })
		default:
			pieces = []ast.Node{c}
		}
		for i, p := range pieces {
			if i > 0 {
				next()
			}
			cur.AppendChild(cur, p)
		}
		if t, ok := c.(*ast.Text); ok && t.SoftLineBreak() && !t.HardLineBreak() {
			t.SetSoftLineBreak(false)
			next()
		}
		c = following
	}
	return out
}

// moveChildren puts from's children in to, in place of its own.
func moveChildren(to, from ast.Node) {
	to.RemoveChildren(to)
	for c := from.FirstChild(); c != nil; {
		following := c.NextSibling()
		to.AppendChild(to, c)
		c = following
	}
}
