package importer

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// A folder may have one file that links to the others in the order of the
// book: a "main.md" or map of content in Obsidian, mdBook's SUMMARY.md, or
// the index file of Obsidian's Longform plugin, which keeps its list in the
// file's properties. That order is used instead of the file names':
//
//	# Part One            a heading with links under it: a part, or a chapter
//	- [[Arrival]]         if it reads like one ("Chapter 1")
//	  - [[The gate]]      a link further in: a scene of the chapter above
//
// Where the file says nothing about parts, they come from the folders.

// ByName is the index to ask for to order a folder by its files' names.
const ByName = "-"

// indexItem is a line of an index: a heading, or a link to a file.
type indexItem struct {
	heading string
	target  string // the file a link names, as written
	shown   string // the link's own text, "" if it has none
	inner   bool   // further in than the links above it
}

// storyFile is a file of the book, with what its folders say about it.
type storyFile struct {
	entry         mdEntry
	part, chapter string // from its folders, "" = in none
}

var (
	mdHeadingLine = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$`)
	mdListMark    = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)
	mdAnyLink     = regexp.MustCompile(`!?\[\[([^\[\]\n]+)\]\]|!?\[([^\[\]\n]*)\]\(\s*(?:<([^<>\n]+)>|([^()\s]+(?:\([^()\s]*\)[^()\s]*)*))[^()\n]*\)`)
	// Headings over a list that name the list, not a part of the book.
	contentsText = regexp.MustCompile(`(?i)^(summary|contents|table of contents|toc|index|chapters|scenes|manuscript)$`)
)

// readIndex reads a file as an index. mostly says that it is little else.
func readIndex(src string) (items []indexItem, mostly bool) {
	if items = longformScenes(src); len(items) > 0 {
		return items, true
	}
	_, src = (&mdReader{}).frontMatter(src)
	src = mdComment.ReplaceAllString(src, "")
	linked, other, base := 0, 0, -1
	for _, l := range strings.Split(src, "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		links := mdAnyLink.FindAllStringSubmatch(l, -1)
		if m := mdHeadingLine.FindStringSubmatch(l); m != nil && len(links) == 0 {
			items = append(items, indexItem{heading: strings.Trim(m[1], "*_ ")})
			base = -1
			continue
		}
		indent := len(strings.ReplaceAll(l[:len(l)-len(strings.TrimLeft(l, " \t"))], "\t", "    "))
		if base < 0 || indent < base {
			base = indent
		}
		inner := indent > base
		if len(links) == 0 {
			// "- Chapter 1" with links further in under it.
			if mark := mdListMark.FindString(t); mark != "" && !inner {
				items = append(items, indexItem{heading: strings.Trim(t[len(mark):], "*_ ")})
			}
			other++
			continue
		}
		linked++
		for _, m := range links {
			it := indexItem{inner: inner}
			if m[1] != "" {
				var alias bool
				it.target, it.shown, alias = strings.Cut(m[1], "|")
				if !alias {
					it.shown = ""
				}
			} else {
				it.target, it.shown = m[3]+m[4], m[2]
				if u, err := url.PathUnescape(it.target); err == nil {
					it.target = u
				}
			}
			it.target, _, _ = strings.Cut(it.target, "#")
			it.target, it.shown = strings.TrimSpace(it.target), strings.Trim(it.shown, "*_ ")
			if it.target != "" {
				items = append(items, it)
			}
		}
	}
	return items, linked >= other
}

// longformScenes reads the scene list of a Longform index file: names in
// nested lists under "scenes:" in the properties.
func longformScenes(src string) []indexItem {
	if !strings.HasPrefix(src, "---\n") {
		return nil
	}
	head, _, ok := strings.Cut(src[4:], "\n---")
	if !ok || !regexp.MustCompile(`(?m)^longform:`).MatchString(head) {
		return nil
	}
	var items []indexItem
	in, first := false, 0
	for _, l := range strings.Split(head, "\n") {
		t := strings.TrimSpace(l)
		if !in {
			in = t == "scenes:"
			continue
		}
		if !strings.HasPrefix(t, "- ") {
			break
		}
		name := t
		for strings.HasPrefix(name, "- ") {
			name = strings.TrimLeft(name[2:], " ")
		}
		col := len(l) - len(name)
		if len(items) == 0 {
			first = col
		}
		items = append(items, indexItem{target: unquote(name), inner: col > first})
	}
	return items
}

// longformTitle is the book's title in a Longform index file.
func longformTitle(src string) string {
	if len(longformScenes(src)) == 0 {
		return ""
	}
	head, _, _ := strings.Cut(src[4:], "\n---")
	if m := regexp.MustCompile(`(?m)^\s+title:\s*(.+)$`).FindStringSubmatch(head); m != nil {
		return unquote(m[1])
	}
	return ""
}

// flatten lists a folder's files in order, with the part and chapter their
// folders make (the same rules as folderReader.entry).
func flatten(d *mdDir, part, chapter string, folderAs int) []storyFile {
	var out []storyFile
	for _, e := range d.entries {
		if e.dir == nil {
			out = append(out, storyFile{e, part, chapter})
			continue
		}
		switch {
		case folderAs == rolePart && !chapterText.MatchString(e.title):
			out = append(out, flatten(e.dir, e.title, "", roleChapter)...)
		case folderAs != roleScene:
			out = append(out, flatten(e.dir, part, e.title, roleScene)...)
		default:
			out = append(out, flatten(e.dir, part, chapter, roleScene)...)
		}
	}
	return out
}

// linkFinder finds the file of the book a link in the file from names: by
// its path from there or from the top folder, else by its name alone, as
// Obsidian does (the nearest one if there are several).
func linkFinder(root string, files []storyFile) func(from, target string) int {
	key := func(p string) string { return strings.ToLower(filepath.Clean(p)) }
	byPath, byName := map[string]int{}, map[string][]int{}
	for i, f := range files {
		byPath[key(f.entry.file)] = i
		n := strings.ToLower(filepath.Base(f.entry.file))
		byName[n] = append(byName[n], i)
	}
	return func(from, target string) int {
		target = filepath.FromSlash(strings.ReplaceAll(target, `\`, "/"))
		names := []string{target}
		if !isMarkdownFile(target) {
			names = []string{target + ".md", target + ".markdown"}
		}
		for _, n := range names {
			for _, dir := range []string{filepath.Dir(from), root} {
				if i, ok := byPath[key(filepath.Join(dir, n))]; ok {
					return i
				}
			}
			if strings.Contains(n, ":") { // a web address
				continue
			}
			best, shared := -1, -1
			for _, i := range byName[strings.ToLower(filepath.Base(n))] {
				if s := sharedPath(from, files[i].entry.file); s > shared {
					best, shared = i, s
				}
			}
			if best >= 0 {
				return best
			}
		}
		return -1
	}
}

// sharedPath counts the characters two paths have in common at the start.
func sharedPath(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// findIndexes lists the files that link to at least two others, and the one
// that looks like the book's index (-1 = none): mostly links, and the most.
func findIndexes(files []storyFile, find func(from, target string) int) (candidates []int, best int) {
	best = -1
	most := 0
	for i, f := range files {
		src, err := readText(f.entry.file)
		if err != nil {
			continue
		}
		items, mostly := readIndex(src)
		linked := map[int]bool{}
		for _, it := range items {
			if j := find(f.entry.file, it.target); it.target != "" && j >= 0 && j != i {
				linked[j] = true
			}
		}
		if len(linked) < 2 {
			continue
		}
		candidates = append(candidates, i)
		if mostly && len(linked) > most {
			best, most = i, len(linked)
		}
	}
	return candidates, best
}

// followIndex adds the files an index links to, in its order. It returns
// the index's own title for the book, and which files it named.
func (f *folderReader) followIndex(index storyFile, files []storyFile, find func(from, target string) int) (string, map[int]bool, error) {
	src, err := readText(index.entry.file)
	if err != nil {
		return "", nil, err
	}
	meta, _ := (&mdReader{}).frontMatter(src)
	title := meta.title
	if t := longformTitle(src); t != "" {
		title = t
	}
	f.author = meta.author

	// Keep the links that lead to files of the book, each once, and the
	// headings that have some under them.
	items, _ := readIndex(src)
	type step struct {
		indexItem
		file int
	}
	var steps []step
	used := map[int]bool{}
	headings := 0
	for _, it := range items {
		if it.target == "" {
			// A heading with nothing under it is dropped; the first one, over
			// the others, is the book's title.
			if n := len(steps); n > 0 && steps[n-1].file < 0 && !chapterText.MatchString(it.heading) {
				if n == 1 && title == "" && !partText.MatchString(steps[0].heading) {
					title = steps[0].heading
				}
				steps = steps[:n-1]
			}
			if it.heading != "" && !contentsText.MatchString(it.heading) {
				steps = append(steps, step{it, -1})
			}
			continue
		}
		i := find(index.entry.file, it.target)
		if i < 0 || used[i] || files[i].entry.file == index.entry.file {
			continue
		}
		used[i] = true
		steps = append(steps, step{it, i})
	}
	if n := len(steps); n > 0 && steps[n-1].file < 0 {
		steps = steps[:n-1]
	}
	for _, s := range steps {
		if s.file < 0 {
			headings++
		}
	}
	if headings == 1 && len(steps) > 0 && steps[0].file < 0 &&
		!partText.MatchString(steps[0].heading) && !chapterText.MatchString(steps[0].heading) {
		// One heading over everything is the title, not a part.
		if title == "" {
			title = steps[0].heading
		}
		steps, headings = steps[1:], 0
	}

	part, chapter := "", ""
	inChapter := false // under a chapter that a link or heading started
	named := false     // that chapter is a heading: links under it are scenes
	for _, s := range steps {
		if s.file < 0 {
			if chapterText.MatchString(s.heading) {
				f.heading(roleChapter, s.heading)
				inChapter, named, chapter = true, true, ""
			} else {
				f.heading(rolePart, s.heading)
				f.parts = append(f.parts, s.heading)
				inChapter, named, chapter = false, false, ""
			}
			continue
		}
		file := files[s.file]
		role := roleChapter
		if inChapter && (s.inner || named) {
			role = roleScene // the index says so, wherever the file is
		} else {
			if headings == 0 { // the folders say which part
				if file.part != part {
					part, chapter = file.part, ""
					if part != "" {
						f.heading(rolePart, part)
						f.parts = append(f.parts, part)
					}
				}
				if part == "" {
					role = roleLoneChapter
				}
			}
			if file.chapter != "" && file.chapter != chapter {
				f.heading(role, file.chapter)
			}
			if chapter = file.chapter; chapter != "" {
				role = roleScene
			}
			inChapter = true
		}
		e := file.entry
		if s.shown != "" {
			e.title = s.shown
		}
		if err := f.file(e, role); err != nil {
			return "", nil, err
		}
	}
	return title, used, nil
}
