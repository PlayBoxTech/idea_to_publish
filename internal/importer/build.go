package importer

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ideatopress/internal/store"
)

// Result is a book ready to be created from an imported file.
type Result struct {
	Title  string
	Author string
	Nodes  []*store.NewNode
	Images []store.Image
	Summary
	IndexFiles []string // see Document
	Index      string
}

// Summary says what an import will make, for the author to check first.
type Summary struct {
	Parts    int      `json:"parts"`
	Chapters int      `json:"chapters"`
	Scenes   int      `json:"scenes"`
	Words    int      `json:"words"`
	Images   int      `json:"images"`
	Notes    []string `json:"notes"` // what was left out or changed
}

var (
	// Headings by their text, for files that don't use heading styles.
	partText    = regexp.MustCompile(`(?i)^(part|book)\s+\S+`)
	chapterText = regexp.MustCompile(`(?i)^(chapter\b|prologue\b|epilogue\b|interlude\b)`)
	// A paragraph of only these characters (and spaces) is a scene break:
	// ***, * * *, #, ~~~, • • •, ⁂ and the like.
	sceneBreakText = regexp.MustCompile(`^[\s*#~•·⁂◆◇❖§\-–—=+_.]+$`)
)

// Heading roles.
const (
	roleNone = iota
	rolePart
	roleChapter
	roleScene       // a heading below chapter level starts a titled scene
	roleTitle       // the book's title, not part of the text
	roleLoneChapter // a chapter outside the part before it (only readers say so)
)

// Build turns a document into parts, chapters and scenes:
//   - Headings become parts and chapters. With one heading level, they are
//     chapters. With more, the top level is parts if its headings read like
//     parts ("Part One", "Book II"), else chapters; levels below chapters
//     start titled scenes. A single top heading before everything else,
//     with lower headings after it, is the book's title.
//   - Files with no heading styles: short paragraphs reading "Chapter …",
//     "Prologue", "Epilogue", "Part …" are taken as headings.
//   - Scene breaks (***, #, a paragraph styled as a scene break) split a
//     chapter into scenes. A chapter with no break is one scene.
//   - Text before the first chapter goes in a chapter of its own.
func Build(doc *Document) *Result {
	blocks := findTextHeadings(doc.Blocks)
	roles := headingRoles(blocks)

	res := &Result{Title: strings.TrimSpace(doc.Title), Author: strings.TrimSpace(doc.Author),
		IndexFiles: doc.IndexFiles, Index: doc.Index}
	b := &builder{doc: doc, res: res, imageNames: map[string]string{}, usedNames: map[string]bool{}}

	seenHeading := false // a heading other than the title
	titlePage := false   // a title has been seen, and no heading since
	var leftOut []string // title-page lines not imported
	for i, bl := range blocks {
		style := strings.ToLower(bl.Style)
		switch {
		case bl.Kind == Heading && roles[i] == roleTitle:
			titlePage = true
			// The title as printed wins over the file's properties, which
			// often hold a project or file name (novelWriter: "Hansel-Gretel").
			if t := strings.TrimSpace(bl.PlainText()); t != "" {
				res.Title = t
			}
		case bl.Kind == Heading:
			seenHeading = true
			text := strings.TrimSpace(bl.PlainText())
			switch roles[i] {
			case rolePart:
				b.startPart(text)
			case roleLoneChapter:
				b.endChapter()
				b.part = nil
				b.startChapter(text)
			case roleChapter:
				b.startChapter(text)
			default:
				b.startScene(text)
			}
		case !seenHeading && (style == "title" || style == "subtitle"):
			// A title page: use the title, leave the rest out.
			titlePage = true
			if style == "title" && res.Title == "" {
				res.Title = strings.TrimSpace(bl.PlainText())
			}
		case titlePage && !seenHeading && isTitlePageLine(bl):
			// Under the title: a byline, a word count… The byline gives the
			// author's full name when the file's own is missing or shorter.
			text := strings.TrimSpace(bl.PlainText())
			if name, ok := byline(text); ok && (res.Author == "" || strings.Contains(name, res.Author)) {
				res.Author = name
			}
			leftOut = append(leftOut, "“"+text+"”")
		case bl.Kind == SceneBreak || isSceneBreak(bl):
			b.endScene()
		case bl.Kind == PageBreak:
			// Nothing: pages are for the exports to decide.
		default:
			b.paragraph(bl)
		}
	}
	b.finish()

	if len(leftOut) > 0 {
		res.Notes = append(res.Notes, "Title page lines not imported: "+strings.Join(leftOut, ", "))
	}
	res.Notes = append(res.Notes, doc.Notes...)
	res.Images = b.images
	res.Summary.Images = len(b.images)
	countAll(res.Nodes, &res.Summary)
	return res
}

// isTitlePageLine: a short paragraph under the title, before the first
// heading (a byline, "Word Count: 2,308"). Longer ones are the book's text.
func isTitlePageLine(bl Block) bool {
	if bl.Kind != Paragraph {
		return false
	}
	n := len(strings.Fields(bl.PlainText()))
	return n > 0 && n <= 8
}

var bylineText = regexp.MustCompile(`(?i)^by\s+(.+)$`)

// byline returns the name in "By Corbin Aidan Moody".
func byline(text string) (string, bool) {
	m := bylineText.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

func isSceneBreak(bl Block) bool {
	st := strings.ToLower(bl.Style)
	if strings.Contains(st, "scene break") || strings.Contains(st, "separator") {
		return true
	}
	for _, r := range bl.Runs {
		if r.Image != "" || r.Footnote != "" {
			return false
		}
	}
	t := strings.TrimSpace(bl.PlainText())
	return t != "" && len([]rune(t)) <= 20 && sceneBreakText.MatchString(t) &&
		strings.Trim(t, ".-–—_ ") != "" // a lone dash or dots is text, not a break
}

// findTextHeadings is for files with no heading styles: it turns short
// paragraphs like "Chapter One" or "Part Two" into headings.
func findTextHeadings(blocks []Block) []Block {
	for _, bl := range blocks {
		if bl.Kind == Heading {
			return blocks
		}
	}
	out := make([]Block, len(blocks))
	copy(out, blocks)
	for i, bl := range out {
		if bl.Kind != Paragraph {
			continue
		}
		t := strings.TrimSpace(bl.PlainText())
		if t == "" || len([]rune(t)) > 80 || len(strings.Fields(t)) > 10 {
			continue
		}
		switch {
		case partText.MatchString(t):
			out[i].Kind, out[i].Level = Heading, 1
		case chapterText.MatchString(t):
			out[i].Kind, out[i].Level = Heading, 2
		}
	}
	return out
}

// headingRoles decides what each heading is (see Build).
func headingRoles(blocks []Block) map[int]int {
	roles := map[int]int{}
	// The reader knows (files and folders of a vault): nothing to work out.
	for i, bl := range blocks {
		if bl.Kind == Heading && bl.Role != roleNone {
			roles[i] = bl.Role
		}
	}
	if len(roles) > 0 {
		return roles
	}
	// A heading in the Title style before everything else is the book's
	// title, whatever its level (novelWriter's DOCX export writes the title
	// at the chapters' level).
	if first := firstText(blocks); first >= 0 && blocks[first].Kind == Heading &&
		strings.EqualFold(blocks[first].Style, "title") {
		roles[first] = roleTitle
	}
	byLevel := map[int][]int{} // level -> block indexes
	for i, bl := range blocks {
		if bl.Kind == Heading && roles[i] != roleTitle {
			byLevel[bl.Level] = append(byLevel[bl.Level], i)
		}
	}
	if len(byLevel) == 0 {
		return roles
	}
	var levels []int
	for l := range byLevel {
		levels = append(levels, l)
	}
	sort.Ints(levels)

	// A lone top heading before everything else is the book's title.
	if len(roles) == 0 && len(levels) >= 2 && len(byLevel[levels[0]]) == 1 && byLevel[levels[0]][0] == firstText(blocks) {
		roles[byLevel[levels[0]][0]] = roleTitle
		levels = levels[1:]
	}

	partLevel, chapterLevel := 0, levels[0]
	if len(levels) >= 2 {
		allParts := true
		for _, i := range byLevel[levels[0]] {
			if !partText.MatchString(strings.TrimSpace(blocks[i].PlainText())) {
				allParts = false
				break
			}
		}
		if allParts {
			partLevel, chapterLevel = levels[0], levels[1]
		}
	}
	for l, idx := range byLevel {
		for _, i := range idx {
			if roles[i] == roleTitle {
				continue
			}
			switch {
			case partLevel != 0 && l == partLevel:
				roles[i] = rolePart
			case l == chapterLevel:
				roles[i] = roleChapter
			case l > chapterLevel:
				roles[i] = roleScene
			default: // above the chapter level but not parts: chapters too
				roles[i] = roleChapter
			}
		}
	}
	return roles
}

// firstText is the index of the first block with any text, or -1.
func firstText(blocks []Block) int {
	for i, bl := range blocks {
		if strings.TrimSpace(bl.PlainText()) != "" {
			return i
		}
	}
	return -1
}

// builder collects the tree while Build walks the blocks.
type builder struct {
	doc  *Document
	res  *Result
	part *store.NewNode
	chap *store.NewNode

	scene      *store.NewNode // nil until text arrives
	paras      []string
	aligns     []string // each paragraph's Align
	notes      []string // footnote definitions for the open scene
	sceneTitle string   // title for the next scene (from a heading)

	images     []store.Image
	imageNames map[string]string // image key -> name in the book
	usedNames  map[string]bool
}

func (b *builder) startPart(title string) {
	b.endChapter()
	b.part = &store.NewNode{Kind: store.KindPart, Title: title}
	b.res.Nodes = append(b.res.Nodes, b.part)
}

func (b *builder) startChapter(title string) {
	b.endChapter()
	b.chap = &store.NewNode{Kind: store.KindChapter, Title: title}
	if b.part != nil {
		b.part.Children = append(b.part.Children, b.chap)
	} else {
		b.res.Nodes = append(b.res.Nodes, b.chap)
	}
}

// startScene starts a scene with a title of its own (from a low heading).
func (b *builder) startScene(title string) {
	b.endScene()
	b.sceneTitle = title
}

func (b *builder) paragraph(bl Block) {
	md := b.markdown(bl)
	if strings.TrimSpace(md) == "" {
		return
	}
	if b.chap == nil {
		b.startChapter("Before the first chapter")
	}
	if b.scene == nil {
		b.scene = &store.NewNode{Kind: store.KindScene, Title: b.sceneTitle}
		b.sceneTitle = ""
	}
	b.paras = append(b.paras, md)
	b.aligns = append(b.aligns, bl.Align)
}

// endScene closes the open scene, if it has any text.
func (b *builder) endScene() {
	if b.scene == nil {
		if b.sceneTitle != "" && b.chap != nil {
			// A titled scene with no text still keeps its place.
			b.chap.Children = append(b.chap.Children, &store.NewNode{Kind: store.KindScene, Title: b.sceneTitle})
			b.sceneTitle = ""
		}
		return
	}
	body := joinAligned(b.paras, b.aligns)
	if len(b.notes) > 0 {
		body += "\n\n" + strings.Join(b.notes, "\n")
	}
	b.scene.Body = body + "\n"
	if b.scene.Title == "" {
		b.scene.Title = fmt.Sprintf("Scene %d", len(b.chap.Children)+1)
	}
	b.chap.Children = append(b.chap.Children, b.scene)
	b.scene, b.paras, b.aligns, b.notes = nil, nil, nil, nil
}

// joinAligned joins a scene's paragraphs, a blank line between, putting
// neighbouring centred or right-aligned ones in one fenced block
// ("::: center" … ":::", Pandoc's syntax, which the editor shows aligned).
func joinAligned(paras, aligns []string) string {
	var out []string
	for i := 0; i < len(paras); {
		a := aligns[i]
		j := i + 1
		for j < len(paras) && aligns[j] == a {
			j++
		}
		group := strings.Join(paras[i:j], "\n\n")
		if a != "" {
			group = "::: " + a + "\n" + group + "\n:::"
		}
		out = append(out, group)
		i = j
	}
	return strings.Join(out, "\n\n")
}

func (b *builder) endChapter() {
	b.endScene()
	if b.chap != nil && len(b.chap.Children) == 0 {
		b.chap.Children = append(b.chap.Children, &store.NewNode{Kind: store.KindScene, Title: "Scene 1"})
	}
	b.chap = nil
}

func (b *builder) finish() {
	b.endChapter()
}

// imageName gives an image its name in the book (unique) and stores it once.
func (b *builder) imageName(key string) string {
	if n, ok := b.imageNames[key]; ok {
		return n
	}
	im, ok := b.doc.Images[key]
	if !ok {
		return ""
	}
	name := im.Name
	if name == "" {
		name = "image"
	}
	base, ext := name, ""
	if i := strings.LastIndex(name, "."); i > 0 {
		base, ext = name[:i], name[i:]
	}
	for n := 2; b.usedNames[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s-%d%s", base, n, ext)
	}
	b.usedNames[strings.ToLower(name)] = true
	b.imageNames[key] = name
	b.images = append(b.images, store.Image{Name: name, Mime: im.Mime, Data: im.Data})
	return name
}

func countAll(nodes []*store.NewNode, s *Summary) {
	for _, n := range nodes {
		switch n.Kind {
		case store.KindPart:
			s.Parts++
		case store.KindChapter:
			s.Chapters++
		case store.KindScene:
			s.Scenes++
			s.Words += store.CountWords(n.Body)
		}
		countAll(n.Children, s)
	}
}
