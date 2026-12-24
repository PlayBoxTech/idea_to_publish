package epub

import (
	"strings"
	"testing"
)

// Every line is its own paragraph, as it looks in the editor.
func TestLinesAreParagraphs(t *testing.T) {
	for name, c := range map[string]struct{ md, want string }{
		"single Enter":        {"One.\nTwo.\nThree.", "<p>One.</p>|<p>Two.</p>|<p>Three.</p>"},
		"blank line":          {"One.\n\nTwo.", "<p>One.</p>|<p>Two.</p>"},
		"Windows line ends":   {"One.\r\nTwo.", "<p>One.</p>|<p>Two.</p>"},
		"spaces at the end":   {"One.  \nTwo.", "<p>One.</p>|<p>Two.</p>"},
		"dialogue":            {"\"Hi,\" she said.\n\"Go.\"\n\"No.\"", "<p>“Hi,” she said.</p>|<p>“Go.”</p>|<p>“No.”</p>"},
		"line break kept":     {"One\\\nTwo", "<p>One<br />|Two</p>"},
		"italic over lines":   {"A *b\nc* d", "<p>A <em>b</em></p>|<p><em>c</em> d</p>"},
		"nested over lines":   {"***a\nb** c*", "<p><em><strong>a</strong></em></p>|<p><em><strong>b</strong> c</em></p>"},
		"strike over lines":   {"~~a\nb~~", "<p><del>a</del></p>|<p><del>b</del></p>"},
		"formatted line ends": {"**a**\n*b*\n[c]{.x}\nd", `<p><strong>a</strong></p>|<p><em>b</em></p>|<p><span class="cs-x">c</span></p>|<p>d</p>`},
		"note between":        {"One.\n% check\nTwo.", "<p>One.</p>|<p>Two.</p>"},
		"quote":               {"> a\n> b", "<blockquote>|<p>a</p>|<p>b</p>|</blockquote>"},
		"list":                {"- a\n- b", "<ul>|<li>a</li>|<li>b</li>|</ul>"},
		"aligned":             {"::: center\na\nb\n:::", `<div class="align-center">|<p>a</p>|<p>b</p>|</div>`},
		"scene break":         {"a\n* * *\nb", `<p>a</p>|<p class="scene-break" role="separator">* * *</p>|<p>b</p>`},
		"dashes break":        {"a\n---\nb", `<p>a</p>|<p class="scene-break" role="separator">* * *</p>|<p>b</p>`},
	} {
		got, _, err := newConverter(nil).scene(c.md, "x.xhtml")
		if err != nil {
			t.Fatal(err)
		}
		if got = strings.ReplaceAll(got, "\n", "|"); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}
