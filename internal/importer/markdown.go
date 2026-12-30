package importer

import (
	"fmt"
	"regexp"
	"strings"

	"ideatopress/internal/store"
)

// markdown writes one paragraph as Markdown. Footnotes are numbered from 1
// in each scene, and their text is kept to go at the end of the scene.
func (b *builder) markdown(bl Block) string {
	if bl.Note {
		return "% " + strings.Join(strings.Fields(bl.PlainText()), " ")
	}
	var sb strings.Builder
	for _, r := range mergeRuns(bl.Runs) {
		switch {
		case r.LineBreak:
			sb.WriteString("\\\n")
		case r.Image != "":
			if name := b.imageName(r.Image); name != "" {
				sb.WriteString("![](" + store.ImagePrefix + name + ")")
			}
		case r.Footnote != "":
			sb.WriteString(b.footnote(r.Footnote))
		default:
			sb.WriteString(formatted(r))
		}
	}
	s := strings.TrimSpace(sb.String())
	s = strings.TrimSuffix(s, "\\") // a line break at the very end
	s = escapeLineStart(s)
	switch {
	case s == "":
		return ""
	case bl.Quote:
		return "> " + strings.ReplaceAll(s, "\n", "\n> ")
	case bl.List:
		return "- " + s
	}
	return s
}

// footnote numbers a footnote in the open scene and keeps its text.
func (b *builder) footnote(id string) string {
	paras := b.doc.Footnotes[id]
	n := len(b.notes) + 1
	var texts []string
	for _, p := range paras {
		// Footnote text is written without footnotes of its own.
		if t := strings.TrimSpace(b.inline(p)); t != "" {
			texts = append(texts, t)
		}
	}
	b.notes = append(b.notes, fmt.Sprintf("[^%d]: %s", n, strings.Join(texts, " ")))
	return fmt.Sprintf("[^%d]", n)
}

// inline writes a paragraph's text and formatting only.
func (b *builder) inline(bl Block) string {
	var sb strings.Builder
	for _, r := range mergeRuns(bl.Runs) {
		if r.LineBreak {
			sb.WriteString(" ")
		} else if r.Image == "" && r.Footnote == "" {
			sb.WriteString(formatted(r))
		}
	}
	return sb.String()
}

// mergeRuns joins neighbouring runs with the same formatting, so a word
// split into several runs (Word does this a lot) gets one pair of markers.
func mergeRuns(runs []Run) []Run {
	var out []Run
	for _, r := range runs {
		if r.Text == "" && !r.LineBreak && r.Image == "" && r.Footnote == "" {
			continue
		}
		if n := len(out); n > 0 && plainRun(r) && plainRun(out[n-1]) &&
			r.Bold == out[n-1].Bold && r.Italic == out[n-1].Italic && r.Strike == out[n-1].Strike {
			out[n-1].Text += r.Text
			continue
		}
		out = append(out, r)
	}
	return out
}

func plainRun(r Run) bool { return !r.LineBreak && r.Image == "" && r.Footnote == "" }

// formatted escapes a run's text and wraps it in emphasis markers, keeping
// spaces outside the markers (Markdown ignores "* text*").
func formatted(r Run) string {
	text := escape(r.Text)
	if !r.Bold && !r.Italic && !r.Strike {
		return text
	}
	core := strings.TrimSpace(text)
	if core == "" {
		return text
	}
	lead := text[:strings.Index(text, core)]
	trail := text[len(lead)+len(core):]
	mark := ""
	if r.Strike {
		mark += "~~"
	}
	switch {
	case r.Bold && r.Italic:
		mark += "***"
	case r.Bold:
		mark += "**"
	case r.Italic:
		mark += "*"
	}
	return lead + mark + core + reverse(mark) + trail
}

func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

// escape keeps characters that mean something in Markdown as text.
var escaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`", `[`, `\[`, `]`, `\]`)

func escape(s string) string { return escaper.Replace(s) }

// lineStart matches the start of a line that Markdown would read as a
// heading, quotation, list item or rule.
var lineStart = regexp.MustCompile(`(?m)^(#|>|[-+=]|\d+[.)]\s)`)

func escapeLineStart(s string) string {
	return lineStart.ReplaceAllStringFunc(s, func(m string) string { return `\` + m })
}
