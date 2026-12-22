// Formatting commands for the toolbar and shortcuts (Ctrl+B, Ctrl+I), and
// the Word-like rules for typing and the clipboard while marks are hidden
// (marks.js). Everything is written into the scene as Markdown.
import { EditorView, keymap } from '@codemirror/view'
import { StateField, StateEffect, EditorSelection, Prec } from '@codemirror/state'
import { undo, redo, undoDepth, selectAll } from '@codemirror/commands'
import { ClipboardGetText, ClipboardSetText } from '../../wailsjs/runtime/runtime'
import { INLINE, marksMode, hidden, treeOf, fullTree, plainText, alignBlocks } from './marks.js'
import { findSpans, spanAt } from './charstyles.js'

export const BOLD = { name: 'StrongEmphasis', mark: '**', key: 'bold' }
export const ITALIC = { name: 'Emphasis', mark: '*', key: 'italic' }

const wordChar = /[\p{L}\p{N}'’]/u

// ----- what is on at a position -----

// activeAt: bold/italic at pos. Just after a bold word counts as bold, as
// in Word, since typing there carries on in bold.
function activeAt(state, pos) {
  const on = { bold: false, italic: false }
  for (let n = treeOf(state).resolveInner(pos, -1); n; n = n.parent) {
    if (n.from >= pos) continue
    if (n.name === 'StrongEmphasis') on.bold = true
    if (n.name === 'Emphasis') on.italic = true
  }
  return on
}

const quoteLine = /^\s{0,3}> ?/
const listLine = /^\s{0,3}[-+*] /

// ----- pending formatting (Ctrl+B with nothing selected) -----

const setPending = StateEffect.define()

// pending is the bold/italic wanted for the next typed text, set by Ctrl+B
// or Ctrl+I with nothing selected outside a word. Moving away clears it.
const pending = StateField.define({
  create: () => null,
  update(v, tr) {
    for (const e of tr.effects) if (e.is(setPending)) return e.value
    return tr.docChanged || tr.selection ? null : v
  },
})

// formatState says what the toolbar shows as on.
export function formatState(state) {
  const sel = state.selection.main
  const on = activeAt(state, sel.empty ? sel.head : sel.from + 1)
  const p = state.field(pending, false)
  if (p) Object.assign(on, p)
  const line = state.doc.lineAt(sel.head).text
  on.quote = quoteLine.test(line)
  on.list = listLine.test(line)
  on.align = alignAt(state)
  on.textStyle = spanAt(state.doc, sel.empty ? sel.head : sel.from)?.cls || ''
  return on
}

// ----- bold and italic -----

// enclosing: the innermost node of the kind around from..to.
function enclosing(state, from, to, name) {
  for (let n = fullTree(state).resolveInner(from, 1); n; n = n.parent) {
    if (n.name === name && n.from <= from && n.to >= to) return n
  }
  for (let n = fullTree(state).resolveInner(to, -1); n; n = n.parent) {
    if (n.name === name && n.from <= from && n.to >= to) return n
  }
  return null
}

function unwrapChanges(node) {
  const ms = node.getChildren(INLINE[node.name])
  if (ms.length < 2) return []
  const a = ms[0]
  const b = ms[ms.length - 1]
  return [{ from: a.from, to: a.to }, { from: b.from, to: b.to }]
}

// Line-start Markdown (quote, list, heading) that formatting must not wrap.
const lineStart = /^(\s{0,3}(> ?|[-+*] |\d+[.)] |#{1,6} ))*/

// segments: the selection cut into lines, each trimmed of spaces and
// line-start Markdown.
function segments(state, from, to) {
  const out = []
  for (let pos = from; pos <= to;) {
    const l = state.doc.lineAt(pos)
    let a = Math.max(from, l.from + lineStart.exec(l.text)[0].length)
    let b = Math.min(to, l.to)
    while (a < b && /\s/.test(state.doc.sliceString(a, a + 1))) a++
    while (b > a && /\s/.test(state.doc.sliceString(b - 1, b))) b--
    if (b > a) out.push([a, b])
    pos = l.to + 1
  }
  return out
}

function wordAround(state, pos) {
  const l = state.doc.lineAt(pos)
  const t = l.text
  let a = pos - l.from
  let b = a
  if (!(a > 0 && b < t.length && wordChar.test(t[a - 1]) && wordChar.test(t[b]))) return null
  while (a > 0 && wordChar.test(t[a - 1])) a--
  while (b < t.length && wordChar.test(t[b])) b++
  return [l.from + a, l.from + b]
}

export function toggleInline(view, kind) {
  const state = view.state
  const sel = state.selection.main
  const mode = state.facet(marksMode)
  let segs
  if (sel.empty) {
    const w = wordAround(state, sel.head)
    if (w) segs = [w]
    else if (mode === 'hidden') {
      const now = formatState(state)
      view.dispatch({ effects: setPending.of({ bold: now.bold, italic: now.italic, [kind.key]: !now[kind.key] }) })
      return true
    } else {
      const n = enclosing(state, sel.head, sel.head, kind.name)
      if (n) {
        view.dispatch({ changes: unwrapChanges(n) })
        return true
      }
      view.dispatch({
        changes: { from: sel.head, insert: kind.mark + kind.mark },
        selection: { anchor: sel.head + kind.mark.length },
      })
      return true
    }
  } else {
    segs = segments(state, sel.from, sel.to)
  }
  if (!segs.length) return true

  // All already formatted: remove it. Otherwise format all of it.
  const around = segs.map(([a, b]) => enclosing(state, a, b, kind.name))
  const changes = []
  if (around.every(Boolean)) {
    const done = new Set()
    for (const n of around) {
      if (done.has(n.from)) continue
      done.add(n.from)
      changes.push(...unwrapChanges(n))
    }
  } else {
    const tree = fullTree(state)
    for (const [a, b] of segs) {
      // Same formatting already inside the piece goes, so it isn't doubled.
      tree.iterate({
        from: a, to: b,
        enter(n) {
          if (n.name === kind.name && n.from >= a && n.to <= b) changes.push(...unwrapChanges(n.node))
        },
      })
      changes.push({ from: a, insert: kind.mark }, { from: b, insert: kind.mark })
    }
  }
  const cs = state.changes(changes)
  const selection = sel.empty
    ? EditorSelection.cursor(cs.mapPos(sel.head, 1))
    : EditorSelection.range(cs.mapPos(sel.anchor, sel.anchor <= sel.head ? 1 : -1),
      cs.mapPos(sel.head, sel.head >= sel.anchor ? -1 : 1))
  view.dispatch({ changes: cs, selection, scrollIntoView: true })
  return true
}

// ----- text styles (character fonts) -----

// setTextStyle gives the selection the text style cls ('' = normal text):
// [Hrrrk]{.dragon}. With nothing selected it changes the styled text the
// cursor is in, or else the word under it. A styled piece the selection
// only partly covers is taken in whole, so a piece is never cut in two.
export function setTextStyle(view, cls) {
  const state = view.state
  const sel = state.selection.main
  const spans = findSpans(state.doc)
  let segs
  if (sel.empty) {
    const s = spans.find((s) => s.open[1] <= sel.head && sel.head <= s.close[0])
    if (s) {
      const changes = cls
        ? [{ from: s.close[0], to: s.close[1], insert: `]{.${cls}}` }]
        : [{ from: s.open[0], to: s.open[1] }, { from: s.close[0], to: s.close[1] }]
      const cs = state.changes(changes)
      view.dispatch({ changes: cs, selection: { anchor: cs.mapPos(sel.head, -1) }, scrollIntoView: true })
      return true
    }
    const w = wordAround(state, sel.head)
    if (!w || !cls) return true
    segs = [w]
  } else {
    segs = segments(state, sel.from, sel.to)
  }
  const changes = []
  for (let [a, b] of segs) {
    // Styled pieces the segment touches: widen it over them, drop their marks.
    const inside = spans.filter((s) => s.from < b && s.to > a)
    for (const s of inside) {
      a = Math.min(a, s.from)
      b = Math.max(b, s.to)
      changes.push({ from: s.open[0], to: s.open[1] }, { from: s.close[0], to: s.close[1] })
    }
    if (cls) changes.push({ from: a, insert: '[' }, { from: b, insert: `]{.${cls}}` })
  }
  if (!changes.length) return true
  const cs = state.changes(changes)
  const selection = sel.empty
    ? EditorSelection.cursor(cs.mapPos(sel.head, 1))
    : EditorSelection.range(cs.mapPos(sel.from, 1), cs.mapPos(sel.to, -1))
  view.dispatch({ changes: cs, selection, scrollIntoView: true })
  return true
}

// ----- quote and list -----

function toggleLinePrefix(view, test, prefix) {
  const state = view.state
  const sel = state.selection.main
  const lines = []
  for (let pos = sel.from; pos <= sel.to;) {
    const l = state.doc.lineAt(pos)
    if (l.text.trim() || lines.length === 0) lines.push(l)
    pos = l.to + 1
  }
  const all = lines.every((l) => test.test(l.text))
  const changes = lines.map((l) => {
    if (all) return { from: l.from, to: l.from + test.exec(l.text)[0].length }
    if (test.test(l.text)) return null
    return { from: l.from, insert: prefix }
  }).filter(Boolean)
  view.dispatch({ changes, scrollIntoView: true })
  return true
}

export const toggleQuote = (view) => toggleLinePrefix(view, quoteLine, '> ')
export const toggleList = (view) => toggleLinePrefix(view, listLine, '- ')

// ----- alignment -----

// Aligned paragraphs are a fenced div: "::: center" (or "::: right"),
// the paragraphs, ":::" (Pandoc's syntax). Left is no fence at all.

function blockAround(state, from, to) {
  return alignBlocks(state.doc).filter((b) => b.open.from <= to && b.close.to >= from)
}

export function alignAt(state) {
  const sel = state.selection.main
  const b = blockAround(state, sel.from, sel.to)[0]
  return b ? b.align : 'left'
}

// paragraphAround widens from..to to whole paragraphs (blank lines between).
function paragraphAround(doc, from, to) {
  let a = doc.lineAt(from)
  let b = doc.lineAt(to)
  while (a.number > 1 && doc.line(a.number - 1).text.trim()) a = doc.line(a.number - 1)
  while (b.number < doc.lines && doc.line(b.number + 1).text.trim()) b = doc.line(b.number + 1)
  return [a, b]
}

export function setAlign(view, align) {
  const state = view.state
  const sel = state.selection.main
  const blocks = blockAround(state, sel.from, sel.to)
  const changes = []
  if (blocks.length) {
    for (const b of blocks) {
      if (align === 'left') {
        changes.push({ from: b.open.from, to: Math.min(b.open.to + 1, state.doc.length) })
        changes.push({ from: state.doc.line(b.close.number - 1).to, to: b.close.to })
      } else if (b.align !== align) {
        changes.push({ from: b.open.from, to: b.open.to, insert: `::: ${align}` })
      }
    }
  } else if (align !== 'left') {
    const [a, b] = paragraphAround(state.doc, sel.from, sel.to)
    changes.push({ from: a.from, insert: `::: ${align}\n` }, { from: b.to, insert: '\n:::' })
  }
  if (!changes.length) return true
  const cs = state.changes(changes)
  view.dispatch({ changes: cs, selection: state.selection.map(cs), scrollIntoView: true })
  return true
}

// ----- split scene -----

const footDefLine = /^\[\^([^\]\s]+)\]:/

// splitText cuts a scene's text at pos into the part that stays and the
// part that goes to a new scene. An aligned block cut in two is closed in
// the first part and opened again in the second, and each footnote's note
// goes with the part that refers to it.
export function splitText(state, pos) {
  const doc = state.doc
  let before = doc.sliceString(0, pos)
  let after = doc.sliceString(pos)
  const b = blockAround(state, pos, pos)[0]
  if (b && pos > b.open.to && pos <= doc.line(b.close.number - 1).to) {
    before += '\n:::'
    after = `::: ${b.align}\n` + after.replace(/^\n+/, '')
  }
  // Notes (a "[^1]: …" line and the lines after it up to a blank line).
  const notes = []
  const strip = (text) => {
    const out = []
    const ls = text.split('\n')
    for (let i = 0; i < ls.length; i++) {
      const m = footDefLine.exec(ls[i])
      if (!m) {
        out.push(ls[i])
        continue
      }
      const body = [ls[i]]
      while (i + 1 < ls.length && ls[i + 1].trim() && !footDefLine.test(ls[i + 1])) body.push(ls[++i])
      notes.push({ label: m[1], text: body.join('\n') })
    }
    return out.join('\n').replace(/\n{3,}/g, '\n\n')
  }
  before = strip(before)
  after = strip(after)
  const tidy = (text) => text.replace(/\s+$/, '')
  before = tidy(before)
  after = tidy(after.replace(/^\s*\n/, ''))
  for (const n of notes) {
    const ref = `[^${n.label}]`
    const inBefore = before.includes(ref)
    const inAfter = after.includes(ref)
    if (inBefore || !inAfter) before += `\n\n${n.text}`
    if (inAfter) after += `\n\n${n.text}`
  }
  return { before: before ? before + '\n' : '', after: after ? after + '\n' : '' }
}

export function insertFootnote(view) {
  const state = view.state
  const text = state.doc.toString()
  let n = 0
  for (const m of text.matchAll(/\[\^(\d+)\]/g)) n = Math.max(n, +m[1])
  n++
  const pos = state.selection.main.head
  const tail = text.endsWith('\n\n') ? '' : text.endsWith('\n') ? '\n' : '\n\n'
  const def = `${tail}[^${n}]: `
  const ref = `[^${n}]`
  view.dispatch({
    changes: [{ from: pos, insert: ref }, { from: state.doc.length, insert: def }],
    // The cursor goes to the note, ready to type it.
    selection: { anchor: state.doc.length + ref.length + def.length },
    scrollIntoView: true,
  })
  return true
}

export { undo, redo }

// ----- typing while marks are hidden -----

function closingRun(state, pos, back) {
  const { ranges } = state.field(hidden)
  let p = pos
  for (let i = 0; i < 6; i++) {
    const r = ranges.find((r) => r.kind === 'mark' && r.closing && (back ? r.to === p : r.from === p))
    if (!r) break
    p = back ? r.from : r.to
  }
  return p
}

// Typing just after bold text carries on in bold (the cursor is moved
// inside the closing **), and pending formatting wraps what is typed.
const typing = EditorView.inputHandler.of((view, from, to, text) => {
  const state = view.state
  if (from !== to || state.facet(marksMode) !== 'hidden') return false
  const want = state.field(pending, false)
  const now = activeAt(state, from)
  let pos = from
  let open = ''
  if (want && (want.bold !== now.bold || want.italic !== now.italic)) {
    const off = (now.bold && !want.bold) || (now.italic && !want.italic)
    if (off) {
      pos = closingRun(state, from, false)
      open = (want.bold ? '**' : '') + (want.italic ? '*' : '')
    } else {
      open = (want.bold && !now.bold ? '**' : '') + (want.italic && !now.italic ? '*' : '')
      pos = closingRun(state, from, true)
    }
  } else {
    pos = closingRun(state, from, true)
    if (pos === from) return false
  }
  const close = [...open].reverse().join('')
  view.dispatch({
    changes: { from: pos, insert: open + text + close },
    selection: { anchor: pos + open.length + text.length },
    userEvent: 'input.type',
    scrollIntoView: true,
  })
  return true
})

// ----- clipboard while marks are hidden -----

const OWN = 'text/x-idea-to-press'

function escapePlain(s) {
  return s
    .replace(/[\\*_~`[\]]/g, '\\$&')
    .replace(/^(\s*)(#|>|[-+](?= )|\d+(?=[.)] ))/gm, '$1\\$2')
}

// htmlToMarkdown keeps paragraphs, bold, italic and strikethrough from
// HTML on the clipboard (Word, web pages) and drops everything else.
export function htmlToMarkdown(html) {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const paras = []
  let runs = []
  const endPara = () => {
    if (runs.some((r) => r.text.trim())) paras.push(runs)
    runs = []
  }
  const BLOCK = /^(P|DIV|H[1-6]|LI|BLOCKQUOTE|TR|PRE|UL|OL|TABLE|SECTION|ARTICLE)$/
  const walk = (node, f) => {
    if (node.nodeType === 3) {
      runs.push({ text: node.nodeValue.replace(/\s+/g, ' '), ...f })
      return
    }
    if (node.nodeType !== 1) return
    const tag = node.tagName
    if (/^(STYLE|SCRIPT|HEAD|TITLE|META|XML)$/.test(tag) || tag.includes(':')) {
      if (tag.includes(':') && node.textContent) node.childNodes.forEach((c) => walk(c, f))
      return
    }
    if (tag === 'BR') {
      endPara()
      return
    }
    const st = node.getAttribute('style') || ''
    const g = {
      b: f.b || /^(B|STRONG)$/.test(tag) || /font-weight:\s*(bold|[6-9]00)/i.test(st),
      i: f.i || /^(I|EM)$/.test(tag) || /font-style:\s*italic/i.test(st),
      s: f.s || /^(S|STRIKE|DEL)$/.test(tag) || /line-through/i.test(st),
    }
    if (/font-weight:\s*(normal|[1-4]00)/i.test(st) && tag !== 'B' && tag !== 'STRONG') g.b = false
    const block = BLOCK.test(tag)
    if (block) endPara()
    node.childNodes.forEach((c) => walk(c, g))
    if (block) endPara()
  }
  walk(doc.body, { b: false, i: false, s: false })
  endPara()
  return paras.map((rs) => {
    // Merge runs with the same look, then put marks tight around the text.
    const merged = []
    for (const r of rs) {
      const last = merged[merged.length - 1]
      if (last && last.b === r.b && last.i === r.i && last.s === r.s) last.text += r.text
      else merged.push({ ...r })
    }
    return merged.map((r) => {
      const m = /^(\s*)(.*?)(\s*)$/s.exec(r.text)
      if (!m[2]) return r.text
      const mk = (r.s ? '~~' : '') + (r.b ? '**' : '') + (r.i ? '*' : '')
      return m[1] + mk + escapePlain(m[2]) + [...mk].reverse().join('') + m[3]
    }).join('').trim()
  }).join('\n\n')
}

// lastCopy is what this app last copied, so Paste from the toolbar or the
// Edit menu (which can only read plain text) can put the formatting back.
let lastCopy = null

// copiedMarkdown is the Markdown of a selection, with the marks of any bold,
// italic or struck-through text it starts or ends inside added around it,
// so copying part of a bold phrase gives bold text, as in Word.
function copiedMarkdown(state, r) {
  const tree = treeOf(state)
  let pre = ''
  let post = ''
  for (let n = tree.resolveInner(r.from, 1); n; n = n.parent) {
    if (!(n.name in INLINE)) continue
    const m = n.getChildren(INLINE[n.name])
    if (m.length >= 2 && m[0].to <= r.from && n.to > r.from) pre = state.sliceDoc(m[0].from, m[0].to) + pre
  }
  for (let n = tree.resolveInner(r.to, -1); n; n = n.parent) {
    if (!(n.name in INLINE)) continue
    const m = n.getChildren(INLINE[n.name])
    const last = m[m.length - 1]
    if (m.length >= 2 && last.from >= r.to && n.from < r.to) post += state.sliceDoc(last.from, last.to)
  }
  // A selection starting or ending inside styled text keeps the style.
  for (const s of findSpans(state.doc)) {
    if (s.open[1] <= r.from && r.from < s.close[0] && r.to > s.close[0]) pre = '[' + pre
    if (s.open[1] < r.to && r.to <= s.close[0] && r.from < s.open[1]) post += state.sliceDoc(s.close[0], s.close[1])
    if (s.open[1] <= r.from && r.to <= s.close[0]) {
      pre = '[' + pre
      post += state.sliceDoc(s.close[0], s.close[1])
    }
  }
  return pre + state.sliceDoc(r.from, r.to) + post
}

function copyOut(view, event, cut) {
  const state = view.state
  const ranges = state.selection.ranges.filter((r) => !r.empty)
  if (!ranges.length || !event.clipboardData) return false
  const md = ranges.map((r) => copiedMarkdown(state, r)).join('\n')
  const plain = ranges.map((r) => plainText(state, r.from, r.to)).join('\n')
  event.clipboardData.setData('text/plain', plain)
  event.clipboardData.setData(OWN, md)
  lastCopy = { plain, md }
  event.preventDefault()
  if (cut) {
    view.dispatch({ changes: ranges.map((r) => ({ from: r.from, to: r.to })), userEvent: 'delete.cut', scrollIntoView: true })
  }
  return true
}

const clipboard = EditorView.domEventHandlers({
  copy: (e, view) => view.state.facet(marksMode) !== 'shown' && copyOut(view, e, false),
  cut: (e, view) => view.state.facet(marksMode) !== 'shown' && copyOut(view, e, true),
  paste(e, view) {
    if (view.state.facet(marksMode) === 'shown' || !e.clipboardData) return false
    const own = e.clipboardData.getData(OWN)
    const html = e.clipboardData.getData('text/html')
    const plain = e.clipboardData.getData('text/plain')
    const text = own || (html ? htmlToMarkdown(html) : escapePlain(plain.replace(/\r\n?/g, '\n')))
    if (!text) return false
    e.preventDefault()
    view.dispatch(view.state.replaceSelection(text), { userEvent: 'input.paste', scrollIntoView: true })
    return true
  },
})

// ----- Cut, Copy, Paste from the toolbar and the Edit menu -----

// copyCmd copies (or cuts) the selection. It first asks the browser, which
// runs the copy handler above (formatting kept for pasting back in); where
// the browser refuses (a click in the native menu is not a click in the
// page), it puts the plain text on the clipboard itself.
export async function copyCmd(view, cut) {
  const ranges = view.state.selection.ranges.filter((r) => !r.empty)
  if (!ranges.length) return true
  view.focus()
  let done = false
  try {
    done = document.execCommand(cut ? 'cut' : 'copy')
  } catch (e) {
    done = false
  }
  if (done) return true
  const state = view.state
  const shown = state.facet(marksMode) === 'shown'
  const md = ranges.map((r) => (shown ? state.sliceDoc(r.from, r.to) : copiedMarkdown(state, r))).join('\n')
  const plain = shown ? md : ranges.map((r) => plainText(state, r.from, r.to)).join('\n')
  try {
    await ClipboardSetText(plain)
  } catch (e) {
    await navigator.clipboard.writeText(plain)
  }
  lastCopy = { plain, md }
  if (cut) {
    view.dispatch({ changes: ranges.map((r) => ({ from: r.from, to: r.to })), userEvent: 'delete.cut', scrollIntoView: true })
  }
  return true
}

// readClipboard returns the clipboard's text ('' if it cannot be read).
export async function readClipboard() {
  try {
    return (await ClipboardGetText()) || ''
  } catch (e) {
    try {
      return await navigator.clipboard.readText()
    } catch (e2) {
      return ''
    }
  }
}

// pasteCmd pastes the clipboard's text at the selection, as typing would:
// with marks hidden, stars and underscores stay text; what this app copied
// keeps its formatting.
export async function pasteCmd(view) {
  let text = (await readClipboard()).replace(/\r\n?/g, '\n')
  if (!text) return true
  if (lastCopy && text === lastCopy.plain.replace(/\r\n?/g, '\n')) text = lastCopy.md
  else if (view.state.facet(marksMode) !== 'shown') text = escapePlain(text)
  view.dispatch(view.state.replaceSelection(text), { userEvent: 'input.paste', scrollIntoView: true })
  view.focus()
  return true
}

export { selectAll }

// formatting is the keymap, typing rules and clipboard handling. Its keys
// come before CodeMirror's own (Ctrl+I there selects the parent node).
// undoOrJoin undoes, and when there is nothing left to undo calls
// onEmpty (the editor uses it to join a scene that was just split back
// onto the one before).
export function undoOrJoin(view, onEmpty) {
  if (undoDepth(view.state) > 0) return undo(view)
  onEmpty?.()
  return true
}

// formatting: hooks.split(before, after) splits the scene at the cursor
// (Ctrl+Enter); hooks.undoEmpty() is called by Ctrl+Z with nothing to undo.
export function formatting(hooks) {
  const split = (view) => {
    const { before, after } = splitText(view.state, view.state.selection.main.head)
    hooks.split(before, after)
    return true
  }
  return [
    pending,
    typing,
    clipboard,
    Prec.high(keymap.of([
      { key: 'Mod-b', run: (v) => toggleInline(v, BOLD) },
      { key: 'Mod-i', run: (v) => toggleInline(v, ITALIC) },
      { key: 'Mod-l', run: (v) => setAlign(v, 'left') },
      { key: 'Mod-e', run: (v) => setAlign(v, 'center') },
      { key: 'Mod-r', run: (v) => setAlign(v, 'right') },
      { key: 'Mod-Enter', run: split },
      { key: 'Mod-z', run: (v) => undoOrJoin(v, hooks.undoEmpty) },
    ])),
  ]
}
