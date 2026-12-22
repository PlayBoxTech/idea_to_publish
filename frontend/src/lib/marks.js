// Hides the Markdown marks in the editor so a scene reads like Word:
// **stormy** shows as bold "stormy", "> " as an indented quote, "- " as a
// bullet, [^1] as a small raised 1. The text stays Markdown; only how it
// is shown changes. Text in a character font, [Hrrrk]{.dragon}, shows
// without its brackets (charstyles.js gives it the font). Three modes (App Option editor.formatting_marks):
//   hidden  never show the marks (the default)
//   cursor  show them only for the formatted piece the cursor is in
//   shown   plain Markdown, nothing hidden (this file then does nothing)
// While marks are hidden the cursor steps over them as if they were not
// there, and Backspace/Delete never remove half a pair.
import { EditorView, Decoration, WidgetType, keymap } from '@codemirror/view'
import { StateField, EditorState, Facet, Prec, Transaction, findClusterBreak } from '@codemirror/state'
import { syntaxTree, ensureSyntaxTree } from '@codemirror/language'
import { findSpans } from './charstyles.js'

// Inline formatting nodes in the Markdown syntax tree, with their marks.
export const INLINE = {
  StrongEmphasis: 'EmphasisMark',
  Emphasis: 'EmphasisMark',
  Strikethrough: 'StrikethroughMark',
}

export const marksMode = Facet.define({ combine: (v) => v[0] ?? 'shown' })

// treeOf is the syntax tree as parsed so far: safe during state updates
// (the hidden marks are worked out again as parsing goes on).
export const treeOf = (state) => syntaxTree(state)

// fullTree parses the whole scene first. Only for commands (toolbar, keys),
// never inside a state update, where it would change the parser mid-update.
export function fullTree(state) {
  return ensureSyntaxTree(state, state.doc.length, 200) || syntaxTree(state)
}

class SupWidget extends WidgetType {
  constructor(label) { super(); this.label = label }
  eq(o) { return o.label === this.label }
  toDOM() {
    const s = document.createElement('span')
    s.className = 'cm-md-sup'
    s.textContent = this.label
    return s
  }
}

class BulletWidget extends WidgetType {
  eq() { return true }
  toDOM() {
    const s = document.createElement('span')
    s.className = 'cm-md-bullet'
    s.textContent = '•\u00a0'
    return s
  }
}
const bullet = new BulletWidget()

const footRef = /\[\^([^\]\s]+)\](?!:)/g
const footDef = /^\[\^([^\]\s]+)\]:[ \t]?/

// scan finds what to hide. Each range is
//   { from, to, kind, closing?, widget?, plain? }
// kind 'mark':   an inline mark (** * ~~ and the \ of an escape), skipped over
// kind 'block':  a line-start mark ("> ", "# "), removed whole by Backspace
// kind 'widget': replaced by something visible (bullet, raised footnote number)
// lines are { pos, cls } line styles (quote, list item, scene break, footnote).
export function scan(state, mode) {
  const tree = treeOf(state)
  const doc = state.doc
  const sel = state.selection.main
  const ranges = []
  const lines = []
  const touching = (from, to) => mode === 'cursor' && sel.from <= to && sel.to >= from
  const onLine = (pos) => {
    const l = doc.lineAt(pos)
    return touching(l.from, l.to)
  }
  const withSpace = (to) => (doc.sliceString(to, to + 1) === ' ' ? to + 1 : to)
  const lineStyle = (from, to, cls) => {
    for (let p = from; p <= to;) {
      const l = doc.lineAt(p)
      lines.push({ pos: l.from, cls })
      p = l.to + 1
    }
  }

  tree.iterate({
    enter(n) {
      switch (n.name) {
        case 'EmphasisMark':
        case 'StrikethroughMark': {
          const parent = n.node.parent
          if (!parent || !(parent.name in INLINE) || touching(parent.from, parent.to)) return
          ranges.push({ from: n.from, to: n.to, kind: 'mark', closing: n.to === parent.to && n.from !== parent.from })
          return
        }
        case 'Escape':
          if (!touching(n.from, n.to)) ranges.push({ from: n.from, to: n.from + 1, kind: 'mark', plain: '' })
          return
        case 'HardBreak':
          if (doc.sliceString(n.from, n.from + 1) === '\\' && !touching(n.from, n.to)) {
            ranges.push({ from: n.from, to: n.from + 1, kind: 'mark', plain: '' })
          }
          return
        case 'Blockquote':
          lineStyle(n.from, n.to, 'cm-md-quote')
          return
        case 'QuoteMark':
          if (!onLine(n.from)) ranges.push({ from: n.from, to: withSpace(n.to), kind: 'block' })
          return
        case 'HeaderMark': {
          const l = doc.lineAt(n.from)
          if (n.from === l.from + (l.text.length - l.text.trimStart().length) && !onLine(n.from)) {
            ranges.push({ from: n.from, to: withSpace(n.to), kind: 'block' })
          }
          return
        }
        case 'ListMark': {
          const list = n.node.parent?.parent
          lines.push({ pos: doc.lineAt(n.from).from, cls: 'cm-md-li' })
          if (list?.name === 'BulletList' && !onLine(n.from)) {
            ranges.push({ from: n.from, to: withSpace(n.to), kind: 'widget', widget: bullet, plain: '• ' })
          }
          return
        }
        case 'HorizontalRule':
          lines.push({ pos: doc.lineAt(n.from).from, cls: 'cm-md-break' })
          return
        case 'FencedCode':
        case 'CodeBlock':
        case 'InlineCode':
          return false
      }
    },
  })

  // Footnotes are not in the Markdown grammar: found by pattern.
  for (let i = 1; i <= doc.lines; i++) {
    const l = doc.line(i)
    if (!l.text.includes('[^')) continue
    const def = footDef.exec(l.text)
    if (def) {
      lines.push({ pos: l.from, cls: 'cm-md-footdef' })
      if (!touching(l.from, l.from + def[0].length)) {
        ranges.push({ from: l.from, to: l.from + def[0].length, kind: 'widget', widget: new SupWidget(def[1]), plain: def[1] + '. ' })
      }
    }
    for (const m of l.text.matchAll(footRef)) {
      const from = l.from + m.index
      const to = from + m[0].length
      if (def && m.index === 0) continue
      if (!touching(from, to) && !ranges.some((r) => r.from < to && r.to > from)) {
        ranges.push({ from, to, kind: 'widget', widget: new SupWidget(m[1]), plain: '' })
      }
    }
  }

  // Text styles (character fonts): [Hrrrk]{.dragon}. The "[" and the
  // "]{.dragon}" are hidden like the ** of bold, and kept in pairs.
  for (const s of findSpans(doc)) {
    if (touching(s.from, s.to)) continue
    const open = { from: s.open[0], to: s.open[1], kind: 'mark', span: true }
    const close = { from: s.close[0], to: s.close[1], kind: 'mark', span: true, closing: true }
    open.pair = close
    close.pair = open
    ranges.push(open, close)
  }

  // Aligned paragraphs: a fenced div (Pandoc's syntax), "::: center" or
  // "::: right" on its own line, then the paragraphs, then ":::". Each
  // fence is hidden together with the line break that joins it to the
  // text, so the text shows on its own, centred or right-aligned.
  for (const b of alignBlocks(doc)) {
    const cls = 'cm-md-' + b.align
    for (let i = b.open.number; i <= b.close.number - 1; i++) lines.push({ pos: doc.line(i).from, cls })
    if (b.close.number - b.open.number < 2 || touching(b.open.from, b.close.to)) continue
    const open = { from: b.open.from, to: b.open.to + 1, kind: 'fence', opening: true }
    const close = { from: doc.line(b.close.number - 1).to, to: b.close.to, kind: 'fence' }
    open.pair = close
    close.pair = open
    ranges.push(open, close)
  }

  ranges.sort((a, b) => a.from - b.from || a.to - b.to)
  return { ranges, lines }
}

const fenceOpen = /^:{3,}\s*\{?\s*\.?(center|centre|right|left)\s*\}?\s*$/i
const fenceClose = /^:{3,}\s*$/

// alignBlocks finds the aligned blocks: { open, close, align } with the
// fence lines and 'center' or 'right' ('left' blocks are found too, so
// they can be removed, but nothing is shown for them).
export function alignBlocks(doc) {
  const out = []
  let open = null
  let align = ''
  for (let i = 1; i <= doc.lines; i++) {
    const l = doc.line(i)
    if (!l.text.startsWith(':::')) continue
    const m = fenceOpen.exec(l.text)
    if (!open && m) {
      open = l
      align = m[1].toLowerCase() === 'centre' ? 'center' : m[1].toLowerCase()
    } else if (open && fenceClose.test(l.text)) {
      out.push({ open, close: l, align })
      open = null
    }
  }
  return out
}

function decorate({ ranges, lines }) {
  const decos = []
  const atoms = []
  let end = -1
  for (const r of ranges) {
    if (r.from < end) continue // never two hidden pieces over each other
    end = r.to
    const d = (r.widget ? Decoration.replace({ widget: r.widget }) : Decoration.replace({})).range(r.from, r.to)
    decos.push(d)
    atoms.push(d)
  }
  const seen = new Set()
  for (const l of lines) {
    const key = l.pos + l.cls
    if (seen.has(key)) continue
    seen.add(key)
    decos.push(Decoration.line({ class: l.cls }).range(l.pos))
  }
  return { deco: Decoration.set(decos, true), atoms: Decoration.set(atoms, true) }
}

export const hidden = StateField.define({
  create(state) {
    const s = scan(state, state.facet(marksMode))
    return { ...s, ...decorate(s) }
  },
  update(v, tr) {
    const mode = tr.state.facet(marksMode)
    if (tr.docChanged || syntaxTree(tr.state) !== syntaxTree(tr.startState) ||
      (mode === 'cursor' && tr.selection)) {
      const s = scan(tr.state, mode)
      return { ...s, ...decorate(s) }
    }
    return v
  },
  provide: (f) => [
    EditorView.decorations.from(f, (v) => v.deco),
    EditorView.atomicRanges.of((view) => view.state.field(f).atoms),
  ],
})

const invisible = (r) => r.kind === 'mark' || r.kind === 'block' || r.kind === 'fence'

// onlyHidden: is everything between a and b hidden?
function onlyHidden(ranges, a, b) {
  let pos = a
  for (const r of ranges) {
    if (r.to <= pos || !invisible(r)) continue
    if (r.from > pos) break
    pos = Math.max(pos, r.to)
    if (pos >= b) return true
  }
  return pos >= b
}

// step moves one character (or line break) forward or back.
export function step(doc, pos, fwd) {
  const l = doc.lineAt(pos)
  if (fwd) {
    if (pos >= l.to) return Math.min(pos + 1, doc.length)
    return l.from + findClusterBreak(l.text, pos - l.from, true)
  }
  if (pos <= l.from) return Math.max(pos - 1, 0)
  return l.from + findClusterBreak(l.text, pos - l.from, false)
}

// Left/Right: a press that would only cross hidden marks (moving the
// cursor nowhere you can see) goes on to the next visible character.
// Done as key commands, not a transaction filter: the browser's own
// selection updates also arrive as "select" and must be left alone.
function arrow(view, fwd, extend) {
  const st = view.state
  const old = st.selection.main
  if ((!extend && !old.empty) || st.selection.ranges.length > 1) return false
  const { ranges } = st.field(hidden)
  let pos = old.head
  for (let i = 0; i < 20; i++) {
    const next = step(st.doc, pos, fwd)
    if (next === pos) break
    pos = next
    const inside = ranges.find((r) => r.from < pos && r.to > pos)
    if (inside) pos = fwd ? inside.to : inside.from
    if (!onlyHidden(ranges, Math.min(old.head, pos), Math.max(old.head, pos))) break
  }
  if (pos === old.head) return false
  view.dispatch({
    selection: extend ? { anchor: old.anchor, head: pos } : { anchor: pos },
    userEvent: 'select',
    scrollIntoView: true,
  })
  return true
}

// emptiedNode: the inline node (bold, italic…) whose text is exactly
// from..to, so deleting that text should remove its marks too.
export function emptiedNode(state, from, to) {
  for (let n = fullTree(state).resolveInner(from, 1); n; n = n.parent) {
    if (!(n.name in INLINE)) continue
    const ms = n.getChildren(INLINE[n.name])
    if (ms.length >= 2 && ms[0].to === from && ms[ms.length - 1].from === to) return n
    if (n.from < from - 3) break
  }
  return null
}

function deleteChar(view, fwd) {
  const st = view.state
  const sel = st.selection.main
  if (!sel.empty || st.selection.ranges.length > 1) return false
  const { ranges } = st.field(hidden)
  let p = sel.head
  for (let i = 0; i < 10; i++) {
    const r = ranges.find((r) => r.kind === 'mark' && (fwd ? r.from === p : r.to === p))
    if (!r) break
    p = fwd ? r.to : r.from
  }
  let from, to
  const whole = ranges.find((r) => !(r.kind === 'mark') && (fwd ? r.from === p : r.to === p))
  if (whole?.kind === 'fence') {
    // Backspace at the start of an aligned block, or Delete at its end,
    // takes the alignment away (both fences), as a bullet goes with
    // Backspace at the start of a list item.
    view.dispatch({
      changes: [{ from: whole.from, to: whole.to }, { from: whole.pair.from, to: whole.pair.to }],
      userEvent: fwd ? 'delete.forward' : 'delete.backward',
      scrollIntoView: true,
    })
    return true
  }
  if (whole) {
    from = whole.from
    to = whole.to
  } else {
    if (fwd ? p >= st.doc.length : p <= 0) return true
    const q = step(st.doc, p, fwd)
    from = Math.min(p, q)
    to = Math.max(p, q)
    const n = emptiedNode(st, from, to)
    if (n) {
      from = n.from
      to = n.to
    }
    // The last character of a styled piece of text takes its marks too.
    const sp = ranges.find((r) => r.span && !r.closing && r.to === from && r.pair.from === to)
    if (sp) {
      from = sp.from
      to = sp.pair.to
    }
  }
  view.dispatch({
    changes: { from, to },
    selection: { anchor: from },
    userEvent: fwd ? 'delete.forward' : 'delete.backward',
    scrollIntoView: true,
  })
  return true
}

// Deleting or typing over a selection keeps any hidden mark whose partner
// is outside it, so a pair is never left half open.
const keepPairs = EditorState.transactionFilter.of((tr) => {
  if (!tr.docChanged || !(tr.isUserEvent('delete') || tr.isUserEvent('input'))) return tr
  const start = tr.startState
  const { ranges } = start.field(hidden)
  const tree = treeOf(start)
  let changed = false
  const specs = []
  // A fence goes only with its partner (in the same transaction).
  const deleted = []
  tr.changes.iterChangedRanges((fromA, toA) => deleted.push([fromA, toA]))
  tr.changes.iterChanges((fromA, toA, _fromB, _toB, inserted) => {
    if (toA <= fromA) {
      // Typing just before a hidden opening fence, or just after a hidden
      // closing one, would land outside the aligned block and break the
      // fence: the text goes inside the block instead.
      let at = fromA
      for (const r of ranges) {
        if (r.kind !== 'fence') continue
        if (r.opening && r.from === at) at = r.to
        else if (!r.opening && r.to === at) at = r.from
      }
      if (at !== fromA) changed = true
      specs.push({ from: at, insert: inserted })
      return
    }
    // Hidden marks inside the deleted range whose partner is outside it.
    const keep = []
    for (const r of ranges) {
      if (r.from < fromA || r.to > toA) continue
      if (r.kind === 'fence') {
        if (!deleted.some(([a, b]) => r.pair.from >= a && r.pair.to <= b)) keep.push(r)
        continue
      }
      if (r.kind !== 'mark') continue
      if (r.pair) {
        // a text style's mark: kept unless its partner goes too
        if (r.pair.from < fromA || r.pair.to > toA) keep.push(r)
        continue
      }
      const node = tree.resolveInner(r.from, 1).parent
      if (node && node.name in INLINE && (node.from < fromA || node.to > toA)) keep.push(r)
    }
    if (!keep.length) {
      specs.push({ from: fromA, to: toA, insert: inserted })
      return
    }
    changed = true
    let pos = fromA
    let ins = inserted
    for (const k of keep) {
      if (k.from > pos || ins.length) specs.push({ from: pos, to: k.from, insert: ins })
      ins = ''
      pos = k.to
    }
    if (pos < toA || ins.length) specs.push({ from: pos, to: toA, insert: ins })
  })
  if (!changed) return tr
  const cs = start.changes(specs)
  return {
    changes: cs,
    selection: { anchor: cs.mapPos(start.selection.main.from, 1) },
    userEvent: tr.annotation(Transaction.userEvent) || 'delete',
    scrollIntoView: true,
  }
})

// plainText is the text from..to as it is seen: marks left out, bullets
// as "• ". Used when copying to other programs.
export function plainText(state, from, to) {
  const { ranges } = scan(state, 'hidden')
  let out = ''
  let pos = from
  for (const r of ranges) {
    if (r.to <= from || r.from >= to) continue
    if (r.from > pos) out += state.doc.sliceString(pos, r.from)
    if (r.from >= from && r.to <= to) out += r.plain ?? ''
    else if (r.from < from) {
      // only part of it selected: nothing of the mark
    }
    pos = Math.max(pos, r.to)
  }
  if (pos < to) out += state.doc.sliceString(pos, to)
  return out
}

const look = EditorView.theme({
  '.cm-md-quote': {
    borderLeft: '3px solid var(--md-quote)', paddingLeft: '16px !important',
    color: 'var(--md-quote)',
  },
  '.cm-md-li': { paddingLeft: '1.6em !important', textIndent: '-1em' },
  '.cm-md-break': { textAlign: 'center', color: 'var(--md-mark)', letterSpacing: '0.3em' },
  '.cm-md-center': { textAlign: 'center' },
  '.cm-md-right': { textAlign: 'right' },
  '.cm-md-footdef': { fontSize: '0.85em', color: 'var(--text-dim)' },
  '.cm-md-sup': {
    fontSize: '0.7em', verticalAlign: 'super', lineHeight: '0', color: 'var(--accent)',
    padding: '0 1px', fontFamily: 'system-ui, sans-serif',
  },
  '.cm-md-bullet': { color: 'var(--md-mark)' },
})

// marksExtension is everything for one mode.
// The cursor never rests on the outer side of a hidden fence, where what
// is typed would land outside its aligned block (Home goes there, since
// the fence shares the text's line on screen). Moving backwards it goes
// on to the line before the block, forwards to the line after, otherwise
// into the block.
const fenceCursor = EditorState.transactionFilter.of((tr) => {
  if (!tr.selection || tr.selection.ranges.length > 1 || !tr.selection.main.empty) return tr
  const head = tr.selection.main.head
  const { ranges } = tr.state.field(hidden)
  const back = head < tr.startState.selection.main.head
  const len = tr.state.doc.length
  for (const r of ranges) {
    if (r.kind !== 'fence') continue
    let to = -1
    if (r.opening && head === r.from) to = back && r.from > 0 ? r.from - 1 : r.to
    else if (!r.opening && head === r.to) to = !back && r.to < len ? r.to + 1 : r.from
    if (to >= 0) return [tr, { selection: { anchor: to }, sequential: true }]
  }
  return tr
})

export function marksExtension(mode) {
  if (mode !== 'hidden' && mode !== 'cursor') return [marksMode.of('shown')]
  const ext = [marksMode.of(mode), hidden, keepPairs, fenceCursor, look]
  ext.push(Prec.high(keymap.of([
    { key: 'ArrowLeft', run: (v) => arrow(v, false, false), shift: (v) => arrow(v, false, true) },
    { key: 'ArrowRight', run: (v) => arrow(v, true, false), shift: (v) => arrow(v, true, true) },
  ])))
  if (mode === 'hidden') {
    ext.push(Prec.high(keymap.of([
      { key: 'Backspace', run: (v) => deleteChar(v, false) },
      { key: 'Delete', run: (v) => deleteChar(v, true) },
    ])))
  }
  return ext
}
