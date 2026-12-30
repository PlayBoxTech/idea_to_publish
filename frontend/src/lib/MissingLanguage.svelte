<script>
  // Shown when a book is opened whose spelling language isn't on this
  // computer: offers to download its dictionary. The app goes online only
  // when Download is clicked.
  import { AvailableDictionaries, DownloadDictionary } from '../../wailsjs/go/main/App'
  import Modal from './Modal.svelte'

  // lang, name: the language ("de", "German").
  // ondownloaded(): it is installed now.
  let { lang, name, ondownloaded, onclose } = $props()

  let phase = $state('ask') // ask, busy, done
  let error = $state('')

  async function download() {
    phase = 'busy'
    error = ''
    try {
      const list = (await AvailableDictionaries()) || []
      if (!list.some((d) => d.code === lang)) throw new Error(`there is no ${name} dictionary to download yet`)
      await DownloadDictionary(lang)
      phase = 'done'
      ondownloaded?.()
    } catch (e) {
      error = String(e.message || e)
      phase = 'ask'
    }
  }

  const focus = (el) => el.focus()
</script>

<Modal title={phase === 'done' ? `${name} is ready` : `Download the ${name} dictionary?`} {onclose}>
  {#if phase === 'done'}
    <p role="status">Press F7 to check spelling.</p>
  {:else}
    <p>To check spelling, the {name} dictionary needs to be installed.</p>
    {#if error}<p class="bad" role="alert">The dictionary could not be downloaded: {error}</p>{/if}
  {/if}
  {#snippet footer()}
    {#if phase === 'done'}
      <button class="primary" use:focus onclick={onclose}>OK</button>
    {:else}
      <button onclick={onclose}>{phase === 'busy' ? 'Close' : 'Not now'}</button>
      <button class="primary" use:focus onclick={download} disabled={phase === 'busy'}>
        {phase === 'busy' ? 'Downloading…' : error ? 'Try Again' : `Download ${name}`}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .bad { color: var(--danger); }
</style>
