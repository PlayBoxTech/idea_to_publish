package epub

// stylesheet is the book's look: conventional novel typography that leaves
// the font, size and margins to the reader's own settings. Character fonts
// (@font-face and .cs-<class>) are added after it.
const stylesheet = `@charset "UTF-8";

body { margin: 0; padding: 0; }

/* Paragraphs: indented, no space between, as in a printed novel. */
p { margin: 0; text-indent: 1.5em; text-align: justify; }
h1 + p, .scene-break + p, .chapter > p:first-of-type,
.align-center p, .align-right p, blockquote p:first-child, li p { text-indent: 0; }

h1 {
  font-size: 1.6em; font-weight: normal; text-align: center;
  margin: 3em 0 2em; page-break-before: always; break-before: page;
  hyphens: none; -webkit-hyphens: none;
}

.scene-break { text-indent: 0; text-align: center; margin: 1em 0; }

.align-center p { text-align: center; }
.align-right p { text-align: right; }

blockquote { margin: 1em 2em; }
blockquote p { text-indent: 0; margin-bottom: 0.5em; }
ul, ol { margin: 1em 0 1em 2em; padding: 0; }

img { max-width: 100%; height: auto; }
p > img:only-child { display: block; margin: 1em auto; }

/* Cover, title page, parts. */
.cover { text-align: center; margin: 0; padding: 0; }
.cover img { height: 100%; max-width: 100%; }
.titlepage { text-align: center; margin-top: 30%; }
.titlepage h1 { display: none; }
.titlepage p { text-indent: 0; text-align: center; margin: 0.5em 0; font-size: 1.3em; }
.titlepage p strong { font-size: 1.5em; font-weight: normal; }
.part h1 { margin-top: 40%; font-size: 1.8em; }

/* The author's own pages. */
.page p { text-indent: 0; margin-bottom: 0.8em; }
.copyright { font-size: 0.85em; margin-top: 50%; }
.copyright h1 { display: none; }
.dedication { text-align: center; margin-top: 30%; font-style: italic; }
.dedication h1 { display: none; }
.dedication p { text-align: center; }
.epigraph { margin: 30% 2em 0; font-style: italic; }
.epigraph h1 { display: none; }

/* Contents. */
nav#toc ol { list-style: none; margin: 0 0 0 1.5em; }
nav#toc > ol { margin-left: 0; }
nav#toc li { margin: 0.3em 0; }
nav#toc a { text-decoration: none; }

/* Footnotes and endnotes. */
a.noteref { vertical-align: super; font-size: 0.75em; line-height: 0; text-decoration: none; }
.footnotes { margin-top: 2em; font-size: 0.85em; }
.footnotes-rule { width: 25%; margin: 0 0 1em 0; border: 0; border-top: 1px solid currentColor; }
.footnotes p, .endnotes p { text-indent: 0; margin-bottom: 0.5em; }
a.note-back { text-decoration: none; }
.endnotes ol { list-style: none; margin-left: 0; }
`
