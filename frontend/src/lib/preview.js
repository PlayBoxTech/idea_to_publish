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

export function markdownToHtml(md) {
  const out = []
  let align = ''
  // A % note line stands on its own, even inside a paragraph.
  const text0 = md.replace(/\r\n?/g, '\n').replace(/^([ \t]*%.*)$/gm, '\n$1\n')
  for (const block of text0.split(/\n{2,}/)) {
    let lines = block.split('\n')
    const open = /^:::\s*\{?\s*\.?(center|centre|right|left)\s*\}?\s*$/i.exec(lines[0])
    if (open) {
      align = open[1].toLowerCase().startsWith('cent') ? 'center' : open[1].toLowerCase()
      lines = lines.slice(1)
    }
    let closes = false
    if (lines.length && /^:{3,}\s*$/.test(lines[lines.length - 1])) {
      closes = true
      lines = lines.slice(0, -1)
    }
    const text = lines.join('\n').trim()
    const style = align && align !== 'left' ? ` style="text-align:${align}"` : ''
    if (!text) {
      // nothing
    } else if (/^%/.test(text)) {
      out.push(`<p class="noteline">${inline(text)}</p>`)
    } else if (/^(\*\s*){3,}$|^(-\s*){3,}$|^(_\s*){3,}$/.test(text)) {
      out.push(`<p class="break">* * *</p>`)
    } else if (/^\[\^[^\]\s]+\]:/.test(text)) {
      out.push(`<p class="note"${style}>${inline(text.replace(/^\[\^([^\]\s]+)\]:\s*/, '<<$1>> ')).replace(/&lt;&lt;(.+?)&gt;&gt;/, '<sup>$1</sup>')}</p>`)
    } else if (/^>/.test(text)) {
      out.push(`<blockquote${style}>${inline(text.replace(/^>\s?/gm, ''))}</blockquote>`)
    } else if (/^[-+*] /.test(text)) {
      out.push(`<ul${style}>${text.split(/\n(?=[-+*] )/).map((li) => `<li>${inline(li.replace(/^[-+*] /, ''))}</li>`).join('')}</ul>`)
    } else {
      out.push(`<p${style}>${inline(text)}</p>`)
    }
    if (closes) align = ''
  }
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
