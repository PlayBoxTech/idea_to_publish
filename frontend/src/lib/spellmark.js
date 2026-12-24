// The word Check Spelling is showing, highlighted in the editor. It stays
// on the same word while the text around it changes (the range is moved
// with every edit), so Check Spelling can tell where that word is now.

import { StateField, StateEffect } from '@codemirror/state'
import { EditorView, Decoration } from '@codemirror/view'

// setSpellMark: { from, to } to highlight, or null to clear.
export const setSpellMark = StateEffect.define()

const mark = Decoration.mark({ class: 'cm-spell-current' })

export const spellMark = StateField.define({
  create: () => Decoration.none,
  update(deco, tr) {
    deco = deco.map(tr.changes)
    for (const e of tr.effects) {
      if (e.is(setSpellMark)) {
        deco = e.value && e.value.to > e.value.from
          ? Decoration.set([mark.range(e.value.from, e.value.to)])
          : Decoration.none
      }
    }
    return deco
  },
  provide: (f) => EditorView.decorations.from(f),
})

// markedRange returns the highlighted range, or null (none, or its text
// was deleted).
export function markedRange(state) {
  let r = null
  state.field(spellMark, false)?.between(0, state.doc.length, (from, to) => {
    if (to > from) r = { from, to }
  })
  return r
}

export const spellMarkTheme = EditorView.baseTheme({
  '.cm-spell-current': {
    backgroundColor: 'var(--spell-current)',
    borderRadius: '2px',
    boxShadow: '0 0 0 1px var(--spell-current-edge)',
  },
})
