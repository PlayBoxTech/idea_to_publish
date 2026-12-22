// Character fonts: text marked with a text style (Book Options → Fonts) is
// shown in that style's font. In scene Markdown the text is a Pandoc
// bracketed span, [Hrrrk]{.dragon-speech}; the class is the style's key.
// The fonts are stored in the book and served at /fonts/<id>.
import { EditorView, Decoration } from '@codemirror/view'
import { StateField } from '@codemirror/state'

// A span: "[", the text (no brackets or line breaks), "]{.class}".
export const SPAN = /\[([^[\]\n]*)\]\{\.([A-Za-z0-9_-]+)\}/g

// findSpans lists the spans in the document:
// { from, to, open: [from, to], close: [from, to], cls }.
export function findSpans(doc) {
  const out = []
  for (let i = 1; i <= doc.lines; i++) {
    const l = doc.line(i)
    if (!l.text.includes(']{.')) continue
    for (const m of l.text.matchAll(SPAN)) {
      const from = l.from + m.index
      const to = from + m[0].length
      const innerTo = from + 1 + m[1].length
      out.push({ from, to, open: [from, from + 1], close: [innerTo, to], cls: m[2] })
    }
  }
  return out
}

// spanAt is the span whose text holds pos (its edges count).
export function spanAt(doc, pos) {
  return findSpans(doc).find((s) => s.open[1] <= pos && pos <= s.close[0]) || null
}

export const styleClass = (cls) => 'cm-ts-' + cls

// The text of each span gets its style's class, whatever the marks mode.
export const textStyles = StateField.define({
  create: (state) => build(state.doc),
  update: (v, tr) => (tr.docChanged ? build(tr.state.doc) : v),
  provide: (f) => EditorView.decorations.from(f),
})

function build(doc) {
  const decos = []
  for (const s of findSpans(doc)) {
    if (s.close[0] > s.open[1]) {
      decos.push(Decoration.mark({ class: 'cm-ts ' + styleClass(s.cls) }).range(s.open[1], s.close[0]))
    }
  }
  return Decoration.set(decos, true)
}

// ----- the fonts, as CSS for the whole page -----

let generation = 0

// fontFamily is the CSS name the page gives a book font. It changes with
// every book opened, since two books can hold different fonts with one id.
const fontFamily = (id) => `itp-font-${generation}-${id}`

// applyTextStyles writes the @font-face rules and one class per style
// (.cm-ts-dragon-speech { font-family: … }) into the page. Text in a
// style with no font, or one that cannot load, stays in the normal font.
export function applyTextStyles(styles, newBook) {
  if (newBook) generation++
  let el = document.getElementById('itp-text-styles')
  if (!el) {
    el = document.createElement('style')
    el.id = 'itp-text-styles'
    document.head.appendChild(el)
  }
  const fonts = new Set(styles.filter((s) => s.fontId).map((s) => s.fontId))
  const css = []
  for (const id of fonts) {
    css.push(`@font-face { font-family: "${fontFamily(id)}"; src: url("/fonts/${id}?g=${generation}"); font-display: swap; }`)
  }
  for (const s of styles) {
    if (s.fontId) css.push(`.${styleClass(s.class)} { font-family: "${fontFamily(s.fontId)}", Georgia, serif; }`)
  }
  el.textContent = css.join('\n')
}

// fontCss is the font-family for showing a font by itself (a sample in
// Book Options), for a font not yet in any style too.
export function fontCss(id) {
  return `"${fontFamily(id)}", Georgia, serif`
}

// loadFont makes a font usable by fontCss before any style uses it.
const loaded = new Set()
export function loadFont(id) {
  const key = fontFamily(id)
  if (!id || loaded.has(key)) return
  loaded.add(key)
  const face = new FontFace(fontFamily(id), `url("/fonts/${id}?g=${generation}")`)
  document.fonts.add(face)
  face.load().catch(() => {})
}
