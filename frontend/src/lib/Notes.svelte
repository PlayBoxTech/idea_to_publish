<script>
  // The author's notes on a scene, chapter or part, or the whole book
  // (id 0): plain text, never part of the book or its exports. Saved
  // 0.6 s after typing stops, like scenes, and before the app switches
  // items, closes the book or quits.
  import { onDestroy } from 'svelte'
  import { GetNotes, SaveNotes } from '../../wailsjs/go/main/App'
  import { registerFlush } from './editorbus.js'

  // side: shown beside a scene (with a close button) rather than on a page.
  let { id, side = false, onclose, onerror } = $props()

  const SAVE_DELAY = 600

  let text = $state('')
  let loaded = $state(false)
  let loadedId = -1
  let timer = null
  let dirty = false
  let pending = '' // the text to save: a plain copy, still right while the panel is being closed
  let box

  $effect(() => {
    const want = id
    if (want === loadedId) return
    // Write what was typed for the item being left, then read the new one.
    flush().then(() => GetNotes(want)).then((n) => {
      if (want !== id) return
      text = pending = n || ''
      loadedId = want
      loaded = true
    }).catch((e) => onerror?.(`Could not read the notes: ${e}`))
  })

  function typed(e) {
    text = pending = e.currentTarget.value
    dirty = true
    clearTimeout(timer)
    timer = setTimeout(flush, SAVE_DELAY)
  }

  async function flush() {
    clearTimeout(timer)
    timer = null
    if (!dirty || loadedId < 0) return
    dirty = false
    try {
      await SaveNotes(loadedId, pending)
    } catch (e) {
      dirty = true
      onerror?.(`Could not save the notes: ${e}`)
    }
  }

  const unregister = registerFlush(flush)
  onDestroy(() => {
    unregister()
    flush()
  })

  export function focus() {
    box?.focus()
  }
</script>

<section class="notes" class:side aria-label="Notes">
  <div class="head">
    <strong>Notes</strong>
    {#if side}<button class="icon" onclick={onclose} title="Close the notes" aria-label="Close the notes">✕</button>{/if}
  </div>
  <textarea bind:this={box} value={text} oninput={typed} onblur={flush} disabled={!loaded} spellcheck="true"
    placeholder={id ? 'Notes to yourself: research, things to fix, ideas. They are never part of the book.' :
      'Notes on the whole book: series, characters to keep straight, things to check.'}></textarea>
  <p class="dim hint">Only you see these: they stay out of word counts and exports. In the text itself, a line starting
    with % is a note too.</p>
</section>

<style>
  .notes { display: flex; flex-direction: column; min-height: 0; margin-top: 22px; }
  .notes.side {
    width: 280px; flex: none; margin: 0; border-left: 1px solid var(--border); background: var(--panel);
  }
  .head { display: flex; align-items: center; justify-content: space-between; padding: 0 0 6px; }
  .side .head { padding: 8px 10px 6px 14px; }
  textarea {
    font: inherit; font-size: 14px; line-height: 1.5; color: var(--text); background: var(--editor-bg);
    border: 1px solid var(--border); border-radius: 6px; padding: 8px 10px; resize: vertical;
    min-height: 160px; width: 100%; box-sizing: border-box; user-select: text;
  }
  .side textarea { flex: 1; resize: none; margin: 0 10px; width: auto; min-height: 0; }
  textarea:focus { outline: 2px solid var(--accent); outline-offset: -1px; }
  .hint { font-size: 11px; margin: 6px 0 0; }
  .side .hint { margin: 6px 14px 12px; }
</style>
