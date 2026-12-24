// Lets the app ask the open scene editor (and any notes being written) to
// write pending text before the book is closed or another book is opened.
const flushFns = new Set()

export function registerFlush(fn) {
  flushFns.add(fn)
  return () => flushFns.delete(fn)
}

export async function flushEditor() {
  await Promise.all([...flushFns].map((fn) => fn()))
}

// A scene opened with the mouse (or a new one) takes the keyboard focus so
// the writer can type at once. One reached with the arrow keys in the
// sidebar does not: the focus stays in the sidebar, as in a Windows tree
// view, until Enter moves it into the editor.
let noFocusId = 0
let focusFn = null

// keepFocusFor stops the editor taking the focus when it opens scene id.
export function keepFocusFor(id) {
  noFocusId = id
}

// takesFocus is asked by the editor once a scene has loaded.
export function takesFocus(id) {
  const take = id !== noFocusId
  noFocusId = 0
  return take
}

export function registerFocus(fn) {
  focusFn = fn
  return () => { if (focusFn === fn) focusFn = null }
}

// focusEditor moves the keyboard focus into the open scene.
export function focusEditor() {
  focusFn?.()
}

// Edit commands (the Edit menu, and Ctrl+Z / Ctrl+Y when the focus is not
// in the text) are run by the open scene editor.
let editFn = null

export function registerEdit(fn) {
  editFn = fn
  return () => { if (editFn === fn) editFn = null }
}

// editCommand runs 'undo', 'redo', 'cut', 'copy', 'paste' or 'selectAll'
// in the open scene; false if no scene is open. 'state' returns what is
// possible there now: { selection, undo, redo }.
export function editCommand(cmd) {
  if (!editFn) return false
  return editFn(cmd) ?? true
}

// editChanged is called by the editor when what Cut, Copy, Undo or Redo can
// do has changed (the app greys out the Edit menu's items to match).
let editListener = null

export function onEditChanged(fn) {
  editListener = fn
}

export function editChanged() {
  editListener?.()
}

// Check Spelling works on the open scene through the editor, so its
// changes are ordinary edits (Ctrl+Z takes them back, versions and
// autosave work as usual). The editor registers:
//   id()                 the scene or page it shows (0 while loading)
//   text()               its Markdown
//   mark()               where the highlighted word is now, or null
//   cursor()             where the cursor (or the selection's start) is
//   show(from, to)       highlight and select a word, scrolled into view
//   replace(from, to, s) change text (one undo step)
//   clear()              take the highlight away
let spellApi = null
const loadWaiters = new Set()

export function registerSpell(api) {
  spellApi = api
  return () => { if (spellApi === api) spellApi = null }
}

export function spellEditor() {
  return spellApi
}

// sceneLoaded is called by the editor once scene id is ready.
export function sceneLoaded(id) {
  for (const w of [...loadWaiters]) w(id)
}

// waitForScene resolves true once the editor shows scene id, or false
// after a few seconds (it couldn't be opened).
export function waitForScene(id, ms = 5000) {
  if (spellApi && spellApi.id() === id) return Promise.resolve(true)
  return new Promise((resolve) => {
    const done = (ok) => {
      loadWaiters.delete(w)
      clearTimeout(t)
      resolve(ok)
    }
    const w = (loaded) => loaded === id && done(true)
    const t = setTimeout(() => done(false), ms)
    loadWaiters.add(w)
  })
}
