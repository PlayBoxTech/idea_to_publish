<script>
  // Publish → Export ePub…: the book's export settings (kept in the book
  // file, saved when the window closes or the book is exported) and the
  // Export button.
  import Modal from './Modal.svelte'
  import { EpubSettings, SetEpubSettings, ChooseEpubCover, RemoveEpubCover, ExportEpub } from '../../wailsjs/go/main/App'

  // onmatter: show the Front Matter folder (the window closes).
  let { onclose, flush, onmatter } = $props()

  const LANGUAGES = [
    ['en-US', 'English (US)'], ['en-GB', 'English (UK)'], ['en-CA', 'English (Canada)'], ['en-AU', 'English (Australia)'],
    ['fr-FR', 'French (France)'], ['fr-CA', 'French (Canada)'], ['de-DE', 'German (Germany)'], ['de-AT', 'German (Austria)'], ['de-CH', 'German (Switzerland)'], ['es-ES', 'Spanish (Spain)'], ['es-MX', 'Spanish (Mexico)'], ['it-IT', 'Italian'], ['nl-NL', 'Dutch'],
    ['pt-BR', 'Portuguese (Brazil)'], ['pt-PT', 'Portuguese (Portugal)'],
  ]

  let info = $state(null)
  let s = $state(null) // the settings being edited
  let tab = $state('book')
  let error = $state('')
  let busy = $state(false)
  let result = $state(null) // { path, notes } after an export
  let coverStamp = $state(Date.now()) // a new picture under an old name shows at once

  EpubSettings()
    .then((i) => {
      info = i
      s = { ...i.settings }
    })
    .catch((e) => (error = String(e)))

  async function run(f) {
    error = ''
    busy = true
    try {
      await f()
    } catch (e) {
      error = String(e?.message || e)
    } finally {
      busy = false
    }
  }

  const toSave = () => ({ ...s })

  async function close() {
    if (s) {
      try {
        await SetEpubSettings(toSave())
      } catch (e) {
        // Closing anyway: the settings are only a convenience.
      }
    }
    onclose()
  }

  const chooseCover = () => run(async () => {
    const name = await ChooseEpubCover()
    if (name) {
      s.cover = name
      coverStamp = Date.now()
    }
  })
  const removeCover = () => run(async () => {
    await RemoveEpubCover()
    s.cover = ''
  })

  const exportNow = () => run(async () => {
    await flush?.()
    const r = await ExportEpub(toSave())
    if (r) result = { path: r.path, notes: r.notes || [] }
  })
</script>

<Modal title="Export ePub" onclose={close} wide>
  {#if !s}
    <p class="dim">{error || 'Loading…'}</p>
  {:else}
    <p class="intro dim">“{info.title || 'Untitled'}”{#if info.author}{' by ' + info.author}{/if}: {info.chapters}
      {info.chapters === 1 ? 'chapter' : 'chapters'}. These choices are saved with the book.</p>
    <div class="tabs" role="tablist">
      <!-- A book with no footnotes has nothing to choose there. -->
      {#each [['book', 'Book'], ['pages', 'Pages'], ...(info.footnotes ? [['notes', 'Footnotes']] : [])] as [id, label]}
        <button role="tab" class="tab" class:active={tab === id} aria-selected={tab === id} onclick={() => (tab = id)}>{label}</button>
      {/each}
    </div>

    <div class="tabbody">
    {#if tab === 'book'}
      <div class="cols">
        <div class="col">
          <label for="ep-lang">Language</label>
          <select id="ep-lang" bind:value={s.language}>
            {#each LANGUAGES as [v, l]}<option value={v}>{l}</option>{/each}
            {#if !LANGUAGES.some(([v]) => v === s.language)}<option value={s.language}>{s.language}</option>{/if}
          </select>
          <label for="ep-pub">Publisher <span class="opt">(optional)</span></label>
          <input id="ep-pub" type="text" bind:value={s.publisher} placeholder="Your imprint, if you have one" />
          <label for="ep-isbn">ISBN <span class="opt">(optional)</span></label>
          <input id="ep-isbn" type="text" bind:value={s.isbn} placeholder="978-…" />
          <p class="dim hint">Stores that need one give you their own if this is empty. It is added to the copyright page.</p>
          <p class="dim hint">The title and author come from the book page.</p>
        </div>
        <div class="col cover">
          <span class="lbl">Cover</span>
          {#if s.cover}
            <img src="/images/{encodeURIComponent(s.cover)}?v={coverStamp}" alt="Cover" />
            <div class="row">
              <button onclick={chooseCover} disabled={busy}>Change…</button>
              <button class="danger" onclick={removeCover} disabled={busy}>Remove</button>
            </div>
          {:else}
            <div class="nocover">No cover</div>
            <button onclick={chooseCover} disabled={busy}>Choose a picture…</button>
          {/if}
          <p class="dim hint">JPEG or PNG, about 1600 × 2560 pixels. Most stores need one.</p>
        </div>
      </div>

    {:else if tab === 'pages'}
      <p class="dim hint">The pages come from the sidebar's Front Matter and Back Matter folders, in their order.
        Write, add or reorder them there. A page with no text is left out.</p>
      <h4>Before Chapter 1</h4>
      <ol class="pagelist">
        {#each info.frontPages as t}<li>{t}</li>{:else}<li class="dim">No pages</li>{/each}
        {#if s.contents}<li><em>Contents</em> <span class="dim">(made when exporting)</span></li>{/if}
      </ol>
      <label class="check"><input type="checkbox" bind:checked={s.contents} /> Contents page, after the front matter</label>
      <p class="dim hint indent">E-readers have their own contents menu either way.</p>
      <h4>After the last chapter</h4>
      <ol class="pagelist">
        {#each info.backPages as t}<li>{t}</li>{:else}<li class="dim">No pages</li>{/each}
      </ol>
      {#if onmatter}<button class="link" onclick={() => { close(); onmatter() }}>Go to Front Matter in the sidebar</button>{/if}
    {:else}
      <fieldset class="radios">
        <legend>{info.footnotes === 1 ? 'Where should the footnote go?' : `Where should the ${info.footnotes} footnotes go?`}</legend>
        <label class="check"><input type="radio" name="ep-notes" value="chapter" bind:group={s.footnotes} />
          At the end of each chapter</label>
        <p class="dim hint indent">E-readers such as Kindle, Apple Books and Kobo show them in a pop-up when the number is tapped.</p>
        <label class="check"><input type="radio" name="ep-notes" value="book" bind:group={s.footnotes} />
          In a Notes section at the end of the book</label>
        <p class="dim hint indent">Each note links back to where it was read.</p>
      </fieldset>
    {/if}
    </div>

    {#if error}<p class="warn">{error}</p>{/if}
    {#if result}
      <div class="done">
        <p><strong>Exported:</strong> {result.path}</p>
        {#each result.notes as n}<p class="warn">{n}</p>{/each}
      </div>
    {/if}
  {/if}

  {#snippet footer()}
    <button onclick={close}>Close</button>
    <button class="primary" onclick={exportNow} disabled={!s || busy}>{busy ? 'Working…' : 'Export ePub…'}</button>
  {/snippet}
</Modal>

<style>
  .intro { font-size: 13px; margin: 0 0 4px; }
  .tabs { display: flex; gap: 2px; border-bottom: 1px solid var(--border); margin: 10px 0 4px; }
  .tab {
    background: none; border: 1px solid transparent; border-bottom: none; border-radius: 6px 6px 0 0;
    padding: 6px 14px; margin-bottom: -1px; color: var(--text-dim); cursor: pointer;
  }
  .tab.active { background: var(--panel); border-color: var(--border); color: var(--text); font-weight: 600; }
  .tabbody { min-height: 320px; }
  .cols { display: flex; gap: 20px; }
  .col { flex: 1; min-width: 0; }
  .col.cover { flex: 0 0 180px; display: flex; flex-direction: column; align-items: flex-start; gap: 8px; }
  .lbl { display: block; color: var(--text-dim); font-size: 12px; margin: 12px 0 0; }
  .cover img { width: 160px; max-height: 240px; object-fit: contain; border: 1px solid var(--border); border-radius: 4px; }
  .nocover {
    width: 160px; height: 240px; border: 1px dashed var(--border); border-radius: 4px;
    display: flex; align-items: center; justify-content: center; color: var(--text-dim); font-size: 13px;
  }
  .row { display: flex; align-items: center; gap: 6px; }
  .opt { font-weight: normal; }
  .hint { font-size: 12px; margin: 6px 0 0; }
  .hint.after { margin-top: 20px; }
  .hint.indent { margin-left: 24px; }
  label.check { margin-top: 12px; }
  h4 { margin: 16px 0 4px; font-size: 13px; }
  .pagelist { margin: 0 0 0 4px; padding-left: 20px; font-size: 14px; }
  .pagelist li { margin: 2px 0; }
  button.link { background: none; border: none; padding: 0; margin-top: 10px; color: var(--accent); cursor: pointer; font-size: 13px; }
  .radios { border: none; padding: 0; margin: 12px 0 0; }
  .radios legend { padding: 0; font-weight: 600; }
  .warn { font-size: 12px; margin: 6px 0 0; padding: 6px 8px; border-radius: 6px;
    background: color-mix(in srgb, var(--danger) 15%, transparent); }
  .done { margin-top: 12px; padding: 8px 10px; border-radius: 6px; font-size: 13px; word-break: break-all;
    background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .done p { margin: 0; }
</style>
