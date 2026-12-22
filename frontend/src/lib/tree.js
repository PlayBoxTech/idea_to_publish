// Helpers for the book tree returned by the Go side.

export const KIND_LABEL = { part: 'Part', chapter: 'Chapter', scene: 'Scene', front: 'Front Matter', back: 'Back Matter', page: 'Page' }

// The kind a node's "add" button creates inside it, if any.
export const CHILD_KIND = { part: 'chapter', chapter: 'scene', front: 'page', back: 'page' }

// Front Matter and Back Matter: one of each in every book, first and last,
// holding pages. They can't be renamed, moved or deleted.
export const isMatter = (kind) => kind === 'front' || kind === 'back'

// Scenes and pages have text of their own, written in the editor.
export const holdsText = (kind) => kind === 'scene' || kind === 'page'

// find returns { node, parent, siblings, index } for id, or null.
export function find(tree, id, parent = null) {
  for (let i = 0; i < tree.length; i++) {
    const n = tree[i]
    if (n.id === id) return { node: n, parent, siblings: tree, index: i }
    const r = find(n.children || [], id, n)
    if (r) return r
  }
  return null
}

// ----- drag and drop -----

// The parents each kind may sit under ('' = top level). Same rules as
// allowedParent in internal/store; the Go side checks them again on a move.
const PARENTS = { part: [''], chapter: ['', 'part'], scene: ['chapter'], page: ['front', 'back'] }

export function canSit(kind, parentKind) {
  return (PARENTS[kind] || []).includes(parentKind || '')
}

function contains(node, id) {
  return (node.children || []).some((c) => c.id === id || contains(c, id))
}

// dropZones lists where on the row of overId the node dragId may be dropped:
// 'before' / 'after' (beside it) and 'inside' (into it, at the end).
export function dropZones(tree, dragId, overId) {
  const d = find(tree, dragId)
  const o = find(tree, overId)
  if (!d || !o || dragId === overId || contains(d.node, overId) || isMatter(d.node.kind)) return []
  const zones = []
  if (canSit(d.node.kind, o.parent ? o.parent.kind : '')) {
    // Nothing goes above Front Matter or below Back Matter.
    if (o.node.kind !== 'front') zones.push('before')
    if (o.node.kind !== 'back') zones.push('after')
  }
  // Dropping into its own parent would only move it to the end: not offered.
  if (canSit(d.node.kind, o.node.kind) && !(d.parent && d.parent.id === overId)) zones.push('inside')
  return zones
}

// zoneAt picks the zone from how far down the row the pointer is (0 to 1).
export function zoneAt(zones, f) {
  const before = zones.includes('before')
  const after = zones.includes('after')
  const inside = zones.includes('inside')
  if (before && after && inside) return f < 1 / 3 ? 'before' : f > 2 / 3 ? 'after' : 'inside'
  if (before && after) return f < 0.5 ? 'before' : 'after'
  if (inside && (before || after)) return f < 0.5 ? (before ? 'before' : 'inside') : (after ? 'after' : 'inside')
  if (before || after) return before ? 'before' : 'after'
  return inside ? 'inside' : ''
}

// dropTarget turns a zone into a move: { parentId, index, show }. index counts
// the new siblings without the dragged node (as Book.MoveTo does); -1 = at the
// end. show says where to draw the marker: 'before', 'after' (under the row),
// 'first-inside' (under the row, one level in),
// 'after-all' (under the row and everything open inside it) or 'inside'.
// overOpen: the row's children are showing.
export function dropTarget(tree, dragId, overId, zone, overOpen) {
  const d = find(tree, dragId)
  const o = find(tree, overId)
  if (!d || !o || !zone) return null
  if (zone === 'inside') return { parentId: overId, index: -1, show: 'inside' }
  const openKids = overOpen && o.node.children && o.node.children.length > 0
  if (zone === 'after' && openKids) {
    // Just under an open row reads as "first inside it" where that is allowed.
    if (canSit(d.node.kind, o.node.kind)) return { parentId: overId, index: 0, show: 'first-inside' }
  }
  const sibs = o.siblings.filter((n) => n.id !== dragId)
  const index = sibs.findIndex((n) => n.id === overId) + (zone === 'after' ? 1 : 0)
  const show = zone === 'after' && openKids ? 'after-all' : zone
  return { parentId: o.parent ? o.parent.id : 0, index, show }
}

// isNoop reports whether the move would leave the node where it is.
export function isNoop(tree, dragId, t) {
  const d = find(tree, dragId)
  if (!d || t.parentId !== (d.parent ? d.parent.id : 0)) return false
  const index = t.index === -1 ? d.siblings.length - 1 : t.index
  return index === d.index
}

export function countKinds(tree, acc = { part: 0, chapter: 0, scene: 0 }) {
  for (const n of tree) {
    acc[n.kind]++
    countKinds(n.children || [], acc)
  }
  return acc
}

// totalWords is the story's word count: pages in Front Matter and Back
// Matter are not counted.
export function totalWords(tree) {
  return tree.reduce((s, n) => s + (isMatter(n.kind) ? 0 : n.words || 0), 0)
}

export function fmt(n) {
  return (n || 0).toLocaleString()
}
