package importer

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// A .docx file is a zip of XML files:
//   word/document.xml           the text
//   word/styles.xml             paragraph and character styles
//   word/footnotes.xml          footnotes (endnotes.xml: endnotes)
//   word/_rels/document.xml.rels links from the text to images
//   word/media/                 the images
//   docProps/core.xml           title and author
// Only element names are compared (not namespaces): Word, LibreOffice and
// Google Docs all write the same names.

// ReadDOCX reads a Word document.
func ReadDOCX(filename string) (*Document, error) {
	zr, err := zip.OpenReader(filename)
	if err != nil {
		return nil, errors.New("it is not a Word document (.docx), or it is damaged")
	}
	defer zr.Close()
	p := &docxParser{
		files:  map[string]*zip.File{},
		styles: map[string]*docxStyle{},
		rels:   map[string]string{},
		doc:    &Document{Footnotes: map[string][]Block{}, Images: map[string]Image{}},
	}
	for _, f := range zr.File {
		p.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	if p.files["word/document.xml"] == nil {
		return nil, errors.New("it has no word/document.xml, so it is not a Word document")
	}
	steps := []struct {
		name string
		read func(d *xml.Decoder) error
	}{
		{"docProps/core.xml", p.readCore},
		{"word/styles.xml", p.readStyles},
		{"word/_rels/document.xml.rels", p.readRels},
		{"word/footnotes.xml", func(d *xml.Decoder) error { return p.readNotes(d, "footnote", "f") }},
		{"word/endnotes.xml", func(d *xml.Decoder) error { return p.readNotes(d, "endnote", "e") }},
		{"word/document.xml", p.readBody},
	}
	for _, s := range steps {
		if err := p.parse(s.name, s.read); err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
	}
	p.notes()
	return p.doc, nil
}

type docxStyle struct {
	name    string
	basedOn string
	outline int    // -1 = not set
	align   string // w:jc as written, "" = not set
	bold    *bool
	italic  *bool
}

type docxParser struct {
	files  map[string]*zip.File
	styles map[string]*docxStyle
	rels   map[string]string // relationship id -> target, e.g. media/image1.png
	doc    *Document

	// Counted to tell the author what was left out.
	comments, textBoxes, tables, deletions, vectorImages int
}

// parse runs read on a file in the zip; a missing file is skipped.
func (p *docxParser) parse(name string, read func(d *xml.Decoder) error) error {
	f := p.files[name]
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return read(xml.NewDecoder(rc))
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// onOff reads a Word on/off property such as <w:b/> or <w:b w:val="0"/>.
func onOff(se xml.StartElement) bool {
	switch strings.ToLower(attr(se, "val")) {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

// charData reads the text up to the end of the current element.
func charData(d *xml.Decoder) (string, error) {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			sb.Write(t)
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return sb.String(), nil
}

func (p *docxParser) readCore(d *xml.Decoder) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if se, ok := tok.(xml.StartElement); ok && (se.Name.Local == "title" || se.Name.Local == "creator") {
			s, err := charData(d)
			if err != nil {
				return err
			}
			if se.Name.Local == "title" {
				p.doc.Title = strings.TrimSpace(s)
			} else {
				p.doc.Author = strings.TrimSpace(s)
			}
		}
	}
}

func (p *docxParser) readStyles(d *xml.Decoder) error {
	var st *docxStyle
	inRPr, inPPr := false, false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				st = &docxStyle{outline: -1}
				p.styles[attr(t, "styleId")] = st
			case "name":
				if st != nil {
					st.name = attr(t, "val")
				}
			case "basedOn":
				if st != nil {
					st.basedOn = attr(t, "val")
				}
			case "outlineLvl":
				if st != nil {
					st.outline, _ = strconv.Atoi(attr(t, "val"))
				}
			case "pPr":
				inPPr = true
			case "jc":
				if st != nil && inPPr {
					st.align = attr(t, "val")
				}
			case "rPr":
				inRPr = true
			case "b":
				if st != nil && inRPr {
					v := onOff(t)
					st.bold = &v
				}
			case "i":
				if st != nil && inRPr {
					v := onOff(t)
					st.italic = &v
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "pPr":
				inPPr = false
			case "rPr":
				inRPr = false
			case "style":
				st = nil
			}
		}
	}
}

func (p *docxParser) readRels(d *xml.Decoder) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" &&
			!strings.EqualFold(attr(se, "TargetMode"), "External") {
			p.rels[attr(se, "Id")] = attr(se, "Target")
		}
	}
}

// readNotes reads footnotes or endnotes, keyed prefix+id.
func (p *docxParser) readNotes(d *xml.Decoder, elem, prefix string) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != elem {
			continue
		}
		if typ := attr(se, "type"); typ == "separator" || typ == "continuationSeparator" || typ == "continuationNotice" {
			if err := d.Skip(); err != nil {
				return err
			}
			continue
		}
		blocks, err := p.readBlocks(d, elem)
		if err != nil {
			return err
		}
		p.doc.Footnotes[prefix+attr(se, "id")] = blocks
	}
}

func (p *docxParser) readBody(d *xml.Decoder) error {
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "body" {
			blocks, err := p.readBlocks(d, "body")
			p.doc.Blocks = blocks
			return err
		}
	}
}

// readBlocks reads paragraphs up to the end of element end (body, a
// footnote). Paragraphs in tables are read in order, as plain paragraphs.
func (p *docxParser) readBlocks(d *xml.Decoder, end string) ([]Block, error) {
	var blocks []Block
	for {
		tok, err := d.Token()
		if err != nil {
			return blocks, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				bs, err := p.readParagraph(d)
				if err != nil {
					return blocks, err
				}
				blocks = append(blocks, bs...)
			case "tbl":
				p.tables++
			case "sectPr", "Fallback":
				if err := d.Skip(); err != nil {
					return blocks, err
				}
			case "del", "moveFrom":
				p.deletions++
				if err := d.Skip(); err != nil {
					return blocks, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == end {
				return blocks, nil
			}
		}
	}
}

type runProps struct{ bold, italic, strike bool }

// readParagraph reads one <w:p>. It returns no block for an empty
// paragraph, and a PageBreak for one holding only a page break.
func (p *docxParser) readParagraph(d *xml.Decoder) ([]Block, error) {
	var (
		bl                   Block
		styleID              string
		outline              = -1
		list, inPPr, pageBrk bool
		rp                   runProps
		skip                 = d.Skip
		add                  = func(r Run) { bl.Runs = append(bl.Runs, r) }
		withProps            = func(r Run) Run { r.Bold, r.Italic, r.Strike = rp.bold, rp.italic, rp.strike; return r }
	)
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		if et, ok := tok.(xml.EndElement); ok {
			switch et.Name.Local {
			case "pPr":
				inPPr = false
			case "p":
				return p.finishParagraph(bl, styleID, outline, list, pageBrk), nil
			}
			continue
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "pPr":
			inPPr = true
		case "pStyle":
			if inPPr {
				styleID = attr(se, "val")
			}
		case "outlineLvl":
			if inPPr {
				outline, _ = strconv.Atoi(attr(se, "val"))
			}
		case "numPr":
			if inPPr {
				list = true
			}
		case "jc":
			if inPPr {
				bl.Align = attr(se, "val") // as written; finishParagraph tidies it
			}
		case "r":
			rp = p.styleRunProps(styleID)
		case "rPr":
			if inPPr {
				err = skip() // formatting of the paragraph mark
			} else {
				rp, err = p.readRunProps(d, rp)
			}
		case "t":
			var s string
			if s, err = charData(d); s != "" {
				add(withProps(Run{Text: s}))
			}
		case "tab":
			add(withProps(Run{Text: " "}))
		case "noBreakHyphen":
			add(withProps(Run{Text: "-"}))
		case "br":
			if attr(se, "type") == "page" {
				pageBrk = true
			} else {
				add(Run{LineBreak: true})
			}
		case "cr":
			add(Run{LineBreak: true})
		case "drawing", "pict":
			var key string
			if key, err = p.readImage(d); key != "" {
				add(Run{Image: key})
			}
		case "footnoteReference":
			add(Run{Footnote: "f" + attr(se, "id")})
		case "endnoteReference":
			add(Run{Footnote: "e" + attr(se, "id")})
		case "commentReference":
			p.comments++
		case "txbxContent":
			p.textBoxes++
			err = skip()
		case "del", "moveFrom":
			p.deletions++
			err = skip()
		case "Fallback", "instrText", "delText", "sectPr":
			err = skip()
		}
		if err != nil {
			return nil, err
		}
	}
}

var headingName = regexp.MustCompile(`(?i)^heading\s*(\d)$`)

func (p *docxParser) finishParagraph(bl Block, styleID string, outline int, list, pageBrk bool) []Block {
	st := p.styles[styleID]
	bl.Style = styleID
	if st != nil && st.name != "" {
		bl.Style = st.name
	}
	if outline < 0 {
		outline = p.styleOutline(styleID)
	}
	if outline < 0 {
		if m := headingName.FindStringSubmatch(bl.Style); m != nil {
			n, _ := strconv.Atoi(m[1])
			outline = n - 1
		}
	}
	empty := strings.TrimSpace(bl.PlainText()) == ""
	for _, r := range bl.Runs {
		if r.Image != "" || r.Footnote != "" {
			empty = false
		}
	}
	switch {
	case empty && pageBrk:
		return []Block{{Kind: PageBreak}}
	case empty:
		return nil
	case outline >= 0 && outline <= 8:
		bl.Kind, bl.Level = Heading, outline+1
	default:
		bl.Quote = strings.Contains(strings.ToLower(bl.Style), "quote")
		bl.List = list
		if bl.Align == "" {
			bl.Align = p.styleAlign(styleID)
		}
		bl.Align = normAlign(bl.Align)
	}
	if bl.Kind == Heading {
		bl.Align = ""
	}
	return []Block{bl}
}

// styleAlign finds a style's alignment (w:jc), following basedOn.
func (p *docxParser) styleAlign(id string) string {
	for i := 0; i < 20 && id != ""; i++ {
		st := p.styles[id]
		if st == nil {
			break
		}
		if st.align != "" {
			return st.align
		}
		id = st.basedOn
	}
	return ""
}

// styleOutline finds a style's outline level, following basedOn.
func (p *docxParser) styleOutline(id string) int {
	for i := 0; i < 20 && id != ""; i++ {
		st := p.styles[id]
		if st == nil {
			break
		}
		if st.outline >= 0 {
			return st.outline
		}
		id = st.basedOn
	}
	return -1
}

// styleRunProps gives the bold and italic a style sets (following basedOn).
func (p *docxParser) styleRunProps(id string) runProps {
	var rp runProps
	var bold, italic *bool
	for i := 0; i < 20 && id != ""; i++ {
		st := p.styles[id]
		if st == nil {
			break
		}
		if bold == nil {
			bold = st.bold
		}
		if italic == nil {
			italic = st.italic
		}
		id = st.basedOn
	}
	if bold != nil {
		rp.bold = *bold
	}
	if italic != nil {
		rp.italic = *italic
	}
	return rp
}

// readRunProps reads <w:rPr>: a character style first, then direct
// formatting on top.
func (p *docxParser) readRunProps(d *xml.Decoder, rp runProps) (runProps, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return rp, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rStyle":
				cs := p.styleRunProps(attr(t, "val"))
				rp.bold = rp.bold || cs.bold
				rp.italic = rp.italic || cs.italic
			case "b":
				rp.bold = onOff(t)
			case "i":
				rp.italic = onOff(t)
			case "strike", "dstrike":
				rp.strike = onOff(t)
			}
			if err := d.Skip(); err != nil {
				return rp, err
			}
		case xml.EndElement:
			if t.Name.Local == "rPr" {
				return rp, nil
			}
		}
	}
}

// readImage reads a <w:drawing> or <w:pict> and returns the key of the
// picture in it ("" if none could be used).
func (p *docxParser) readImage(d *xml.Decoder) (string, error) {
	rel := ""
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "blip":
				if v := attr(t, "embed"); v != "" && rel == "" {
					rel = v
				}
			case "imagedata":
				if v := attr(t, "id"); v != "" && rel == "" {
					rel = v
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if rel == "" {
		return "", nil
	}
	if _, ok := p.doc.Images[rel]; ok {
		return rel, nil
	}
	target := p.rels[rel]
	if target == "" {
		return "", nil
	}
	name := strings.TrimPrefix(target, "/")
	if !strings.HasPrefix(target, "/") {
		name = path.Clean("word/" + target)
	}
	mime := imageMime(name)
	if mime == "" {
		p.vectorImages++
		return "", nil
	}
	f := p.files[name]
	if f == nil {
		return "", nil
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	p.doc.Images[rel] = Image{Name: path.Base(name), Mime: mime, Data: data}
	return rel, nil
}

// imageMime gives the type of an image file, "" for ones a book can't show
// (EMF and WMF are Windows drawing formats).
func imageMime(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	}
	return ""
}

// notes says what was left out.
func (p *docxParser) notes() {
	add := func(n int, one, many string) {
		if n == 1 {
			p.doc.Notes = append(p.doc.Notes, one)
		} else if n > 1 {
			p.doc.Notes = append(p.doc.Notes, fmt.Sprintf(many, n))
		}
	}
	add(p.comments, "1 comment was left out.", "%d comments were left out.")
	add(p.textBoxes, "1 text box was left out.", "%d text boxes were left out.")
	add(p.tables, "1 table was turned into plain paragraphs.", "%d tables were turned into plain paragraphs.")
	add(p.deletions, "Tracked changes were accepted: 1 deletion was applied.", "Tracked changes were accepted: %d deletions were applied.")
	add(p.vectorImages, "1 picture in a Windows drawing format (EMF/WMF) was left out.", "%d pictures in a Windows drawing format (EMF/WMF) were left out.")
}
