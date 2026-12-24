<script>
  import { onMount, onDestroy } from 'svelte'
  import { EditorView, keymap, placeholder, drawSelection, highlightActiveLine } from '@codemirror/view'
  import { EditorState, Compartment } from '@codemirror/state'
  import { history, historyKeymap, defaultKeymap, indentWithTab, undoDepth, redoDepth } from '@codemirror/commands'
  import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
  import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
  import { tags as t } from '@lezer/highlight'
  import { GetScene, SaveScene, SplitScene, JoinScenes, LeaveScene, SceneVersion, RestoreVersion } from '../../wailsjs/go/main/App'
  import Versions from './Versions.svelte'
  import Notes from './Notes.svelte'
  import { markdownToHtml, markdownToPlain } from './preview.js'
  import { diffWords } from 'diff'
  import { registerFlush, registerFocus, registerEdit, registerSpell, sceneLoaded, takesFocus, editChanged } from './editorbus.js'
  import { spellMark, spellMarkTheme, setSpellMark, markedRange } from './spellmark.js'
  import { showPictures } from './images.js'
  import { marksExtension } from './marks.js'
  import { textStyles } from './charstyles.js'
  import { noteLines } from './notelines.js'
  import {
    formatting, formatState, toggleInline, BOLD, ITALIC, toggleQuote, toggleList,
    setAlign, splitText, undoOrJoin, insertFootnote, redo, copyCmd, pasteCmd, selectAll, setTextStyle,
  } from './format.js'
  import Icon from './Icon.svelte'
  import {
    faBold, faItalic, faQuoteLeft, faListUl, faAlignLeft, faAlignCenter, faAlignRight,
    faSection, faSuperscript, faRotateLeft, faRotateRight, faScissors, faCopy, faPaste, faClockRotateLeft, faNoteSticky,
  } from '@fortawesome/free-solid-svg-icons'

  // onsaved(words) is called after text is written to the book file.
  // marks: how Markdown marks show (App Option editor.formatting_marks).
  // onsplit(id) / onjoin(id) are called after "Split scene here" made scene
  // id, or its undo joined the text back into scene id: the app refreshes
  // the sidebar and opens id.
  // styles: the book's text styles (character fonts) for the toolbar's
  // list; onfonts() opens Book Options → Fonts to set them up.
  // page: a Front Matter or Back Matter page, which can't be split.
  let { sceneId, page = false, marks = 'hidden', styles = [], onsaved, onerror, onsplit, onjoin, onfonts } = $props()

  const SAVE_DELAY = 600 // ms after the last keystroke

  let host
  let view
  let loadedId = 0
  let loadingId = 0 // a scene being fetched, so it is not loaded twice
  let timer = null
  let dirty = false
  let status = $state('')
  let on = $state({}) // formatting at the cursor, for the toolbar
  let can = $state({ selection: false, undo: false, redo: false }) // what Cut/Copy/Undo/Redo can do
  const marksConf = new Compartment()

  // Versions: the list beside the text, and a version being looked at
  // (shown in place of the text, read-only, or compared with it).
  let showVersions = $state(false)
  // Notes beside the text: they share the side with Versions, one at a
  // time, and stay open from scene to scene (and between sessions).
  let showNotes = $state(localStorage.getItem('editor.notes') === 'open')
  $effect(() => localStorage.setItem('editor.notes', showNotes ? 'open' : ''))
  function toggleNotes() {
    showNotes = !showNotes
    if (showNotes && showVersions) {
      showVersions = false
      closeVersion()
    }
  }
  let viewing = $state(null) // { id, body, created, words, note }
  let comparing = $state(false)
  let versionsReload = $state(0)
  // The last split, so Undo in the new scene (with nothing else to undo)
  // can join it back: { first, second, text, pos } (text and cursor as
  // they were before the split).
  let lastSplit = null
  let cursorAt = -1 // where the cursor goes when the next scene loads

  const mdStyle = HighlightStyle.define([
    { tag: t.heading1, fontSize: '1.5em', fontWeight: '700', color: 'var(--md-heading)' },
    { tag: t.heading2, fontSize: '1.3em', fontWeight: '700', color: 'var(--md-heading)' },
    { tag: [t.heading3, t.heading4, t.heading5, t.heading6], fontWeight: '700', color: 'var(--md-heading)' },
    { tag: t.emphasis, fontStyle: 'italic' },
    { tag: t.strong, fontWeight: '700' },
    { tag: t.strikethrough, textDecoration: 'line-through' },
    // Only the address of a link is coloured: the parser also reads the
    // [text] of a character-font span, [Hrrrk]{.dragon}, as a link.
    { tag: t.url, color: 'var(--md-link)' },
    { tag: t.quote, color: 'var(--md-quote)', fontStyle: 'italic' },
    { tag: [t.processingInstruction, t.meta, t.contentSeparator], color: 'var(--md-mark)' },
    { tag: t.monospace, fontFamily: 'ui-monospace, monospace' },
  ])

  const look = EditorView.theme({
    '&': { height: '100%', backgroundColor: 'var(--editor-bg)', color: 'var(--editor-text)' },
    '.cm-scroller': {
      fontFamily: 'Georgia, "Iowan Old Style", "Palatino Linotype", serif',
      fontSize: '17px', lineHeight: '1.7',
    },
    '.cm-content': { maxWidth: '760px', margin: '0 auto', padding: '32px 40px 40vh', caretColor: 'var(--editor-caret)' },
    '.cm-cursor': { borderLeftColor: 'var(--editor-caret)', borderLeftWidth: '2px' },
    '&.cm-focused': { outline: 'none' },
    '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': {
      backgroundColor: 'var(--editor-selection) !important',
    },
    '.cm-activeLine': { backgroundColor: 'transparent' },
    '.cm-placeholder': { color: 'var(--text-dim)', fontStyle: 'italic' },
  })

  function makeState(doc) {
    return EditorState.create({
      doc,
      extensions: [
        history(),
        drawSelection(),
        highlightActiveLine(),
        keymap.of([...defaultKeymap, ...historyKeymap, indentWithTab]),
        markdown({ base: markdownLanguage }),
        syntaxHighlighting(mdStyle),
        EditorView.lineWrapping,
        placeholder('Start writing here…'),
        look,
        showPictures,
        noteLines,
        textStyles,
        spellMark,
        spellMarkTheme,
        formatting({ split: (before, after) => split(before, after), undoEmpty: () => join() }),
        marksConf.of(marksExtension(marks)),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) schedule()
          if (u.docChanged || u.selectionSet || u.transactions.some((t) => t.effects.length)) on = formatState(u.state)
          if (u.transactions.length) updateCan(u.state)
        }),
      ],
    })
  }

  function schedule() {
    dirty = true
    status = 'Editing…'
    clearTimeout(timer)
    timer = setTimeout(flush, SAVE_DELAY)
  }

  async function flush() {
    clearTimeout(timer)
    timer = null
    if (!dirty || !view || !loadedId) return
    dirty = false
    const id = loadedId
    const text = view.state.doc.toString()
    try {
      const words = await SaveScene(id, text)
      status = 'Saved'
      onsaved?.(id, words)
    } catch (e) {
      dirty = true
      status = 'Not saved'
      onerror?.(`Could not save the scene: ${e}`)
    }
  }

  async function load(id) {
    loadingId = id
    viewing = null
    comparing = false
    await flush()
    try {
      const scene = await GetScene(id)
      if (loadingId === id) loadingId = 0
      if (id !== sceneId) return // selection moved on while loading
      loadedId = id
      view.setState(makeState(scene.body || ''))
      if (lastSplit && lastSplit.second !== id) lastSplit = null
      status = ''
      // Focus first: focusing reads the page's own selection, which would
      // undo a cursor placed before it.
      if (takesFocus(id)) view.focus()
      if (cursorAt >= 0) {
        view.dispatch({ selection: { anchor: Math.min(cursorAt, view.state.doc.length) }, scrollIntoView: true })
        cursorAt = -1
      }
      on = formatState(view.state)
      updateCan(view.state)
      sceneLoaded(id)
    } catch (e) {
      if (loadingId === id) loadingId = 0
      onerror?.(`Could not open the scene: ${e}`)
    }
  }

  // The Edit menu and Ctrl+Z / Ctrl+Y from outside the text (editorbus).
  // canDo: what Cut/Copy (a selection), Undo and Redo can do now.
  function canDo(st) {
    return {
      selection: st.selection.ranges.some((r) => !r.empty),
      undo: undoDepth(st) > 0 || !!(lastSplit && lastSplit.second === loadedId),
      redo: redoDepth(st) > 0,
    }
  }

  // updateCan greys the toolbar buttons and tells the app (for the Edit
  // menu), only when something changed.
  function updateCan(st) {
    const c = canDo(st)
    if (c.selection === can.selection && c.undo === can.undo && c.redo === can.redo) return
    can = c
    editChanged()
  }

  function editCmd(cmd) {
    if (!view) return
    if (cmd === 'state') return canDo(view.state)
    const run = {
      undo: () => undoBtn(view),
      redo: () => redo(view),
      cut: () => copyCmd(view, true),
      copy: () => copyCmd(view, false),
      paste: () => pasteCmd(view),
      selectAll: () => selectAll(view),
    }[cmd]
    if (!run) return
    view.focus()
    run()
  }

  // Check Spelling (editorbus.js: registerSpell). Only while the text
  // itself is shown, not a version.
  const spellApi = {
    id: () => (viewing || loadingId ? 0 : loadedId),
    text: () => view.state.doc.toString(),
    mark: () => markedRange(view.state),
    cursor: () => view.state.selection.main.from,
    show(from, to) {
      view.dispatch({
        selection: { anchor: from, head: to },
        effects: [setSpellMark.of({ from, to }), EditorView.scrollIntoView(from, { y: 'center' })],
      })
    },
    replace(from, to, insert) {
      view.dispatch({ changes: { from, to, insert }, effects: setSpellMark.of(null), userEvent: 'input.spelling' })
    },
    clear: () => view.dispatch({ effects: setSpellMark.of(null) }),
  }

  let unregister, unregisterFocus, unregisterEdit, unregisterSpell
  onMount(() => {
    view = new EditorView({ parent: host, state: makeState('') })
    unregister = registerFlush(flush)
    unregisterFocus = registerFocus(() => view.focus())
    unregisterEdit = registerEdit(editCmd)
    unregisterSpell = registerSpell(spellApi)
  })

  onDestroy(() => {
    const id = loadedId
    flush().then(() => id && LeaveScene(id)).catch(() => {})
    unregister?.()
    unregisterFocus?.()
    unregisterEdit?.()
    unregisterSpell?.()
    editChanged()
    view?.destroy()
  })

  // A change of App Options applies at once.
  $effect(() => {
    const m = marks
    if (view) view.dispatch({ effects: marksConf.reconfigure(marksExtension(m)) })
  })

  // Split scene here: the text before the cursor stays, the rest becomes a
  // new scene after this one, which opens with the cursor at its start.
  async function split(before, after) {
    if (!loadedId || page) return // a page isn't split into scenes
    clearTimeout(timer)
    dirty = false
    const first = loadedId
    const text = view.state.doc.toString()
    const pos = view.state.selection.main.head
    try {
      const n = await SplitScene(first, before, after)
      lastSplit = { first, second: n.id, text, pos }
      cursorAt = 0
      onsplit?.(n.id)
    } catch (e) {
      dirty = true
      schedule()
      onerror?.(`Could not split the scene: ${e}`)
    }
  }

  // join undoes the last split, when this is the scene it made.
  async function join() {
    if (!lastSplit || lastSplit.second !== loadedId) return
    await flush()
    const { first, second, text, pos } = lastSplit
    try {
      await JoinScenes(first, second, text)
      lastSplit = null
      loadedId = 0
      cursorAt = pos
      onjoin?.(first)
    } catch (e) {
      onerror?.(`Could not join the scenes: ${e}`)
    }
  }

  const splitHere = (v) => {
    const { before, after } = splitText(v.state, v.state.selection.main.head)
    split(before, after)
    return true
  }
  const undoBtn = (v) => undoOrJoin(v, join)

  // ----- versions -----

  async function viewVersion(r) {
    try {
      viewing = await SceneVersion(r.id)
    } catch (e) {
      onerror?.(`Could not open the version: ${e}`)
    }
  }

  function closeVersion() {
    viewing = null
    comparing = false
    view?.focus()
  }

  async function restoreVersion() {
    if (!viewing || !loadedId) return
    await flush()
    try {
      const n = await RestoreVersion(viewing.id)
      // A change like any other, so Ctrl+Z takes the restore back.
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: n.body || '' }, userEvent: 'input.restore' })
      await flush()
      onsaved?.(loadedId, n.words)
      versionsReload++
      status = 'Version restored'
      closeVersion()
    } catch (e) {
      onerror?.(`Could not restore the version: ${e}`)
    }
  }

  // The comparison: words in the version but not the scene now are
  // struck out in red, words added since are underlined in green.
  const diffParts = $derived(
    viewing && comparing && view
      ? diffWords(markdownToPlain(viewing.body), markdownToPlain(currentText()))
      : [])

  function currentText() {
    return view ? view.state.doc.toString() : ''
  }

  function versionWhen(r) {
    const d = new Date(r.created)
    return d.toLocaleString([], { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit' })
  }

  // Toolbar buttons keep the focus in the text.
  function run(cmd) {
    return (e) => {
      e.preventDefault()
      if (!view) return
      cmd(view)
      view.focus()
    }
  }

  // The text style list: picking one styles the selection (or the word
  // under the cursor); the last entry opens Book Options → Fonts.
  function pickStyle(e) {
    const v = e.currentTarget.value
    e.currentTarget.value = on.textStyle || ''
    if (!view) return
    if (v === '#fonts') onfonts?.()
    else {
      setTextStyle(view, v)
      view.focus()
    }
  }

  const isMac = /Mac/.test(navigator.platform)
  const mod = isMac ? '⌘' : 'Ctrl+'

  $effect(() => {
    const id = sceneId
    if (view && id && id !== loadedId && id !== loadingId) load(id)
  })
</script>

<div class="toolbar" role="toolbar" aria-label="Formatting" class:viewing={!!viewing}>
  <button class="tb" class:on={on.bold} onmousedown={run((v) => toggleInline(v, BOLD))}
    title="Bold ({mod}B)" aria-pressed={!!on.bold}><Icon icon={faBold} /></button>
  <button class="tb" class:on={on.italic} onmousedown={run((v) => toggleInline(v, ITALIC))}
    title="Italic ({mod}I)" aria-pressed={!!on.italic}><Icon icon={faItalic} /></button>
  <select class="tstyle" value={on.textStyle || ''} onchange={pickStyle}
    title="Character: show the selected text in that character's font (set up in Book Options → Character fonts)">
    <option value="">Normal text</option>
    {#each styles as s}<option value={s.class}>{s.name}</option>{/each}
    {#if on.textStyle && !styles.some((s) => s.class === on.textStyle)}<option value={on.textStyle}>{on.textStyle} (no such character)</option>{/if}
    <option value="#fonts">{styles.length ? 'Edit characters…' : 'Add a character…'}</option>
  </select>
  <span class="sep"></span>
  <button class="tb" class:on={on.align === 'left'} onmousedown={run((v) => setAlign(v, 'left'))}
    title="Align left ({mod}L)" aria-pressed={on.align === 'left'}><Icon icon={faAlignLeft} /></button>
  <button class="tb" class:on={on.align === 'center'} onmousedown={run((v) => setAlign(v, 'center'))}
    title="Center ({mod}E)" aria-pressed={on.align === 'center'}><Icon icon={faAlignCenter} /></button>
  <button class="tb" class:on={on.align === 'right'} onmousedown={run((v) => setAlign(v, 'right'))}
    title="Align right ({mod}R)" aria-pressed={on.align === 'right'}><Icon icon={faAlignRight} /></button>
  <span class="sep"></span>
  <button class="tb" class:on={on.quote} onmousedown={run(toggleQuote)}
    title="Quotation: indent the paragraph as a quote" aria-pressed={!!on.quote}><Icon icon={faQuoteLeft} /></button>
  <button class="tb" class:on={on.list} onmousedown={run(toggleList)}
    title="Bulleted list" aria-pressed={!!on.list}><Icon icon={faListUl} /></button>
  <span class="sep"></span>
  {#if !page}
    <button class="tb" onmousedown={run(splitHere)}
      title="Split scene here ({mod}Enter): the text after the cursor becomes a new scene"><Icon icon={faSection} /></button>
  {/if}
  <button class="tb" onmousedown={run(insertFootnote)}
    title="Footnote: adds a note number here and the note at the end of the scene"><Icon icon={faSuperscript} /></button>
  <span class="sep"></span>
  <button class="tb" disabled={!can.selection} onmousedown={run((v) => copyCmd(v, true))} title="Cut ({mod}X)"><Icon icon={faScissors} /></button>
  <button class="tb" disabled={!can.selection} onmousedown={run((v) => copyCmd(v, false))} title="Copy ({mod}C)"><Icon icon={faCopy} /></button>
  <button class="tb" onmousedown={run(pasteCmd)} title="Paste ({mod}V)"><Icon icon={faPaste} /></button>
  <span class="sep"></span>
  <button class="tb" disabled={!can.undo} onmousedown={run(undoBtn)} title="Undo ({mod}Z)"><Icon icon={faRotateLeft} /></button>
  <button class="tb" disabled={!can.redo} onmousedown={run(redo)} title="Redo ({isMac ? '⇧⌘Z' : 'Ctrl+Y'})"><Icon icon={faRotateRight} /></button>
  <span class="grow"></span>
  <button class="tb versbtn" class:on={showNotes} aria-pressed={showNotes}
    onmousedown={(e) => { e.preventDefault(); toggleNotes() }}
    title="Notes on this {page ? 'page' : 'scene'}: only for you, never part of the book"><Icon icon={faNoteSticky} /><span class="lbl">Notes</span></button>
  <button class="tb versbtn" class:on={showVersions} aria-pressed={showVersions}
    onmousedown={(e) => { e.preventDefault(); showVersions = !showVersions; if (showVersions) showNotes = false; else closeVersion() }}
    title="Versions of this {page ? 'page' : 'scene'}: one is saved each time you leave it after changing it"><Icon icon={faClockRotateLeft} /><span class="lbl">Versions</span></button>
</div>
<div class="wrap">
  <div class="main">
    {#if viewing}
      <div class="band">
        <span>Version of <strong>{versionWhen(viewing)}</strong>{#if viewing.note} · <em>{viewing.note}</em>{/if}</span>
        <span class="grow"></span>
        <label class="check small"><input type="checkbox" bind:checked={comparing} /> Compare with the scene now</label>
        <button onclick={restoreVersion} title="Put this version's text back. The text as it is now is saved as a version first.">Restore this version</button>
        <button onclick={closeVersion}>Back to the scene</button>
      </div>
      <div class="preview">
        {#if comparing}
          <p class="dim legend"><span class="del">Struck out</span>: in this version, not in the scene now.
            <span class="ins">Underlined</span>: added since. Formatting changes are not shown.</p>
          <div class="diff">{#each diffParts as p}{#if p.added}<ins>{p.value}</ins>{:else if p.removed}<del>{p.value}</del>{:else}{p.value}{/if}{/each}</div>
        {:else}
          <div class="page">{@html markdownToHtml(viewing.body)}</div>
        {/if}
      </div>
    {/if}
    <div class="host" class:hidden={!!viewing} bind:this={host}></div>
    {#if status}<div class="status dim">{status}</div>{/if}
  </div>
  {#if showNotes && sceneId}
    <Notes id={sceneId} side onclose={() => (showNotes = false)} {onerror} />
  {/if}
  {#if showVersions && loadedId}
    <Versions sceneId={loadedId} viewingId={viewing?.id || 0} reload={versionsReload}
      onview={viewVersion} onclose={() => { showVersions = false; closeVersion() }} {onerror} />
  {/if}
</div>

<style>
  .toolbar {
    display: flex; flex-wrap: wrap; align-items: center; gap: 2px; padding: 4px 12px;
    border-bottom: 1px solid var(--border); background: var(--panel);
  }
  .tb {
    min-width: 30px; height: 28px; padding: 0 8px; border: 1px solid transparent;
    background: none; color: var(--text); border-radius: 4px; cursor: pointer;
    font-size: 15px; line-height: 1; display: inline-flex; align-items: center; justify-content: center;
  }
  .tb:hover:not(:disabled) { background: var(--hover); }
  .tb:disabled { opacity: 0.35; cursor: default; }
  .tb.on { background: var(--select); border-color: var(--border); }
  .tstyle { height: 28px; width: 128px; margin-left: 4px; padding: 0 6px; font-size: 13px; }
  .sep { width: 1px; height: 18px; background: var(--border); margin: 0 6px; }
  .wrap { flex: 1; min-height: 0; display: flex; }
  .main { position: relative; flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .host { flex: 1; min-height: 0; }
  .host.hidden { display: none; }
  .grow { flex: 1; }
  .versbtn { gap: 6px; font-size: 13px; }
  /* In a narrow window Notes and Versions keep only their icons, so the
     toolbar stays on one line. */
  .toolbar { container-type: inline-size; }
  @container (max-width: 820px) { .versbtn .lbl { display: none; } }
  .toolbar.viewing .tb:not(.versbtn), .toolbar.viewing .tstyle { opacity: 0.35; pointer-events: none; }
  .band {
    display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 16px;
    background: color-mix(in srgb, var(--accent) 14%, var(--panel)); border-bottom: 1px solid var(--border); font-size: 13px;
  }
  .band .check { display: flex; align-items: center; gap: 6px; margin: 0; color: var(--text); font-size: 13px; }
  .preview { flex: 1; overflow-y: auto; background: var(--editor-bg); color: var(--editor-text); }
  .page, .diff, .legend {
    max-width: 760px; margin: 0 auto; padding: 24px 40px;
    font-family: Georgia, "Iowan Old Style", "Palatino Linotype", serif; font-size: 17px; line-height: 1.7;
  }
  .legend { font-family: inherit; font-size: 12px; padding-bottom: 0; }
  .diff { white-space: pre-wrap; }
  .page :global(blockquote) { margin: 0 0 1em; padding-left: 1.2em; border-left: 3px solid var(--border); font-style: italic; }
  .page :global(.break) { text-align: center; letter-spacing: 0.3em; }
  .page :global(.noteline) { color: var(--text-dim); font-style: italic; font-family: system-ui, sans-serif; font-size: 0.85em; }
  .page :global(.note) { font-size: 0.85em; color: var(--text-dim); }
  .page :global(img) { max-width: 100%; max-height: 420px; }
  ins, .ins { text-decoration: underline; text-decoration-thickness: 2px; background: color-mix(in srgb, #3a9d5d 22%, transparent); }
  del, .del { text-decoration: line-through; color: var(--danger); background: color-mix(in srgb, var(--danger) 12%, transparent); }
  .host { flex: 1; min-width: 0; user-select: text; }
  .status { position: absolute; right: 16px; bottom: 10px; font-size: 12px; pointer-events: none; }
</style>
