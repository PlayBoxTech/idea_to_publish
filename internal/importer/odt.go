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

// An .odt file (OpenDocument Text: LibreOffice, OpenOffice, also saved by
// Word and Google Docs) is a zip of XML files:
//   content.xml  the text, plus the "automatic" styles made for direct
//                formatting (P1, T1, …)
//   styles.xml   the named paragraph and character styles
//   meta.xml     title and author
//   Pictures/    the images
// Unlike Word, headings say their level (<text:h text:outline-level="2">)
// and footnotes sit in the text where they are referred to.

// ReadODT reads an OpenDocument text file.
func ReadODT(filename string) (*Document, error) {
	zr, err := zip.OpenReader(filename)
	if err != nil {
		return nil, errors.New("it is not an OpenDocument text file (.odt), or it is damaged")
	}
	defer zr.Close()
	p := &odtParser{
		files:  map[string]*zip.File{},
		styles: map[string]*odtStyle{},
		doc:    &Document{Footnotes: map[string][]Block{}, Images: map[string]Image{}},
	}
	for _, f := range zr.File {
		p.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	if mt, err := p.readSmall("mimetype"); err == nil && mt != "" && !strings.Contains(mt, "opendocument.text") {
		return nil, errors.New("it is an OpenDocument file, but not a text document")
	}
	if p.files["content.xml"] == nil {
		return nil, errors.New("it has no content.xml, so it is not an OpenDocument text file")
	}
	steps := []struct {
		name string
		read func(d *xml.Decoder) error
	}{
		{"meta.xml", p.readMeta},
		{"styles.xml", p.readStylesAndText},
		{"content.xml", p.readStylesAndText},
	}
	for _, s := range steps {
		if err := p.parse(s.name, s.read); err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
	}
	p.notes()
	return p.doc, nil
}

type odtStyle struct {
	name      string // shown name, e.g. "Heading 1"
	parent    string // key of the parent style
	auto      bool   // made for direct formatting, not chosen by the author
	outline   int    // default outline level, 0 = none
	pageBreak bool   // starts a new page
	align     string // fo:text-align as written, "" = not set
	bold      *bool
	italic    *bool
	strike    *bool
}

type odtParser struct {
	files  map[string]*zip.File
	styles map[string]*odtStyle // by family + "/" + name
	doc    *Document
	notesN int // footnotes without an id get one

	// Counted to tell the author what was left out.
	comments, textBoxes, tables, deletions, vectorImages, objects, indexes int
}

func (p *odtParser) parse(name string, read func(d *xml.Decoder) error) error {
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

func (p *odtParser) readSmall(name string) (string, error) {
	f := p.files[name]
	if f == nil {
		return "", nil
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 200))
	return strings.TrimSpace(string(b)), err
}

func (p *odtParser) readMeta(d *xml.Decoder) error {
	var creator, initial string
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "title", "creator", "initial-creator":
			s, err := charData(d)
			if err != nil {
				return err
			}
			s = strings.TrimSpace(s)
			switch se.Name.Local {
			case "title":
				p.doc.Title = s
			case "creator":
				creator = s
			default:
				initial = s
			}
		}
	}
	// dc:creator is whoever saved it last; the first author is likelier
	// to be the writer.
	p.doc.Author = initial
	if p.doc.Author == "" {
		p.doc.Author = creator
	}
	return nil
}

// readStylesAndText reads styles.xml or content.xml: the styles, and in
// content.xml the text after them.
func (p *odtParser) readStylesAndText(d *xml.Decoder) error {
	inAuto := false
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
			case "automatic-styles":
				inAuto = true
			case "style":
				if err := p.readStyle(d, t, inAuto); err != nil {
					return err
				}
			case "text":
				if t.Name.Space != "" && strings.Contains(t.Name.Space, "office") {
					blocks, err := p.readBlocks(d, "text", 0)
					p.doc.Blocks = append(p.doc.Blocks, blocks...)
					if err != nil {
						return err
					}
				}
			case "master-styles", "font-face-decls", "scripts", "settings":
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "automatic-styles" {
				inAuto = false
			}
		}
	}
}

var escapedChar = regexp.MustCompile(`_([0-9A-Fa-f]{2})_`)

// styleName turns a style's internal name ("Heading_20_1") into its shown one.
func styleName(s string) string {
	return escapedChar.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[1:3], 16, 8)
		return string(rune(n))
	})
}

func (p *odtParser) readStyle(d *xml.Decoder, se xml.StartElement, auto bool) error {
	family := attr(se, "family")
	st := &odtStyle{name: attr(se, "display-name"), auto: auto}
	if st.name == "" {
		st.name = styleName(attr(se, "name"))
	}
	if par := attr(se, "parent-style-name"); par != "" {
		st.parent = family + "/" + par
	}
	st.outline, _ = strconv.Atoi(attr(se, "default-outline-level"))
	p.styles[family+"/"+attr(se, "name")] = st
	set := func(v bool) *bool { return &v }
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "text-properties":
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "font-weight":
						n, _ := strconv.Atoi(a.Value)
						st.bold = set(a.Value == "bold" || n >= 600)
					case "font-style":
						st.italic = set(a.Value == "italic" || a.Value == "oblique")
					case "text-line-through-style":
						st.strike = set(a.Value != "none")
					}
				}
			case "paragraph-properties":
				st.pageBreak = attr(t, "break-before") == "page"
				if v := attr(t, "text-align"); v != "" {
					st.align = v
				}
			}
			if err := d.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			return nil // </style:style>
		}
	}
}

// shown follows a style's parents to the first one the author chose, and
// returns its name ("" if none).
func (p *odtParser) shown(key string) *odtStyle {
	for i := 0; i < 20 && key != ""; i++ {
		st := p.styles[key]
		if st == nil {
			return nil
		}
		if !st.auto {
			return st
		}
		key = st.parent
	}
	return nil
}

// props puts a style's bold, italic and strike (following its parents)
// on top of rp.
func (p *odtParser) props(key string, rp runProps) runProps {
	var bold, italic, strike *bool
	for i := 0; i < 20 && key != ""; i++ {
		st := p.styles[key]
		if st == nil {
			break
		}
		if bold == nil {
			bold = st.bold
		}
		if italic == nil {
			italic = st.italic
		}
		if strike == nil {
			strike = st.strike
		}
		key = st.parent
	}
	if bold != nil {
		rp.bold = *bold
	}
	if italic != nil {
		rp.italic = *italic
	}
	if strike != nil {
		rp.strike = *strike
	}
	return rp
}

// outline is a paragraph style's outline level, following its parents.
func (p *odtParser) outline(key string) int {
	for i := 0; i < 20 && key != ""; i++ {
		st := p.styles[key]
		if st == nil {
			break
		}
		if st.outline > 0 {
			return st.outline
		}
		key = st.parent
	}
	return 0
}

// readBlocks reads paragraphs and headings up to the end of element end
// (office:text, a note body). Lists, sections and tables are read through
// in order; inList says how deep in lists we are.
func (p *odtParser) readBlocks(d *xml.Decoder, end string, inList int) ([]Block, error) {
	var blocks []Block
	for {
		tok, err := d.Token()
		if err != nil {
			return blocks, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				bs, err := p.readParagraph(d, t, inList > 0)
				if err != nil {
					return blocks, err
				}
				blocks = append(blocks, bs...)
			case "list":
				inList++
			case "table":
				p.tables++
			case "frame":
				// A picture anchored to the page, outside any paragraph.
				key, err := p.readFrame(d, t)
				if err != nil {
					return blocks, err
				}
				if key != "" {
					blocks = append(blocks, Block{Runs: []Run{{Image: key}}})
				}
			case "tracked-changes":
				if err := p.readTrackedChanges(d); err != nil {
					return blocks, err
				}
			case "table-of-content", "illustration-index", "table-index", "object-index",
				"user-index", "alphabetical-index", "bibliography":
				p.indexes++
				if err := d.Skip(); err != nil {
					return blocks, err
				}
			case "sequence-decls", "variable-decls", "user-field-decls", "forms",
				"annotation", "custom-shape", "g", "rect", "line", "ellipse":
				if t.Name.Local == "annotation" {
					p.comments++
				}
				if err := d.Skip(); err != nil {
					return blocks, err
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case end:
				return blocks, nil
			case "list":
				inList--
			}
		}
	}
}

// readTrackedChanges skips the record of tracked changes (deleted text is
// kept there, inserted text is already in place), counting the deletions.
func (p *odtParser) readTrackedChanges(d *xml.Decoder) error {
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "deletion" {
				p.deletions++
			}
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

// readParagraph reads one <text:p> or <text:h>.
func (p *odtParser) readParagraph(d *xml.Decoder, se xml.StartElement, inList bool) ([]Block, error) {
	var bl Block
	key := "paragraph/" + attr(se, "style-name")
	stack := []runProps{p.props(key, runProps{})}
	spans := 0        // open <text:span>s, each with its props on the stack
	depth := 0        // other elements open inside the paragraph
	lastSpace := true // drop white space at the start
	add := func(r Run) { bl.Runs = append(bl.Runs, r) }
	text := func(s string) {
		top := stack[len(stack)-1]
		add(Run{Text: s, Bold: top.bold, Italic: top.italic, Strike: top.strike})
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.CharData:
			// ODF collapses white space as HTML does; <text:s/> is a kept space.
			var sb strings.Builder
			for _, c := range string(t) {
				if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
					if !lastSpace {
						sb.WriteByte(' ')
					}
					lastSpace = true
				} else {
					sb.WriteRune(c)
					lastSpace = false
				}
			}
			if sb.Len() > 0 {
				text(sb.String())
			}
		case xml.StartElement:
			skip := true
			switch t.Name.Local {
			case "span":
				stack = append(stack, p.props("text/"+attr(t, "style-name"), stack[len(stack)-1]))
				spans++
				depth++
				skip = false
			case "s":
				n, _ := strconv.Atoi(attr(t, "c"))
				text(strings.Repeat(" ", max(n, 1)))
				lastSpace = true
			case "tab":
				text(" ")
				lastSpace = true
			case "line-break":
				add(Run{LineBreak: true})
				lastSpace = true
			case "note":
				id, err := p.readNote(d, t)
				if err != nil {
					return nil, err
				}
				if id != "" {
					add(Run{Footnote: id})
				}
				skip = false // readNote read up to </text:note>
			case "frame":
				k, err := p.readFrame(d, t)
				if err != nil {
					return nil, err
				}
				if k != "" {
					add(Run{Image: k})
				}
				skip = false
			case "annotation":
				p.comments++
			case "custom-shape", "g", "rect", "line", "ellipse":
			default:
				// Links, bookmarks, fields and the like: read their text.
				depth++
				skip = false
			}
			if skip {
				if err := d.Skip(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if depth == 0 {
				return p.finishParagraph(bl, se.Name.Local == "h", attr(se, "outline-level"), key, inList), nil
			}
			depth--
			if t.Name.Local == "span" && spans > 0 {
				spans--
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func (p *odtParser) finishParagraph(bl Block, isHeading bool, level, key string, inList bool) []Block {
	if st := p.shown(key); st != nil {
		bl.Style = st.name
	}
	lvl, _ := strconv.Atoi(level)
	if lvl == 0 {
		lvl = p.outline(key)
	}
	if lvl == 0 {
		if m := headingName.FindStringSubmatch(bl.Style); m != nil {
			lvl, _ = strconv.Atoi(m[1])
		}
	}
	if isHeading && lvl == 0 {
		lvl = 1
	}
	empty := strings.TrimSpace(bl.PlainText()) == ""
	for _, r := range bl.Runs {
		if r.Image != "" || r.Footnote != "" {
			empty = false
		}
	}
	pageBreak, align := false, ""
	for k, i := key, 0; i < 20 && k != ""; i++ {
		st := p.styles[k]
		if st == nil {
			break
		}
		if st.pageBreak {
			pageBreak = true
		}
		if align == "" {
			align = st.align
		}
		k = st.parent
	}
	switch {
	case empty && pageBreak:
		return []Block{{Kind: PageBreak}}
	case empty:
		return nil
	case lvl >= 1 && lvl <= 9:
		bl.Kind, bl.Level = Heading, lvl
	default:
		bl.Quote = strings.Contains(strings.ToLower(bl.Style), "quot")
		bl.List = inList
		bl.Align = normAlign(align)
	}
	return []Block{bl}
}

// readNote reads a <text:note> (footnote or endnote) and returns its key.
func (p *odtParser) readNote(d *xml.Decoder, se xml.StartElement) (string, error) {
	p.notesN++
	id := attr(se, "id")
	if id == "" {
		id = strconv.Itoa(p.notesN)
	}
	id = "n" + id
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "note-body":
				blocks, err := p.readBlocks(d, "note-body", 0)
				if err != nil {
					return "", err
				}
				p.doc.Footnotes[id] = blocks
			default: // note-citation: the number, made again on export
				if err := d.Skip(); err != nil {
					return "", err
				}
			}
		case xml.EndElement:
			return id, nil // </text:note>
		}
	}
}

// readFrame reads a <draw:frame> and returns the key of the picture in it
// ("" if none could be used). A frame may hold the same picture more than
// once in different formats; the first one a book can show is used.
func (p *odtParser) readFrame(d *xml.Decoder, se xml.StartElement) (string, error) {
	var hrefs []string
	textBox, object := false, false
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "image":
				if h := attr(t, "href"); h != "" {
					hrefs = append(hrefs, strings.TrimPrefix(h, "./"))
				}
			case "text-box":
				textBox = true
				if err := d.Skip(); err != nil {
					return "", err
				}
				continue
			case "object", "object-ole":
				object = true
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	for _, h := range hrefs {
		if _, ok := p.doc.Images[h]; ok {
			return h, nil
		}
		mime := imageMime(h)
		f := p.files[h]
		if mime == "" || f == nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", err
		}
		p.doc.Images[h] = Image{Name: frameImageName(attr(se, "name"), h), Mime: mime, Data: data}
		return h, nil
	}
	switch {
	case textBox:
		p.textBoxes++
	case object:
		p.objects++
	case len(hrefs) > 0:
		p.vectorImages++
	}
	return "", nil
}

func (p *odtParser) notes() {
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
	add(p.vectorImages, "1 picture in a format a book can't show was left out.", "%d pictures in a format a book can't show were left out.")
	add(p.objects, "1 embedded object (a chart, formula or the like) was left out.", "%d embedded objects (charts, formulas and the like) were left out.")
	add(p.indexes, "1 table of contents or index was left out (exports make their own).", "%d tables of contents or indexes were left out (exports make their own).")
}

var notInName = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

// frameImageName names a picture after its frame ("Image1" -> Image1.png)
// rather than its file in the zip, which LibreOffice names with a long
// hash. The builder makes names unique.
func frameImageName(frame, file string) string {
	base := strings.Trim(notInName.ReplaceAllString(frame, "-"), "-.")
	if base == "" {
		return path.Base(file)
	}
	return base + strings.ToLower(path.Ext(file))
}
