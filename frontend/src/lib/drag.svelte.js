// Drag and drop in the sidebar tree, done with pointer events rather than the
// browser's built-in drag and drop, so it behaves the same in WebView2
// (Windows), WebKitGTK (Linux) and WebKit (macOS), and Wails' file dropping
// stays out of the way.
//
// TreeNode calls beginDrag on pointerdown. The drag starts once the pointer
// has moved a few pixels (so clicks and double-clicks still work). Rows are
// found under the pointer by their data-id; the rules are in tree.js.

import { dropZones, zoneAt, dropTarget, isNoop } from './tree.js'

// Read by TreeNode (markers) and App (the label that follows the pointer).
export const drag = $state({
  active: false,
  id: 0,
  kind: '',
  title: '',
  x: 0,
  y: 0,
  overId: 0, // row under the pointer that would take the drop
  zone: '', // 'before' | 'after' | 'inside'
  show: '', // marker: 'before' | 'after' | 'after-all' | 'inside'
  target: null, // { parentId, index } for MoveNodeTo
})

const THRESHOLD = 5 // pixels to move before a press becomes a drag
const EDGE = 36 // pixels from the sidebar's top or bottom that scroll it

let pending = null // { node, actions, x0, y0, scroller }
let raf = 0

export function beginDrag(e, node, actions) {
  if (pending) return
  pending = {
    node,
    actions,
    x0: e.clientX,
    y0: e.clientY,
    scroller: e.currentTarget.closest('aside'),
  }
  window.addEventListener('pointermove', onMove)
  window.addEventListener('pointerup', onUp)
  window.addEventListener('pointercancel', cancel)
  window.addEventListener('keydown', onKey, true)
  window.addEventListener('blur', cancel)
}

function onMove(e) {
  if (!pending) return
  if (!drag.active) {
    if (Math.hypot(e.clientX - pending.x0, e.clientY - pending.y0) < THRESHOLD) return
    drag.active = true
    drag.id = pending.node.id
    drag.kind = pending.node.kind
    drag.title = pending.node.title || '(untitled)'
    document.body.classList.add('tree-dragging')
  }
  drag.x = e.clientX
  drag.y = e.clientY
  locate()
  cancelAnimationFrame(raf)
  raf = requestAnimationFrame(autoscroll)
}

// locate works out the drop under the pointer.
function locate() {
  const t = targetAt()
  drag.overId = t ? t.overId : 0
  drag.zone = t ? t.zone : ''
  drag.show = t ? t.show : ''
  drag.target = t ? { parentId: t.parentId, index: t.index } : null
  document.body.classList.toggle('tree-nodrop', !t)
}

function targetAt() {
  const el = document.elementFromPoint(drag.x, drag.y)
  const row = el && el.closest('.row[data-id]')
  if (!row) return null
  const overId = Number(row.dataset.id)
  const tree = pending.actions.tree()
  const zones = dropZones(tree, drag.id, overId)
  if (!zones.length) return null
  const r = row.getBoundingClientRect()
  const zone = zoneAt(zones, (drag.y - r.top) / r.height)
  const t = dropTarget(tree, drag.id, overId, zone, row.dataset.open === 'true')
  if (!t || isNoop(tree, drag.id, t)) return null
  return { ...t, overId, zone }
}

// autoscroll scrolls the sidebar while the pointer is near its top or bottom.
function autoscroll() {
  const sc = pending && pending.scroller
  if (!sc || !drag.active) return
  const r = sc.getBoundingClientRect()
  let dy = 0
  if (drag.y < r.top + EDGE) dy = -Math.ceil((r.top + EDGE - drag.y) / 3)
  else if (drag.y > r.bottom - EDGE) dy = Math.ceil((drag.y - (r.bottom - EDGE)) / 3)
  if (!dy) return
  const before = sc.scrollTop
  sc.scrollTop += dy
  if (sc.scrollTop === before) return // already at the end
  locate()
  raf = requestAnimationFrame(autoscroll)
}

function onUp() {
  const was = drag.active
  const target = drag.target
  const id = drag.id
  const actions = pending && pending.actions
  finish()
  if (!was) return // a plain click: leave it alone
  // The click that follows this pointerup must not select another row.
  window.addEventListener('click', swallow, true)
  setTimeout(() => window.removeEventListener('click', swallow, true), 0)
  if (target && actions) actions.moveTo(id, target.parentId, target.index)
}

function swallow(e) {
  e.stopPropagation()
  e.preventDefault()
}

function onKey(e) {
  if (e.key === 'Escape' && drag.active) {
    e.preventDefault()
    e.stopPropagation()
    cancel()
  }
}

function cancel() {
  finish()
}

function finish() {
  cancelAnimationFrame(raf)
  pending = null
  window.removeEventListener('pointermove', onMove)
  window.removeEventListener('pointerup', onUp)
  window.removeEventListener('pointercancel', cancel)
  window.removeEventListener('keydown', onKey, true)
  window.removeEventListener('blur', cancel)
  document.body.classList.remove('tree-dragging', 'tree-nodrop')
  Object.assign(drag, {
    active: false, id: 0, kind: '', title: '', overId: 0, zone: '', show: '', target: null,
  })
}
