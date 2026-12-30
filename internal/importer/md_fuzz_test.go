package importer

import (
	"os"
	"path/filepath"
	"testing"
)

// Whatever is in a file, reading it must not crash.
func FuzzMarkdown(f *testing.F) {
	for _, s := range []string{
		"---\ntitle: a\n---\n# a\n\n# b\n\nc[^1]\n\n[^1]: d\n", "%% a\nb %%\n<!-- c", "[[a|b#c]] ![[d.png|3]] ==e== ^f\n---\n",
		"::: center\n> - # x\n:::\n| a |\n|---|\n", "```\n---\n~~~\n<p>a<br>b</p>\n***a** b*\n^[c [d] e]",
		"---\nlongform:\n  title: a\n  scenes:\n    - b\n    - - c\n---\n# d\n- [[a]]\n  - [e](<f g.md>)\n",
	} {
		f.Add(s)
	}
	p := filepath.Join(f.TempDir(), "a.md")
	f.Fuzz(func(t *testing.T, s string) {
		if os.WriteFile(p, []byte(s), 0o644) != nil {
			return
		}
		readIndex(s)
		longformTitle(s)
		if doc, err := ReadMarkdown(p); err == nil {
			Build(doc)
		}
		if doc, err := ReadMarkdownFolder(filepath.Dir(p)); err == nil {
			Build(doc)
		}
	})
}
