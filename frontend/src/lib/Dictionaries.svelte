<script>
  // Tools → Dictionaries…: the spelling languages. US English is part of
  // the app; the others are downloaded here. Opening this window gets the
  // list from the website, and Download gets a dictionary: the only times
  // the app goes online.
  import { onMount } from 'svelte'
  import {
    InstalledDictionaries, AvailableDictionaries, DownloadDictionary, RemoveDictionary,
  } from '../../wailsjs/go/main/App'
  import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'
  import { forgetDictionary } from './spelling.js'
  import Modal from './Modal.svelte'

  // current: the language in use (the open book's, or the App Options').
  // appLang: the App Options' language. book: the open book's title, if
  // "Use" is for that book. onuse(code): use a language; returns what
  // happened. onchange(): a language was added or removed.
  let { current = 'en_US', appLang = 'en_US', book = '', onuse, onchange, onclose } = $props()

  let installed = $state([])
  let online = $state(null) // the website's list, once it is here
  let listError = $state('')
  let error = $state('')
  let busy = $state('') // the code being downloaded or removed
  let said = $state('') // what just happened

  // The languages here, then the ones that can be downloaded.
  const here = $derived(installed.map((d) => {
    const o = online?.find((x) => x.code === d.code)
    return o ? { ...d, note: o.note, update: o.update } : d
  }))
  const more = $derived((online || []).filter((d) => !installed.some((x) => x.code === d.code)))

  onMount(async () => {
    await loadInstalled()
    getList()
  })

  async function loadInstalled() {
    try {
      installed = (await InstalledDictionaries()) || []
    } catch (e) {
      error = String(e)
    }
  }

  async function getList() {
    listError = ''
    online = null
    try {
      online = (await AvailableDictionaries()) || []
    } catch (e) {
      listError = String(e.message || e)
    }
  }

  async function act(d, f, done) {
    if (busy) return
    busy = d.code
    error = said = ''
    try {
      await f(d.code)
      forgetDictionary(d.code)
      await loadInstalled()
      const o = online?.find((x) => x.code === d.code)
      if (o) o.update = false
      said = `${d.name} ${done}`
      onchange?.()
    } catch (e) {
      error = `${d.name}: ${e.message || e}`
    }
    busy = ''
  }

  const download = (d) => act(d, DownloadDictionary, 'is ready to use.')
  const remove = (d) => act(d, RemoveDictionary, 'was removed.')

  async function use(d) {
    error = said = ''
    try {
      said = await onuse(d.code)
    } catch (e) {
      error = String(e.message || e)
    }
  }

  const size = (n) => (n < 1e6 ? `${Math.max(1, Math.round(n / 1e3))} KB` : `${(n / 1e6).toFixed(1)} MB`)
</script>

{#snippet about(d)}
  <span class="name">{d.name}</span>
  <span class="dim facts">
    {#if d.builtIn}Included{:else}{size(d.size)}{/if} · Licence:
    {#if d.licenceUrl}<button class="link" onclick={() => BrowserOpenURL(d.licenceUrl)}
      title="Read it in your browser">{d.licence}</button>{:else}{d.licence}{/if}
    {#if d.note}<br />{d.note}{/if}
  </span>
{/snippet}

<Modal title="Dictionaries" wide {onclose}>
  <p class="dim intro">US English is included. Other languages are downloaded when you ask for them, and then
    work without a connection. Your writing is never sent anywhere.</p>

  <h3>On this computer</h3>
  <ul>
    {#each here as d (d.code)}
      <li>
        <div class="about">{@render about(d)}</div>
        {#if d.code === current}
          <span class="inuse">In use</span>
        {:else if onuse}
          <button onclick={() => use(d)} disabled={!!busy} aria-label="Use {d.name}"
            title={book ? `Check “${book}” in ${d.name}` : `Start new books in ${d.name}`}>Use</button>
        {/if}
        {#if d.update}
          <button onclick={() => download(d)} disabled={!!busy} aria-label="Update {d.name}">
            {busy === d.code ? 'Working…' : 'Update'}</button>
        {/if}
        {#if !d.builtIn}
          <button onclick={() => remove(d)} disabled={!!busy || d.code === current || d.code === appLang} aria-label="Remove {d.name}"
            title={d.code === current || d.code === appLang ? 'In use: choose another language first' : `Delete ${d.name} from this computer`}>Remove</button>
        {/if}
      </li>
    {/each}
  </ul>

  <h3>More languages</h3>
  {#if listError}
    <p class="bad" role="alert">The list of languages could not be loaded: {listError}</p>
    <p><button onclick={getList}>Try Again</button></p>
  {:else if !online}
    <p class="dim" role="status">Getting the list from ideatopress.app…</p>
  {:else if !more.length}
    <p class="dim">Every language in the list is on this computer.</p>
  {:else}
    <ul>
      {#each more as d (d.code)}
        <li>
          <div class="about">{@render about(d)}</div>
          <button onclick={() => download(d)} disabled={!!busy} aria-label="Download {d.name}">
            {busy === d.code ? 'Downloading…' : 'Download'}</button>
        </li>
      {/each}
    </ul>
  {/if}

  {#snippet footer()}
    <span class="result">
      {#if error}<span class="bad" role="alert">{error}</span>{:else}<span class="dim" role="status">{said}</span>{/if}
    </span>
    <button class="primary" onclick={onclose}>Close</button>
  {/snippet}
</Modal>

<style>
  .intro { margin: 4px 0 0; line-height: 1.45; }
  h3 { font-size: 13px; margin: 16px 0 4px; }
  ul { list-style: none; margin: 0; padding: 0; border: 1px solid var(--border); border-radius: 8px; }
  li { display: flex; align-items: center; gap: 8px; padding: 8px 10px; }
  li + li { border-top: 1px solid var(--border); }
  .about { flex: 1; min-width: 0; }
  .name { display: block; font-weight: 600; }
  .facts { font-size: 12px; }
  .link { background: none; border: none; padding: 0; font: inherit; color: var(--accent); text-decoration: underline; cursor: pointer; }
  .inuse { font-size: 12px; color: var(--accent); font-weight: 600; }
  .bad { color: var(--danger); }
  .result { flex: 1; font-size: 13px; align-self: center; line-height: 1.4; }
</style>
