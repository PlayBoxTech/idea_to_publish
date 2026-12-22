// Which parts and chapters are open in the sidebar. Kept here rather than in
// each TreeNode so the keyboard code in App can read and change it, and saved
// in the book file (SetClosedNodes) so a book opens the way it was left.

import { SvelteSet } from 'svelte/reactivity'

// Ids of the closed rows. Everything else is open.
const closed = new SvelteSet()
let save = null // (ids) => Promise, set by initTreeView

// initTreeView starts over for a newly opened book.
export function initTreeView(ids, saveFn) {
  closed.clear()
  for (const id of ids || []) closed.add(id)
  save = saveFn
}

export function isOpen(id) {
  return !closed.has(id)
}

// setOpen opens or closes a row and saves the change at once (so nothing
// waits on a timer while another book is opened).
export function setOpen(id, open) {
  if (open === isOpen(id)) return
  if (open) closed.delete(id)
  else closed.add(id)
  save?.([...closed])
}

// visibleRows lists the rows shown in the sidebar, top to bottom, as
// { node, parent, depth }: closed rows hide everything inside them.
export function visibleRows(tree, parent = null, depth = 0, out = []) {
  for (const node of tree) {
    out.push({ node, parent, depth })
    if (node.children && node.children.length && isOpen(node.id)) {
      visibleRows(node.children, node, depth + 1, out)
    }
  }
  return out
}

// A row asked to show its rename box (from F2 or the right-click menu); the
// row with this id starts renaming and sets it back to 0.
export const renameRequest = $state({ id: 0 })
