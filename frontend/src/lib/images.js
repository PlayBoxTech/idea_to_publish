// Shows each picture in a scene right under its Markdown line,
// ![](images/name.png), the way Obsidian does. The Markdown stays as it
// is; the picture is only shown. The Go side serves /images/<name> from
// the open book (images.go).
import { EditorView, Decoration, WidgetType } from '@codemirror/view'
import { StateField, RangeSetBuilder } from '@codemirror/state'

const imageRef = /!\[([^\]]*)\]\((images\/[^)\s]+)\)/g

class ImageWidget extends WidgetType {
  constructor(src, alt) {
    super()
    this.src = src
    this.alt = alt
  }
  eq(other) { return other.src === this.src && other.alt === this.alt }
  toDOM() {
    const box = document.createElement('div')
    box.className = 'cm-picture'
    const img = document.createElement('img')
    img.src = '/' + this.src
    img.alt = this.alt
    img.draggable = false
    img.onerror = () => {
      box.textContent = `Picture not found: ${decodeURI(this.src.slice('images/'.length))}`
      box.classList.add('cm-picture-missing')
    }
    box.appendChild(img)
    return box
  }
  // A click on the picture puts the cursor on its line.
  ignoreEvent() { return false }
}

function build(doc) {
  const b = new RangeSetBuilder()
  for (let n = 1; n <= doc.lines; n++) {
    const line = doc.line(n)
    if (!line.text.includes('](images/')) continue
    for (const m of line.text.matchAll(imageRef)) {
      b.add(line.to, line.to, Decoration.widget({
        widget: new ImageWidget(m[2], m[1]), block: true, side: 1,
      }))
    }
  }
  return b.finish()
}

// Block widgets must come from a state field, not a view plugin.
const pictures = StateField.define({
  create: (state) => build(state.doc),
  update: (deco, tr) => (tr.docChanged ? build(tr.state.doc) : deco),
  provide: (f) => EditorView.decorations.from(f),
})

const look = EditorView.theme({
  '.cm-picture': { padding: '6px 0 12px' },
  '.cm-picture img': {
    display: 'block', maxWidth: '100%', maxHeight: '420px',
    borderRadius: '3px', boxShadow: '0 1px 4px rgba(0,0,0,.25)',
  },
  '.cm-picture-missing': { color: 'var(--text-dim)', fontStyle: 'italic', fontSize: '14px' },
})

export const showPictures = [pictures, look]
