package importer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// A folder of Markdown files, such as an Obsidian vault or a folder in one:
//   - Each file is a chapter named after the file, or after the heading it
//     starts with. Lower headings start titled scenes. A file with several
//     top headings has a chapter for each.
//   - Each folder inside is a part, or a chapter if its name reads like one
//     ("Chapter 3"); a chapter folder's files are its scenes. So are the
//     folders inside a part.
//   - Everything is in order of file name, with numbers in counting order.
//     Numbers put in front only for that ("01 The Storm") are taken off.
//   - Folders that usually hold notes (Characters, Templates…) are left out,
//     and hidden ones (.obsidian, .trash).

// maxFiles stops a wrong folder (a whole disk) from being read.
const maxFiles = 5000

var errTooMany = fmt.Errorf("this folder holds more than %d files; choose the folder with the book's text", maxFiles)

// notStory names folders that hold notes about a book, not its text.
var notStory = map[string]bool{
	"attachments": true, "assets": true, "images": true, "media": true, "templates": true,
	"characters": true, "people": true, "places": true, "locations": true, "settings": true,
	"research": true, "notes": true, "world": true, "worldbuilding": true, "world building": true,
	"story bible": true, "archive": true, "daily notes": true,
}

// mdDir is a folder's Markdown files and folders, in order.
type mdDir struct {
	name    string
	path    string
	entries []mdEntry
}

type mdEntry struct {
	title string // the name without its ordering number
	file  string // a file's path, or
	dir   *mdDir // a folder
}

// ReadMarkdownFolder reads the Markdown files in a folder as one book, in the
// order of its index if it has one (see mdindex.go).
func ReadMarkdownFolder(root string) (*Document, error) { return ReadFolderBy(root, "") }

// ReadFolderBy reads a folder in the order index says: a file in it that
// links to the others, ByName for the file names' order, or "" to use the
// file that looks like an index, if there is one.
func ReadFolderBy(root, index string) (*Document, error) {
	count := 0
	var skipped []string
	top, err := listDir(root, &count, &skipped)
	if err != nil {
		return nil, err
	}
	if len(top.entries) == 0 {
		return nil, errors.New("there are no Markdown (.md) files in this folder")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	doc := newDocument()
	doc.Title = filepath.Base(abs)
	f := &folderReader{doc: doc, md: &mdReader{doc: doc, find: pictureFinder(filepath.Join(root, "x.md"))}}
	files := flatten(top, "", "", rolePart)
	find := linkFinder(root, files)
	candidates, best := findIndexes(files, find)
	main := ""
	if best >= 0 {
		main = files[best].entry.file
	}
	top.dropNumbers(false, main)
	files = flatten(top, "", "", rolePart) // the same files, with their final names
	name := func(i int) string {
		rel, err := filepath.Rel(root, files[i].entry.file)
		if err != nil {
			return files[i].entry.file
		}
		return filepath.ToSlash(rel)
	}
	for _, i := range candidates {
		doc.IndexFiles = append(doc.IndexFiles, name(i))
		if index == name(i) {
			best = i
		}
	}
	if index == ByName {
		best = -1
	}
	if best >= 0 {
		doc.Index = name(best)
		title, used, err := f.followIndex(files[best], files, find)
		if err != nil {
			return nil, err
		}
		if title != "" {
			doc.Title = title
		}
		doc.Notes = append(doc.Notes, "The order is from "+doc.Index+", which is not imported itself.")
		var unlinked []string
		for i := range files {
			if i != best && !used[i] {
				unlinked = append(unlinked, name(i))
			}
		}
		if len(unlinked) > 0 {
			doc.Notes = append(doc.Notes, "Files left out, as "+doc.Index+" doesn't link to them: "+names(unlinked)+".")
		}
	} else {
		for _, e := range top.entries {
			if err := f.entry(e, rolePart); err != nil {
				return nil, err
			}
		}
	}
	doc.Author = f.author
	if len(f.parts) > 0 {
		doc.Notes = append(doc.Notes, "Made into parts: "+names(f.parts)+".")
	}
	if len(skipped) > 0 {
		doc.Notes = append(doc.Notes, "Folders left out, as they look like notes: "+names(skipped)+".")
	}
	f.md.addNotes()
	return doc, nil
}

func isMarkdownFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// listDir lists a folder and the ones in it, leaving out empty ones.
func listDir(dir string, files *int, skipped *[]string) (*mdDir, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { return naturalLess(list[i].Name(), list[j].Name()) })
	d := &mdDir{name: filepath.Base(dir), path: dir}
	for _, e := range list {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		if *files++; *files > maxFiles {
			return nil, errTooMany
		}
		switch {
		case e.IsDir():
			sub, err := listDir(full, files, skipped)
			if err != nil {
				return nil, err
			}
			if len(sub.entries) == 0 {
				continue
			}
			if notStory[strings.ToLower(withoutNumber(name))] {
				*skipped = append(*skipped, name)
				continue
			}
			d.entries = append(d.entries, mdEntry{title: name, dir: sub})
		case e.Type().IsRegular() && isMarkdownFile(name):
			d.entries = append(d.entries, mdEntry{title: strings.TrimSuffix(name, filepath.Ext(name)), file: full})
		}
	}
	return d, nil
}

// dropNumbers takes the ordering numbers off a folder's names, if every name
// has one. A name on its own ("12 Angry Men") keeps its number, unless the
// folder it is in is numbered too. The index needs no number.
func (d *mdDir) dropNumbers(inNumbered bool, index string) {
	numbered := len(d.entries) > 1 || inNumbered
	for _, e := range d.entries {
		if e.file == "" || e.file != index {
			numbered = numbered && withoutNumber(e.title) != e.title
		}
	}
	for i := range d.entries {
		e := &d.entries[i]
		if numbered && (e.file == "" || e.file != index) {
			e.title = withoutNumber(e.title)
		}
		if e.dir != nil {
			e.dir.dropNumbers(numbered, index)
		}
	}
}

var orderNumber = regexp.MustCompile(`^\d+(?:\.\d+)*[\s._)-]+(\S.*)$`)

func withoutNumber(name string) string {
	if m := orderNumber.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return name
}

// naturalLess orders names with numbers in counting order: 2 before 10.
func naturalLess(a, b string) bool {
	x, y := strings.ToLower(a), strings.ToLower(b)
	digits := func(s string) int {
		n := 0
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		return n
	}
	for x != "" && y != "" {
		if n, m := digits(x), digits(y); n > 0 && m > 0 {
			p, q := strings.TrimLeft(x[:n], "0"), strings.TrimLeft(y[:m], "0")
			if len(p) != len(q) {
				return len(p) < len(q)
			}
			if p != q {
				return p < q
			}
			x, y = x[n:], y[m:]
			continue
		}
		if x[0] != y[0] {
			return x[0] < y[0]
		}
		x, y = x[1:], y[1:]
	}
	if x != y {
		return x == ""
	}
	return a < b
}

type folderReader struct {
	doc    *Document
	md     *mdReader
	author string
	parts  []string
	files  int
}

func (f *folderReader) heading(role int, title string) {
	f.doc.Blocks = append(f.doc.Blocks, Block{Kind: Heading, Role: role, Runs: []Run{{Text: title}}})
}

// entry adds a file or folder. folderAs is what a folder here becomes:
// a part at the top, a chapter inside a part, a scene's text below that.
func (f *folderReader) entry(e mdEntry, folderAs int) error {
	if e.dir == nil {
		if folderAs == roleScene {
			return f.file(e, roleScene)
		}
		return f.file(e, chapterRole(folderAs))
	}
	inside := roleScene
	switch {
	case folderAs == rolePart && !chapterText.MatchString(e.title):
		f.heading(rolePart, e.title)
		f.parts = append(f.parts, e.title)
		inside = roleChapter
	case folderAs != roleScene:
		f.heading(chapterRole(folderAs), e.title)
	}
	for _, sub := range e.dir.entries {
		if err := f.entry(sub, inside); err != nil {
			return err
		}
	}
	return nil
}

// chapterRole: a chapter beside the part folders is in none of them, such as
// an epilogue after the last.
func chapterRole(folderAs int) int {
	if folderAs == rolePart {
		return roleLoneChapter
	}
	return roleChapter
}

// file adds one file as a chapter or a scene.
func (f *folderReader) file(e mdEntry, role int) error {
	src, err := readText(e.file)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(e.file), err)
	}
	f.files++
	meta, blocks := f.md.read(src, e.file, fmt.Sprintf("%d:", f.files))
	if f.author == "" {
		f.author = meta.author
	}
	title := e.title
	if meta.title != "" {
		title = meta.title
	}

	top, count := 0, 0 // the highest heading level, and how many there are
	for _, b := range blocks {
		if b.Kind != Heading {
			continue
		}
		if top == 0 || b.Level < top {
			top, count = b.Level, 0
		}
		if b.Level == top {
			count++
		}
	}
	first := 0
	for first < len(blocks) && blocks[first].Note {
		first++
	}
	starts := first < len(blocks) && blocks[first].Kind == Heading && blocks[first].Level == top
	chapters := role != roleScene && count > 1 && starts && top == 1
	switch {
	case chapters: // each top heading is a chapter; none for the file itself
		blocks = notesAfterHeading(blocks)
	case starts && count == 1: // the file's own title
		title = strings.TrimSpace(blocks[first].PlainText())
		blocks = append(append([]Block{}, blocks[:first]...), blocks[first+1:]...)
		f.heading(role, title)
	default:
		f.heading(role, title)
	}
	for _, b := range blocks {
		if b.Kind == Heading {
			b.Role = roleScene
			if chapters && b.Level == top {
				b.Role = role
			}
		}
		f.doc.Blocks = append(f.doc.Blocks, b)
	}
	return nil
}

// pictureFinder looks for the pictures a file shows: first beside the file,
// as the link says, then by name anywhere in its Obsidian vault, or in the
// file's own folder if it isn't in a vault.
func pictureFinder(name string) func(file, target string) string {
	var byName map[string]string // made when first needed
	return func(file, target string) string {
		if filepath.IsAbs(target) || strings.HasPrefix(target, "/") || filepath.VolumeName(target) != "" {
			return ""
		}
		root := vaultOf(name)
		for _, dir := range []string{filepath.Dir(file), root} {
			p := filepath.Join(dir, filepath.FromSlash(target))
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				return p
			}
		}
		if byName == nil {
			byName = map[string]string{}
			seen := 0
			filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() && p != root && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				if seen++; seen > 4*maxFiles {
					return filepath.SkipAll
				}
				if key := strings.ToLower(d.Name()); d.Type().IsRegular() && imageMime(key) != "" && byName[key] == "" {
					byName[key] = p
				}
				return nil
			})
		}
		return byName[strings.ToLower(filepath.Base(filepath.FromSlash(target)))]
	}
}

// vaultOf is the Obsidian vault a file is in (the folder holding .obsidian),
// or the file's own folder.
func vaultOf(name string) string {
	own := filepath.Dir(name)
	for dir := own; ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(filepath.Join(dir, ".obsidian")); err == nil && info.IsDir() {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return own
		}
	}
}
