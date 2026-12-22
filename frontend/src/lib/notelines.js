// Lines starting with % are the author's notes to self (novelWriter's
// syntax, so imported projects keep theirs): shown dimmed in every
// formatting-marks mode, and left out of word counts and exports.
import { ViewPlugin, Decoration, EditorView } from '@codemirror/view'
import { RangeSetBuilder } from '@codemirror/state'

export const noteLine = /^[ \t]*%/

const deco = Decoration.line({ class: 'cm-noteline' })

function build(view) {
  const b = new RangeSetBuilder()
  const doc = view.state.doc
  for (const { from, to } of view.visibleRanges) {
    for (let pos = from; pos <= to;) {
      const line = doc.lineAt(pos)
      if (noteLine.test(line.text)) b.add(line.from, line.from, deco)
      pos = line.to + 1
    }
  }
  return b.finish()
}

const plugin = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = build(view) }
  update(u) {
    if (u.docChanged || u.viewportChanged) this.decorations = build(u.view)
  }
}, { decorations: (v) => v.decorations })

const look = EditorView.theme({
  '.cm-noteline': {
    color: 'var(--text-dim)', fontStyle: 'italic', fontFamily: 'system-ui, sans-serif', fontSize: '0.85em',
    background: 'color-mix(in srgb, var(--accent) 7%, transparent)',
  },
})

export const noteLines = [plugin, look]
