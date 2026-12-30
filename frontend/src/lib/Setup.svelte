<script>
  // The first-run wizard: shown once, before settings.json exists. It only
  // sets App Options, so everything here can be changed there later.
  // onfinish(values) gets the choices, or null when setup was skipped.
  import { ChooseBooksFolder, SystemTheme, InstalledDictionaries } from '../../wailsjs/go/main/App'
  import { applyTheme } from './theme.js'
  import { languageName } from './languages.js'
  import appIcon from '../assets/appicon.png'
  import ThemePicker from './ThemePicker.svelte'

  let { defaults = {}, onfinish } = $props()

  const PAGES = ['welcome', 'you', 'writing', 'appearance', 'done']
  let page = $state(0)
  let languages = $state([{ code: 'en_US', name: 'English (US)' }])
  InstalledDictionaries().then((l) => (languages = l)).catch(() => {})
  let v = $state({
    'author.name': defaults['author.name'] || '',
    'books.folder': defaults['books.folder'] || '',
    'spelling.language': defaults['spelling.language'] || 'en_US',
    'spelling.as_you_type': defaults['spelling.as_you_type'] ?? true,
    'editor.formatting_marks': defaults['editor.formatting_marks'] || 'hidden',
    'appearance.theme': defaults['appearance.theme'] || 'system',
  })

  // The system's own light/dark, for previewing "Follow the system".
  // (Not known until SystemTheme answers: nothing is previewed before that.)
  let systemMode = $state('')
  SystemTheme().then((m) => (systemMode = m)).catch(() => {})
  $effect(() => {
    const t = v['appearance.theme']
    if (systemMode) applyTheme(t === 'system' ? systemMode : t)
  })

  async function chooseFolder() {
    try {
      const dir = await ChooseBooksFolder(v['books.folder'])
      if (dir) v['books.folder'] = dir
    } catch (e) {
      // cancelled or no dialog: leave it as it was
    }
  }

  function skip() {
    if (systemMode) applyTheme(systemMode)
    onfinish?.(null)
  }

  function finish() {
    onfinish?.({ ...v, 'author.name': v['author.name'].trim() })
  }

  function next() {
    if (page < PAGES.length - 1) page++
    else finish()
  }

  function focus(el) {
    el.focus()
  }

  const MARKS = [
    ['hidden', 'Never show them', 'Like Word: you see the formatting, not the marks.'],
    ['cursor', 'Show them where the cursor is', 'The marks around the word you are in appear while you are there.'],
    ['shown', 'Always show them', 'Plain Markdown, for writers who know it.'],
  ]
</script>

<div class="backdrop">
  <div class="wizard" role="dialog" aria-modal="true" aria-label="Set up Idea to Press">
    <ol class="steps" aria-label="Steps">
      {#each ['Welcome', 'About you', 'Writing', 'Appearance', 'Done'] as label, i}
        <li class:current={i === page} class:past={i < page}>{label}</li>
      {/each}
    </ol>

    <div class="page">
      {#if PAGES[page] === 'welcome'}
        <div class="hello">
          <img src={appIcon} alt="" width="96" height="96" />
          <h2>Welcome to Idea to Press</h2>
          <p>A few questions to set things up the way you like to write. It takes a minute,
            and everything can be changed later in <strong>Options → App Options</strong>.</p>
          <p class="dim">Skip setup to start with the usual settings.</p>
        </div>
      {:else if PAGES[page] === 'you'}
        <h2>About you</h2>
        <label for="w-author">Your name as an author</label>
        <input id="w-author" type="text" bind:value={v['author.name']} use:focus
          placeholder="e.g. Jane Austen" onkeydown={(e) => e.key === 'Enter' && next()} />
        <p class="dim hint">Filled in as the author of each new book. A pen name is fine.</p>
        <label for="w-folder">Folder for your books <span class="dim">(optional)</span></label>
        <div class="folderrow">
          <input id="w-folder" type="text" readonly value={v['books.folder']}
            placeholder="Wherever you choose each time" title={v['books.folder']} />
          <button onclick={chooseFolder}>Choose…</button>
        </div>
        {#if v['books.folder']}
          <button class="link small" onclick={() => (v['books.folder'] = '')}>Don't use a folder</button>
        {/if}
        <p class="dim hint">New Book and Open start in this folder.</p>
      {:else if PAGES[page] === 'writing'}
        <h2>Writing</h2>
        <label for="w-lang">Spelling language</label>
        <select id="w-lang" bind:value={v['spelling.language']}>
          {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
          {#if !languages.some((l) => l.code === v['spelling.language'])}
            <option value={v['spelling.language']}>{languageName(v['spelling.language'])} (not installed)</option>
          {/if}
        </select>
        <p class="dim hint">You can add other languages later in <strong>Tools → Dictionaries</strong>.</p>
        <div class="unavailable">
          <label class="check">
            <input type="checkbox" bind:checked={v['spelling.as_you_type']} disabled />
            Check spelling as you type
          </label>
        </div>
        <p class="dim hint">Not available yet. For now, check a book with <strong>Tools → Check Spelling</strong> (F7).</p>
        <fieldset>
          <legend>Formatting marks</legend>
          <p class="dim hint first">Scenes are kept as Markdown, where <code>**two stars**</code> make text bold.</p>
          {#each MARKS as [val, label, help]}
            <label class="choice" class:on={v['editor.formatting_marks'] === val}>
              <input type="radio" name="w-marks" value={val} bind:group={v['editor.formatting_marks']} />
              <span><strong>{label}</strong><br /><span class="dim">{help}</span></span>
              <span class="sample">{#if val === 'shown'}It was a <code>**</code><b>stormy</b><code>**</code> night.{:else if val === 'cursor'}It was a <code>**</code><b>storm</b><span class="caret"></span><b>y</b><code>**</code> night.{:else}It was a <b>stormy</b> night.{/if}</span>
            </label>
          {/each}
        </fieldset>
      {:else if PAGES[page] === 'appearance'}
        <h2>Appearance</h2>
        <ThemePicker bind:value={v['appearance.theme']} />
        <p class="dim hint">The window changes as you choose, so you can see it.</p>
      {:else}
        <div class="hello">
          <h2>All set</h2>
          <ul class="summary">
            <li>Author: <strong>{v['author.name'].trim() || 'not given'}</strong></li>
            <li>Books folder: <strong>{v['books.folder'] || 'chosen each time'}</strong></li>
            <li>Formatting marks: <strong>{MARKS.find((m) => m[0] === v['editor.formatting_marks'])[1].toLowerCase()}</strong></li>
            <li>Appearance: <strong>{{ system: 'follow the system', light: 'light', dark: 'dark' }[v['appearance.theme']]}</strong></li>
          </ul>
          <p class="dim">Change any of these later in Options → App Options. Your books are saved as you
            type, and backed up to Documents/Idea to Press Backups.</p>
        </div>
      {/if}
    </div>

    <div class="actions">
      {#if page < PAGES.length - 1}
        <button class="link" onclick={skip}>Skip setup</button>
      {/if}
      <span class="grow"></span>
      {#if page > 0}
        <button onclick={() => page--}>Back</button>
      {/if}
      <button class="primary" onclick={next}>
        {page === 0 ? 'Get started' : page === PAGES.length - 1 ? 'Start writing' : 'Next'}
      </button>
    </div>
  </div>
</div>

<style>
  .backdrop {
    position: fixed; inset: 0; z-index: 60; background: var(--bg);
    display: flex; align-items: center; justify-content: center;
  }
  .wizard {
    width: min(620px, 92vw); min-height: min(520px, 90vh); max-height: 94vh;
    display: flex; flex-direction: column;
    background: var(--panel); border: 1px solid var(--border); border-radius: 12px;
    box-shadow: var(--shadow); padding: 18px 26px 18px;
  }
  .steps { display: flex; gap: 6px; list-style: none; margin: 0 0 18px; padding: 0; font-size: 12px; }
  .steps li {
    flex: 1; padding-top: 6px; border-top: 3px solid var(--border); color: var(--text-dim);
  }
  .steps li.past { border-top-color: color-mix(in srgb, var(--accent) 50%, var(--border)); }
  .steps li.current { border-top-color: var(--accent); color: var(--text); font-weight: 600; }
  .page { flex: 1; overflow-y: auto; }
  h2 { margin: 0 0 12px; font-size: 20px; }
  .hello { text-align: center; padding: 18px 10px 0; }
  .hello img { display: block; margin: 0 auto 12px; }
  .hello p { max-width: 440px; margin: 10px auto; line-height: 1.5; }
  .hint { font-size: 12px; margin: 4px 0 0; }
  .hint.first { margin: 0 0 6px; }
  .folderrow { display: flex; gap: 8px; }
  .folderrow input { flex: 1; min-width: 0; }
  .unavailable { opacity: 0.5; }
  fieldset { border: none; padding: 0; margin: 18px 0 0; }
  legend { padding: 0; font-weight: 600; margin-bottom: 4px; }
  .choice {
    display: grid; grid-template-columns: auto 1fr auto; gap: 10px; align-items: center;
    padding: 8px 10px; margin: 6px 0 0; border: 1px solid var(--border); border-radius: 8px;
    color: var(--text); font-size: 13px; cursor: pointer;
  }
  .choice.on { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 8%, transparent); }
  .sample {
    font-family: Georgia, "Palatino Linotype", serif; font-size: 14px; white-space: nowrap;
    background: var(--editor-bg); color: var(--editor-text); padding: 4px 8px; border-radius: 4px;
  }
  .sample code { opacity: 0.6; font-size: 12px; }
  .caret { display: inline-block; width: 1px; height: 1em; vertical-align: -0.15em; background: var(--accent); margin: 0 1px; }
  .summary { list-style: none; padding: 0; margin: 8px auto 12px; text-align: left; display: inline-block; line-height: 1.8; }
  .actions { display: flex; align-items: center; gap: 8px; margin-top: 16px; }
  .grow { flex: 1; }
</style>
