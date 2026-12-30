// Package importer makes a new book from a file written in another program.
//
// Each format has a Reader (docx.go for Word, odt.go for OpenDocument,
// mdread.go and mdfolder.go for Markdown and Obsidian) that turns its file
// into a Document: the same simple form for every format. Build then turns a
// Document into parts, chapters and scenes in Markdown, so that logic is
// written (and tested) once. To add a format, write a Reader and add it to
// the formats list in registry.go; the menu, the welcome screen and the file
// dialogs are built from that list.
package importer

// Document is a file's content in a form every reader can produce.
type Document struct {
	Title  string
	Author string
	Blocks []Block
	// Footnotes by the id used in Run.Footnote, each a few paragraphs.
	Footnotes map[string][]Block
	// Images by the key used in Run.Image.
	Images map[string]Image
	// Notes says what could not be brought across, e.g.
	// "3 comments were left out". Shown before importing.
	Notes []string
	// For a folder: the files that link to the others, and the one whose
	// order was used ("" = the file names' order).
	IndexFiles []string
	Index      string
}

// BlockKind says what a Block is.
type BlockKind int

const (
	Paragraph  BlockKind = iota
	Heading              // Level 1 is the top level
	SceneBreak           // an explicit break between scenes
	PageBreak            // a page break on its own
)

// Block is one paragraph, heading or break.
type Block struct {
	Kind  BlockKind
	Level int    // headings: 1 = top
	Role  int    // headings: rolePart, roleChapter… if the reader knows; else Build decides
	Note  bool   // the author's note to self, not part of the text (a % line)
	Style string // the paragraph style's name in the source, e.g. "Quote"
	Quote bool   // a block quotation
	List  bool   // an item in a bulleted or numbered list
	Align string // "center" or "right"; "" = left (justified text counts as left)
	Runs  []Run
}

// Run is a stretch of text with the same formatting, or a footnote
// reference, an image or a line break.
type Run struct {
	Text      string
	Bold      bool
	Italic    bool
	Strike    bool
	Footnote  string // id of the footnote referred to here
	Image     string // key of the image shown here
	LineBreak bool   // a line break inside the paragraph
}

// Image is a picture from the file.
type Image struct {
	Name string // file name, e.g. image1.png
	Mime string
	Data []byte
}

// PlainText is the block's text without formatting.
func (b Block) PlainText() string {
	s := ""
	for _, r := range b.Runs {
		if r.LineBreak {
			s += " "
		}
		s += r.Text
	}
	return s
}

// normAlign turns a file's paragraph alignment (Word's w:jc, ODT's
// fo:text-align) into a Block's Align. Justified and left are "".
func normAlign(v string) string {
	switch v {
	case "center", "centre":
		return "center"
	case "right", "end":
		return "right"
	}
	return ""
}
