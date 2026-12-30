<script>
  // Tools → Check Spelling (F7): goes through the book's text in the
  // sidebar's order (Front Matter pages, the scenes, Back Matter pages),
  // starting at the cursor and wrapping round to where it started. Each
  // unknown word is opened in the editor and highlighted; the window
  // floats in a corner so the text stays in view and can be edited.
  //
  // Every change is made in the editor (editorbus.js: spellEditor), so it
  // is an ordinary edit: Ctrl+Z takes it back, and versions and autosave
  // work as usual.
  import { onMount, onDestroy, tick } from 'svelte'
  import { SceneText } from '../../wailsjs/go/main/App'
  import { findWords, context, load, isKnown, suggest, ignoreWord, addWord } from './spelling.js'
  import { spellEditor, waitForScene } from './editorbus.js'
  import { holdsText } from './tree.js'

  // tree: the book's tree. bookPath: the open book (Ignore All lasts
  // until it is closed). selectedId: the sidebar's selection, where the
  // check starts when no scene is open. open(id): select scene id in the
  // sidebar without moving the keyboard focus to it. lang, langName: the
  // language to check in. ondictionaries: open Tools → Dictionaries.
  // onchecked(lang): the check has started in that language.
  let { tree, bookPath, selectedId, lang, langName, open, ondictionaries, onchecked, onclose, onerror } = $props()

  let phase = $state('loading') // loading, missing, searching, word, done
  let gone = false // the window was closed
  let cur = $state(null) // the word shown: { id, from, to, word, where, ctx }
  let suggestions = $state([])
  let changeTo = $state('')
  let found = $state(0) // words stopped at
  let changes = $state(0)
  let start = null // { id, pos }: where the check began, and ends
  let wrapped = false // gone past the last item back to the first
  const changeAll = new Map() // word → its replacement, for Change All
  let changeBox = $state()

  // textItems lists the scenes and pages in sidebar order, with where they
  // are ("Chapter 2 › Scene 3").
  function textItems(nodes = tree, path = [], out = []) {
    for (const n of nodes) {
      const here = [...path, n.title]
      if (holdsText(n.kind)) out.push({ id: n.id, where: here.join(' › ') })
      textItems(n.children || [], here, out)
    }
    return out
  }

  // allIds lists every node in sidebar order, for starting after a
  // selected chapter or part.
  function allIds(nodes = tree, out = []) {
    for (const n of nodes) {
      out.push(n.id)
      allIds(n.children || [], out)
    }
    return out
  }

  onMount(async () => {
    try {
      const ok = await load(bookPath, lang)
      if (gone) return
      if (!ok) {
        phase = 'missing'
        return
      }
      onchecked?.(lang)
    } catch (e) {
      if (gone) return
      onerror?.(`Could not load the dictionary: ${e}`)
      onclose?.()
      return
    }
    const list = textItems()
    if (!list.length) return finish()
    const ed = spellEditor()
    if (ed && ed.id() && list.some((i) => i.id === ed.id())) {
      start = { id: ed.id(), pos: ed.cursor() }
    } else {
      // The first scene or page at or after the selected row.
      const ids = allIds()
      const at = Math.max(0, ids.indexOf(selectedId))
      const textIds = new Set(list.map((i) => i.id))
      start = { id: ids.slice(at).find((id) => textIds.has(id)) ?? list[0].id, pos: 0 }
    }
    next(start.id, start.pos)
  })

  onDestroy(() => {
    gone = true
    spellEditor()?.clear()
  })

  // openItem makes the editor show item id (if it doesn't already).
  async function openItem(id) {
    if (spellEditor()?.id() === id) return true
    open(id)
    return waitForScene(id)
  }

  // scanItem looks through one item from pos (words ending after it) up to
  // limit (words ending by it). It returns the first unknown word, or
  // null. Words marked for Change All are changed on the way.
  async function scanItem(item, pos, limit) {
    const ed = spellEditor()
    const live = ed && ed.id() === item.id
    const text = live ? ed.text() : await SceneText(item.id)
    for (const w of findWords(text)) {
      if (w.to <= pos) continue
      if (w.to > limit) break
      const repl = changeAll.get(w.word)
      if (repl === undefined && isKnown(w.word)) continue
      if (!(await openItem(item.id))) throw new Error(`could not open “${item.where}”`)
      const e = spellEditor()
      if (e.text() !== text) return scanItem(item, w.from, limit) // changed while opening: look again
      if (repl !== undefined) {
        e.replace(w.from, w.to, repl)
        changes++
        const shift = repl.length - w.word.length
        return scanItem(item, w.from + repl.length, limit === Infinity ? Infinity : limit + shift)
      }
      return { ...w, id: item.id, where: item.where, ctx: context(text, w.from, w.to) }
    }
    return null
  }

  // next goes on from position pos in item id to the next unknown word,
  // or finishes once back where the check began.
  async function next(id, pos) {
    if (gone) return
    phase = 'searching'
    cur = null
    try {
      const list = textItems()
      let i = list.findIndex((x) => x.id === id)
      if (i < 0) { i = 0; pos = 0 } // deleted meanwhile
      for (let n = 0; n <= list.length + 1; n++) {
        const item = list[i]
        const last = wrapped && item.id === start.id
        const hit = await scanItem(item, pos, last ? start.pos : Infinity)
        if (hit) return show(hit)
        if (last) break
        pos = 0
        if (++i >= list.length) {
          if (wrapped) break // the starting item was deleted
          wrapped = true
          i = 0
        }
      }
      finish()
    } catch (e) {
      onerror?.(`Spelling check stopped: ${e.message || e}`)
      close()
    }
  }

  async function show(hit) {
    spellEditor().show(hit.from, hit.to)
    cur = hit
    found++
    suggestions = suggest(hit.word)
    changeTo = suggestions[0] ?? hit.word
    phase = 'word'
    await tick()
    changeBox?.focus()
    changeBox?.select()
  }

  function finish() {
    spellEditor()?.clear()
    phase = 'done'
  }

  // here finds the shown word now: the author may have typed in the text,
  // or opened another scene, since it was shown. Returns { id, from, to,
  // word } while it is still highlighted, or { id, pos } to go on from.
  function here() {
    const ed = spellEditor()
    if (!ed || !ed.id()) return { id: cur.id, pos: cur.to }
    if (ed.id() !== cur.id) return { id: ed.id(), pos: ed.cursor() }
    const m = ed.mark()
    if (!m) return { id: cur.id, pos: ed.cursor() }
    return { id: cur.id, from: m.from, to: m.to, word: ed.text().slice(m.from, m.to) }
  }

  const busy = $derived(phase !== 'word')

  function ignore() {
    const h = here()
    next(h.id, h.to ?? h.pos)
  }

  // After a word becomes known (Ignore All, Add to …), look again from it:
  // it is skipped now, and so is the rest of it in the book.
  function again() {
    const h = here()
    next(h.id, h.from ?? h.pos)
  }

  function ignoreAll() {
    ignoreWord(cur.word)
    again()
  }

  async function add(toBook) {
    try {
      await addWord(cur.word, toBook)
    } catch (e) {
      onerror?.(`Could not add “${cur.word}”: ${e}`)
      return
    }
    again()
  }

  function change(all) {
    const to = changeTo.trim()
    if (!to || busy) return
    const h = here()
    if (h.word !== cur.word) return next(h.id, h.from ?? h.pos) // the word was edited: look again
    if (all && to !== cur.word) changeAll.set(cur.word, to)
    if (to !== cur.word) {
      spellEditor().replace(h.from, h.to, to)
      changes++
    }
    next(h.id, h.from + to.length)
  }

  function close() {
    spellEditor()?.clear()
    onclose?.()
  }

  function key(e) {
    if (e.key === 'Escape' && !document.querySelector('.backdrop')) {
      e.preventDefault()
      close()
    }
  }
</script>

<svelte:window onkeydown={key} />

<div class="spell" role="dialog" aria-label="Check spelling">
  <h2>Spelling: {langName}</h2>
  {#if phase === 'missing'}
    <p class="msg" role="status">To check spelling, the {langName} dictionary needs to be installed.</p>
    <div class="row end">
      <button onclick={close}>Close</button>
      <button class="primary" onclick={() => { close(); ondictionaries?.() }}>Dictionaries…</button>
    </div>
  {:else if phase === 'done'}
    <p class="msg" role="status">
      {#if found === 0}
        The spelling check is complete. No spelling mistakes were found.
      {:else}
        The spelling check is complete.
        {#if changes}{changes} change{changes === 1 ? '' : 's'} made.{/if}
      {/if}
    </p>
    <div class="row end"><button class="primary" onclick={close}>Close</button></div>
  {:else}
    <div class="label">
      Not in the dictionary{#if cur}<span class="where">{' · '}{cur.where}</span>{/if}
    </div>
    <div class="ctx" aria-live="polite">
      {#if cur}
        {cur.ctx.before}<mark>{cur.ctx.word}</mark>{cur.ctx.after}
      {:else}
        <span class="dim">{phase === 'loading' ? 'Loading the dictionary…' : 'Checking…'}</span>
      {/if}
    </div>
    <div class="cols">
      <div class="left">
        <label for="spell-to">Change to</label>
        <input id="spell-to" type="text" bind:this={changeBox} bind:value={changeTo} disabled={busy}
          onkeydown={(e) => e.key === 'Enter' && change(false)} />
        <label for="spell-sugg">Suggestions</label>
        <select id="spell-sugg" size="6" bind:value={changeTo} disabled={busy}
          ondblclick={() => change(false)}>
          {#each suggestions as s (s)}
            <option value={s}>{s}</option>
          {:else}
            {#if cur}<option disabled value="">(no suggestions)</option>{/if}
          {/each}
        </select>
      </div>
      <div class="buttons">
        <button onclick={ignore} disabled={busy}>Ignore</button>
        <button onclick={ignoreAll} disabled={busy} title="Skip this word everywhere until the book is closed">Ignore All</button>
        <button onclick={() => add(false)} disabled={busy} title="Accept this word in every book">Add to Dictionary</button>
        <button onclick={() => add(true)} disabled={busy} title="Accept this word in this book only">Add to Book</button>
        <span class="gap"></span>
        <button class="primary" onclick={() => change(false)} disabled={busy || !changeTo.trim()}>Change</button>
        <button onclick={() => change(true)} disabled={busy || !changeTo.trim()} title="Change this word everywhere in the book">Change All</button>
        <span class="gap"></span>
        <button onclick={close}>Close</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .spell {
    position: fixed; right: 16px; bottom: 16px; z-index: 40;
    width: min(440px, calc(100vw - 32px));
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--shadow);
    padding: 14px 16px;
  }
  h2 { margin: 0 0 8px; font-size: 15px; }
  .label { font-size: 13px; color: var(--text-dim); margin-bottom: 4px; }
  .where { font-style: italic; }
  .ctx {
    background: var(--editor-bg); color: var(--editor-text);
    border: 1px solid var(--border); border-radius: 6px;
    padding: 8px 10px; min-height: 3.2em; margin-bottom: 10px;
    font-family: Georgia, "Iowan Old Style", "Palatino Linotype", serif; font-size: 15px; line-height: 1.5;
    max-height: 7.5em; overflow-y: auto;
  }
  mark { background: none; color: var(--danger); font-weight: 700; text-decoration: underline wavy var(--danger); }
  .cols { display: flex; gap: 12px; }
  .left { flex: 1; display: flex; flex-direction: column; min-width: 0; }
  .left label { font-size: 13px; margin: 0 0 3px; }
  .left input { margin-bottom: 8px; }
  select { width: 100%; font: inherit; background: var(--editor-bg); color: var(--editor-text);
    border: 1px solid var(--border); border-radius: 6px; }
  .buttons { display: flex; flex-direction: column; gap: 5px; width: 148px; }
  .gap { height: 4px; }
  .msg { margin: 4px 0 12px; }
  .row.end { display: flex; justify-content: flex-end; gap: 8px; }
  .dim { color: var(--text-dim); }
</style>
