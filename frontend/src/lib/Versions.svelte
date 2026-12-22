<script>
  // The list of a scene's saved versions, beside the editor. Choosing one
  // asks the editor to show it (onview); its note can be written here.
  import { SceneVersions, SetVersionNote } from '../../wailsjs/go/main/App'

  // reload: change it to read the list again (after a restore).
  let { sceneId, viewingId = 0, reload = 0, onview, onclose, onerror } = $props()

  let list = $state([])
  let loaded = $state(false)
  let editing = $state(0) // the version whose note is being written
  let noteText = $state('')

  $effect(() => {
    const id = sceneId
    reload // read again when this changes
    loaded = false
    SceneVersions(id).then((l) => {
      if (id === sceneId) {
        list = l || []
        loaded = true
      }
    }).catch((e) => onerror?.(`Could not read the versions: ${e}`))
  })

  function when(r) {
    const d = new Date(r.created)
    const today = d.toDateString() === new Date().toDateString()
    const t = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
    if (today) return `Today, ${t}`
    const opts = { month: 'short', day: 'numeric' }
    if (d.getFullYear() !== new Date().getFullYear()) opts.year = 'numeric'
    return `${d.toLocaleDateString([], opts)}, ${t}`
  }

  function startNote(r) {
    editing = r.id
    noteText = r.note
  }

  async function saveNote(r) {
    const note = noteText.trim()
    editing = 0
    if (note === r.note) return
    try {
      await SetVersionNote(r.id, note)
      r.note = note
    } catch (e) {
      onerror?.(`Could not save the note: ${e}`)
    }
  }

  function focus(el) {
    el.focus()
    el.select()
  }
</script>

<aside class="versions" aria-label="Versions of this scene">
  <div class="head">
    <strong>Versions</strong>
    <button class="icon" onclick={onclose} title="Close the versions list">✕</button>
  </div>
  {#if loaded && !list.length}
    <p class="dim empty">No versions yet. One is saved each time you leave this scene after changing it,
      so you can always go back.</p>
  {/if}
  <ul>
    {#each list as r (r.id)}
      <li class:active={r.id === viewingId}>
        <button class="pick" onclick={() => onview?.(r)}>
          <span class="when">{when(r)}</span>
          <span class="dim words">{r.words.toLocaleString()} words</span>
        </button>
        {#if editing === r.id}
          <input class="note-in" type="text" bind:value={noteText} use:focus placeholder="e.g. before beta readers"
            onkeydown={(e) => { if (e.key === 'Enter') saveNote(r); if (e.key === 'Escape') { e.stopPropagation(); editing = 0 } }}
            onblur={() => saveNote(r)} />
        {:else if r.note}
          <button class="note" onclick={() => startNote(r)} title="Change the note">{r.note}</button>
        {:else}
          <button class="addnote" onclick={() => startNote(r)}>Add a note</button>
        {/if}
      </li>
    {/each}
  </ul>
</aside>

<style>
  .versions {
    width: 260px; flex: none; border-left: 1px solid var(--border); background: var(--panel);
    display: flex; flex-direction: column; min-height: 0;
  }
  .head { display: flex; align-items: center; justify-content: space-between; padding: 8px 10px 6px 14px; }
  .empty { padding: 0 14px; font-size: 13px; }
  ul { list-style: none; margin: 0; padding: 0 6px 12px; overflow-y: auto; }
  li { border-radius: 6px; padding: 6px 8px; margin-bottom: 2px; }
  li.active { background: var(--select); }
  li:hover:not(.active) { background: var(--hover); }
  .pick {
    display: flex; justify-content: space-between; align-items: baseline; width: 100%;
    background: none; border: none; padding: 0; color: var(--text); font: inherit; text-align: left; cursor: pointer;
  }
  .when { font-size: 13px; }
  .words { font-size: 11px; }
  .note {
    display: block; background: none; border: none; padding: 2px 0 0; font: inherit; font-size: 12px;
    font-style: italic; color: var(--text); text-align: left; cursor: text;
  }
  .addnote {
    display: block; background: none; border: none; padding: 2px 0 0; font: inherit; font-size: 11px;
    color: var(--accent); cursor: pointer; opacity: 0;
  }
  li:hover .addnote, li.active .addnote, .addnote:focus-visible { opacity: 1; }
  .note-in { margin-top: 4px; font-size: 12px; padding: 3px 6px; }
</style>
