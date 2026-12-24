// Turns a scene's Markdown into simple HTML for reading a saved version
// (paragraphs, bold, italic, strikethrough, quotes, list items, aligned
// blocks, scene breaks, footnotes, pictures, character fonts), and into plain text for
// comparing versions. Only the Markdown the editor writes is handled.

const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

function inline(s) {
  const escapes = []
  s = s.replace(/\\([\\*_~`[\]#>+\-.!])/g, (_, c) => `\u0000${escapes.push(c) - 1}\u0000`)
  s = esc(s)
  s = s.replace(/!\[[^\]]*\]\(images\/([^)\s]+)\)/g, (_, n) => `<img src="/images/${n}" alt="">`)
  s = s.replace(/\[([^[\]\n]*)\]\{\.([A-Za-z0-9_-]+)\}/g, '<span class="cm-ts-$2">$1</span>')
  s = s.replace(/\*\*(.+?)\*\*|__(.+?)__/g, (_, a, b) => `<strong>${a ?? b}</strong>`)
  s = s.replace(/\*(.+?)\*|\b_(.+?)_\b/g, (_, a, b) => `<em>${a ?? b}</em>`)
  s = s.replace(/~~(.+?)~~/g, '<s>$1</s>')
  s = s.replace(/\[\^([^\]\s]+)\]/g, '<sup>$1</sup>')
  s = s.replace(/\\\n/g, '<br>').replace(/\n/g, ' ')
  return s.replace(/\u0000(\d+)\u0000/g, (_, i) => esc(escapes[+i]))
}

// carryMarks closes bold, italic and strikethrough at the end of each line
// and opens them again on the next, so formatting running over several
// lines is kept when each line becomes its own paragraph.
function carryMarks(text) {
  const marks = [] // { at, mark, ends }: the pairs found, in reading order
  const open = []
  for (const m of text.matchAll(/\\[^]|\n[ \t]*\n|\*\*|\*|~~/g)) {
    if (m[0][0] === '\\') continue
    if (m[0][0] === '\n') { // a blank line: nothing runs past it
      open.length = 0
      continue
    }
    const before = text[m.index - 1] ?? '\n'
    const after = text[m.index + m[0].length] ?? '\n'
    const i = open.findLastIndex((o) => o.mark === m[0])
    if (i >= 0 && /\S/.test(before)) {
      // "***" opens bold and italic together: whichever ends first is the
      // inner one.
      const inner = open[i + 1]
      if (inner && inner.at === open[i].at + m[0].length) {
        [open[i].mark, inner.mark] = [inner.mark, open[i].mark]
        inner.at = open[i].at + open[i].mark.length
        marks.push(inner, { at: m.index, mark: m[0], ends: true })
        open.length = i + 1
        continue
      }
      marks.push(open[i], { at: m.index, mark: m[0], ends: true })
      open.length = i
    } else if (/\S/.test(after)) {
      open.push({ at: m.index, mark: m[0] })
    }
  }
  marks.sort((x, y) => x.at - y.at)
  const on = []
  let next = 0
  let pos = 0
  return text.split('\n').map((line) => {
    // Formatting goes after a quote's or list item's own mark.
    const lead = /^(?:\s*>)*\s*(?:[-+*] )?/.exec(line)[0]
    const start = on.join('')
    for (; next < marks.length && marks[next].at <= pos + line.length; next++) {
      if (marks[next].ends) on.splice(on.lastIndexOf(marks[next].mark), 1)
      else on.push(marks[next].mark)
    }
    pos += line.length + 1
    return line === lead ? line : lead + start + line.slice(lead.length) + [...on].reverse().join('')
  }).join('\n')
}

const fenceOpen = /^:::+\s*\{?\s*\.?(center|centre|right|left)\s*\}?\s*$/i
const fenceClose = /^:{3,}\s*$/
const sceneBreak = /^((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$/

// markdownToHtml: every line is its own paragraph, as in the editor and the
// ePub (internal/epub/lines.go). A line ending in "\" (Word's Shift+Enter)
// is a line break inside its paragraph.
export function markdownToHtml(md) {
  const out = []
  let align = ''
  let group = null // the quote or list being filled: { tag, items, style }
  const endGroup = () => {
    if (group) out.push(`<${group.tag}${group.style}>${group.items.join('')}</${group.tag}>`)
    group = null
  }
  const add = (tag, style, item) => {
    if (group?.tag !== tag) {
      endGroup()
      group = { tag, style, items: [] }
    }
    group.items.push(item)
  }

  const lines = carryMarks(md.replace(/\r\n?/g, '\n').replace(/[ \t]+$/gm, '')).split('\n')
  for (let i = 0; i < lines.length; i++) {
    let text = lines[i].trim()
    const style = align && align !== 'left' ? ` style="text-align:${align}"` : ''
    const fence = fenceOpen.exec(text)
    if (!text) {
      endGroup()
    } else if (/^%/.test(text)) {
      endGroup()
      out.push(`<p class="noteline">${inline(text)}</p>`)
    } else if (fence) {
      endGroup()
      align = fence[1].toLowerCase().replace('centre', 'center')
    } else if (fenceClose.test(text)) {
      endGroup()
      align = ''
    } else if (sceneBreak.test(text)) {
      endGroup()
      out.push(`<p class="break">* * *</p>`)
    } else {
      const quote = /^>/.test(text)
      // A "\" that isn't itself escaped joins the next line on.
      while (/(^|[^\\])(\\\\)*\\$/.test(text) && lines[i + 1]?.trim()) {
        const more = lines[++i].trim()
        text += '\n' + (quote ? more.replace(/^>\s?/, '') : more)
      }
      const note = /^\[\^([^\]\s]+)\]:\s*/.exec(text)
      if (note) {
        endGroup()
        out.push(`<p class="note"${style}><sup>${esc(note[1])}</sup> ${inline(text.slice(note[0].length))}</p>`)
      } else if (quote) {
        text = text.replace(/^>\s?/, '')
        if (text) add('blockquote', style, `<p>${inline(text)}</p>`)
      } else if (/^[-+*] /.test(text)) {
        add('ul', style, `<li>${inline(text.slice(2))}</li>`)
      } else {
        endGroup()
        out.push(`<p${style}>${inline(text)}</p>`)
      }
    }
  }
  endGroup()
  return out.join('\n')
}

// markdownToPlain is the text a reader sees, paragraphs a blank line apart.
export function markdownToPlain(md) {
  return md.replace(/\r\n?/g, '\n')
    .replace(/^:{3,}.*$\n?/gm, '')
    .replace(/!\[[^\]]*\]\(([^)]*)\)/g, '[picture]')
    .replace(/\[([^[\]\n]*)\]\{\.[A-Za-z0-9_-]+\}/g, '$1')
    .replace(/^\s{0,3}>\s?/gm, '')
    .replace(/^\s{0,3}[-+*] /gm, '• ')
    .replace(/(\*\*|__|~~)(.+?)\1/g, '$2')
    .replace(/\*(.+?)\*/g, '$1')
    .replace(/\\([\\*_~`[\]#>+\-.!])/g, '$1')
    .replace(/\\\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim()
}
