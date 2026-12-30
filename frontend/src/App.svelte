<script>
  import {
    NewBook, OpenBook, SaveBookAs, CloseBook, Book, SetMeta,
    AddNode, RenameNode, DeleteNode, MoveNode, MoveNodeTo, PromoteToPart, DemoteToChapter,
    OpenBookAt, RecentBooks, ForgetRecent, Version,
    AppOptions, SetAppOptions, SetClosedNodes, ChooseImportFile, PreviewFolderBy, ImportBook, ImportFormats,
    BackupNow, BackupInfo, ChooseBackupFolder, SameDriveAsBook, RestoreBackup, SetEditState,
    BookOptions, SetBookOptions, InstalledDictionaries, NeedsSetup, FinishSetup, ChooseBooksFolder, SystemTheme, Theme,
    TextStyles, ChooseFontFile, SetTextStyles, TextStyleUses, StartFile,
  } from '../wailsjs/go/main/App'
  import { applyTextStyles, fontCss, loadFont } from './lib/charstyles.js'
  import ExportEpub from './lib/ExportEpub.svelte'
  import SpellCheck from './lib/SpellCheck.svelte'
  import Dictionaries from './lib/Dictionaries.svelte'
  import MissingLanguage from './lib/MissingLanguage.svelte'
  import { languageName, bookLanguages } from './lib/languages.js'
  import Notes from './lib/Notes.svelte'
  import { tick, untrack } from 'svelte'
  import appIcon from './assets/appicon.png' // the 1024 px app icon
  import { EventsOn } from '../wailsjs/runtime/runtime'
  import TreeNode from './lib/TreeNode.svelte'
  import Editor from './lib/Editor.svelte'
  import ContextMenu from './lib/ContextMenu.svelte'
  import Setup from './lib/Setup.svelte'
  import ThemePicker from './lib/ThemePicker.svelte'
  import { applyTheme } from './lib/theme.js'
  import Modal from './lib/Modal.svelte'
  import { flushEditor, keepFocusFor, focusEditor, editCommand, onEditChanged } from './lib/editorbus.js'
  import { readClipboard } from './lib/format.js'
  import { initTreeView, isOpen, setOpen, visibleRows, renameRequest } from './lib/treeview.svelte.js'
  import { drag } from './lib/drag.svelte.js'
  import { find, countKinds, totalWords, KIND_LABEL, CHILD_KIND, fmt, isMatter, holdsText } from './lib/tree.js'

  // The version is set in version.go only; Go hands it over here.
  let version = $state('')
  Version().then((v) => (version = v)).catch(() => {})

  // Pick up a book that is already open (e.g. after a page reload in dev).
  Book().then((b) => (book = b)).catch(() => {})

  let book = $state(null) // { path, name, meta: {title, author}, tree }
  let selectedId = $state(0) // 0 = the book itself
  let error = $state('')
  let newDialog = $state(null) // { title, author } while the New book dialog is open
  let confirmDelete = $state(null) // node waiting for delete confirmation
  let confirmPromote = $state(null) // chapter with scenes waiting to become a part
  let exportEpubOpen = $state(false) // Publish → Export ePub…
  let dictionariesOpen = $state(false) // Tools → Dictionaries…
  let languages = $state([]) // the spelling languages on this computer
  let spellFor = $state('') // the book Tools → Check Spelling is open for ('' = closed)
  let recent = $state([]) // [{ path, title, opened, exists }], newest first
  let appOptions = $state({}) // App Options by name, e.g. { 'author.name': 'Jane' }
  let optionsDialog = $state(null) // a copy of appOptions while App Options is open
  let optionsTab = $state('general') // general, writing or backups
  let backupInfo = $state(null) // BackupInfo while App Options is open
  let sameDrive = $state(false) // the chosen backup folder is on the book's drive
  let lastBackup = $state(null) // the last backup's BackupStatus, for the header

  const lastBook = $derived(recent.find((r) => r.exists))
  // The other recent books with the same title as r (a restored backup, a
  // Save As copy). When there are some, the title alone doesn't say which.
  function twins(r) {
    const shown = (b) => b.title || fileName(b.path)
    return recent.filter((b) => b !== r && b.exists && shown(b) === shown(r))
  }
  // Which file Continue means: its name, or its folder's if the file names
  // are the same too. "" when the title is enough.
  const lastBookFile = $derived.by(() => {
    const others = lastBook ? twins(lastBook) : []
    if (!others.length) return ''
    const name = fileName(lastBook.path)
    return others.some((b) => fileName(b.path) === name) ? `in ${fileName(folder(lastBook.path))}` : name
  })

  async function loadRecent() {
    try {
      recent = (await RecentBooks()) || []
    } catch (e) {
      recent = []
    }
  }
  loadRecent()

  async function loadAppOptions() {
    try {
      appOptions = (await AppOptions()) || {}
    } catch (e) {
      appOptions = {}
    }
  }
  loadAppOptions()

  // The first-run wizard, shown once (before settings.json exists), or
  // again from App Options.
  let showSetup = $state(false)
  NeedsSetup().then((need) => (showSetup = need)).catch(() => {})

  // A book opened from the file manager (named on the command line).
  StartFile().then((path) => path && openPath(path)).catch(() => {})

  async function setupDone(values) {
    await guard(async () => {
      await FinishSetup(values || {})
      showSetup = false
      await loadAppOptions()
    })
  }

  function runSetupAgain() {
    optionsDialog = null
    showSetup = true
  }

  // App Options → Appearance shows a choice at once; closing without saving
  // puts back the one in use.
  let systemMode = $state('')
  let previewing = false
  $effect(() => {
    const t = optionsDialog?.['appearance.theme']
    if (!t) return
    if (!systemMode) {
      SystemTheme().then((m) => (systemMode = m)).catch(() => {})
      return
    }
    if (!previewing && t === appOptions['appearance.theme']) return
    previewing = true
    applyTheme(t === 'system' ? systemMode : t)
  })
  $effect(() => {
    if (optionsDialog === null && previewing) {
      previewing = false
      Theme().then(applyTheme).catch(() => {})
    }
  })

  async function chooseBooksFolder() {
    await guard(async () => {
      const dir = await ChooseBooksFolder(optionsDialog['books.folder'] || '')
      if (dir) optionsDialog['books.folder'] = dir
    })
  }

  // The open book's own options (Book Options), which win over appOptions.
  let bookOwn = $state({})
  let bookOptsDialog = $state(null) // { title, own, app, tab } while Book Options is open
  $effect(() => {
    const path = book?.path
    if (!path) {
      bookOwn = {}
      return
    }
    missingLang = ''
    BookOptions().then((i) => {
      if (book?.path !== path) return
      bookOwn = i.own || {}
      checkLanguage(path, bookOwn['spelling.language'] ?? i.app['spelling.language'])
    }).catch(() => (bookOwn = {}))
  })

  // When a book opens: is the dictionary for its language on this computer?
  // If not, MissingLanguage offers to download it.
  let missingLang = $state('')
  async function checkLanguage(path, lang) {
    await loadLanguages()
    if (book?.path === path && lang && languages.length && !languages.some((l) => l.code === lang)) missingLang = lang
  }
  // The open book's text styles (character fonts, Book Options → Fonts),
  // read when a book opens; their fonts are put into the page at once.
  let textStyles = $state([])
  let stylesPath = '' // the book they are for
  let editorKey = $state(0) // raised to reload the open scene from the file
  $effect(() => {
    const path = book?.path || ''
    if (path === stylesPath) return
    stylesPath = path
    textStyles = []
    applyTextStyles([], true)
    if (!path) return
    TextStyles().then((i) => {
      if (stylesPath !== path) return
      textStyles = i.styles || []
      applyTextStyles(textStyles, false)
    }).catch(() => {})
  })

  // opt is an option's value for the open book: its own, else the App Options'.
  const opt = (name) => (name in bookOwn ? bookOwn[name] : appOptions[name])

  // How an option's value reads, for "Mother uses its own value: …".
  const OPTION_TEXT = {
    'spelling.as_you_type': { true: 'On', false: 'Off' },
    'editor.formatting_marks': { hidden: 'Never shown', cursor: 'Shown where the cursor is', shown: 'Always shown' },
    'revisions.auto_delete': { never: 'Never deleted', '30d': 'After 30 days', '90d': 'After 90 days', '1y': 'After 1 year' },
    'backup.interval': { off: 'Never while writing', '10m': 'Every 10 minutes', '15m': 'Every 15 minutes', '30m': 'Every 30 minutes', '1h': 'Every hour', '2h': 'Every 2 hours' },
    'backup.on_exit': { true: 'On', false: 'Off' },
  }
  // Options kept for a feature not built yet: shown greyed out, not changeable.
  const NOT_YET = new Set(['spelling.as_you_type'])

  const loadLanguages = () => InstalledDictionaries().then((l) => (languages = l || [])).catch(() => {})
  loadLanguages()

  // useLanguage is "Use" in Tools → Dictionaries: the open book's language,
  // or with no book open the App Options' (for new books). With App Options
  // open it is only chosen there, and Save saves it. It returns what
  // happened, for the window to show.
  async function useLanguage(code) {
    const name = languageName(code, languages)
    if (optionsDialog) {
      optionsDialog['spelling.language'] = code
      return `${name} is chosen. Save App Options to use it.`
    }
    if (book) {
      await setBookLanguage(code)
      return `“${book.meta.title || book.name}” is now checked in ${name}.`
    }
    await SetAppOptions({ 'spelling.language': code })
    await loadAppOptions()
    return `New books will start in ${name}.`
  }

  // setBookLanguage saves the open book's language in the book itself, so it
  // stays when App Options change, and on another computer.
  async function setBookLanguage(code) {
    const own = { ...bookOwn, 'spelling.language': code }
    await SetBookOptions(own)
    bookOwn = own
  }

  // A book from before books had a language gets the one it is first
  // checked in.
  function languageChecked(code) {
    if (!('spelling.language' in bookOwn)) guard(() => setBookLanguage(code))
  }

  const optionText = (name, v) => name === 'spelling.language' ? languageName(v, languages) : OPTION_TEXT[name]?.[String(v)] ?? String(v)

  async function openBookOptions(tab) {
    if (!book) return
    await guard(async () => {
      const i = await BookOptions()
      const f = await TextStyles()
      for (const font of f.fonts || []) loadFont(font.id)
      bookOptsDialog = {
        title: i.title, own: { ...(i.own || {}) }, app: i.app || {}, tab: typeof tab === 'string' ? tab : 'writing',
        styles: (f.styles || []).map((s) => ({ ...s })), fonts: f.fonts || [], removed: [],
      }
    })
  }

  // ----- Book Options → Fonts (character fonts) -----

  function addStyle() {
    bookOptsDialog.styles.push({ class: '', name: '', fontId: 0 })
    tick().then(() => document.querySelector('.stylerow:last-of-type input')?.focus())
  }

  async function pickFont(s, e) {
    const sel = e.currentTarget
    const v = sel.value
    if (v !== 'add') {
      s.fontId = +v
      return
    }
    sel.value = String(s.fontId || 0)
    await guard(async () => {
      const font = await ChooseFontFile()
      if (!font) return
      loadFont(font.id)
      bookOptsDialog.fonts.push(font)
      s.fontId = font.id
      if (!s.name.trim()) s.name = font.name.replace(/\.[^.]+$/, '')
    })
  }

  // removeStyle takes a style out of the list; a saved one is listed below
  // it with how often it is used, until Save deletes it (or Undo).
  function removeStyle(i) {
    const [s] = bookOptsDialog.styles.splice(i, 1)
    if (!s.class) return
    const entry = { ...s, uses: null }
    bookOptsDialog.removed.push(entry)
    TextStyleUses(s.class).then((n) => {
      const r = bookOptsDialog?.removed.find((r) => r.class === s.class)
      if (r) r.uses = n
    }).catch(() => {})
  }

  function undoRemove(r) {
    bookOptsDialog.removed = bookOptsDialog.removed.filter((x) => x !== r)
    bookOptsDialog.styles.push({ class: r.class, name: r.name, fontId: r.fontId })
  }


  // bv / setBv: the value shown in Book Options, and changing it (which
  // makes it the book's own).
  const bv = (name) => (name in bookOptsDialog.own ? bookOptsDialog.own[name] : bookOptsDialog.app[name])
  const setBv = (name, v) => { bookOptsDialog.own[name] = v }
  const resetBv = (name) => { delete bookOptsDialog.own[name] }

  async function saveBookOptions() {
    const own = { ...bookOptsDialog.own }
    if ('backup.keep' in own) {
      own['backup.keep'] = keepValue(own['backup.keep'])
      if (own['backup.keep'] === null) {
        bookOptsDialog.tab = 'backups'
        return
      }
    }
    const styles = bookOptsDialog.styles.map((s) => ({ ...s, name: s.name.trim() }))
    if (styles.some((s) => !s.name)) {
      bookOptsDialog.tab = 'fonts'
      bookOptsDialog.styleError = 'Every character needs a name.'
      return
    }
    await guard(async () => {
      await flushEditor()
      await SetBookOptions(own)
      bookOwn = own
      const saved = await SetTextStyles(styles)
      textStyles = saved.styles || []
      applyTextStyles(textStyles, false)
      bookOptsDialog = null
      if (saved.changed?.length) {
        // Deleted styles were taken out of these scenes: show the new text.
        if (saved.changed.includes(selectedId)) editorKey++
        await refresh()
      }
    })
  }

  // What Import From can read, e.g. "Word Document (.docx), OpenDocument Text (.odt)".
  let importFormats = $state([])
  ImportFormats().then((f) => (importFormats = f || [])).catch(() => {})
  const importNames = $derived(importFormats.map((f) => f.name).join(", "))
  const folderFormat = $derived(importFormats.find((f) => f.folder))

  const tree = $derived(book ? book.tree : [])

  // Open and closed rows in the sidebar: taken from the book file when a
  // book is opened (before its rows are drawn), saved back on each change.
  let viewPath = ''
  $effect.pre(() => {
    const path = book ? book.path : ''
    if (path === viewPath) return
    viewPath = path
    initTreeView(book ? book.closed : [], (ids) => guard(() => SetClosedNodes(ids)))
  })
  // A newly selected row is always shown: open the rows around it (e.g. a
  // scene added with "+ Scene" to a closed chapter). Only a change of
  // selection does this, so closing the selected row's chapter still works.
  $effect(() => {
    const id = selectedId
    untrack(() => {
      let r = id ? find(tree, id) : null
      while (r && r.parent) {
        setOpen(r.parent.id, true)
        r = find(tree, r.parent.id)
      }
    })
  })

  const sel = $derived(selectedId ? find(tree, selectedId) : null)
  const selNode = $derived(sel ? sel.node : null)
  const counts = $derived(countKinds(tree))

  // Where "+ Chapter" and "+ Scene" put new items, based on the selection.
  const chapterParent = $derived.by(() => {
    if (!selNode) return 0
    if (selNode.kind === 'part') return selNode.id
    if (selNode.kind === 'chapter') return sel.parent ? sel.parent.id : 0
    const ch = sel.parent && find(tree, sel.parent.id)
    return ch && ch.parent ? ch.parent.id : 0
  })
  const sceneParent = $derived.by(() => {
    if (!selNode) return 0
    if (selNode.kind === 'chapter') return selNode.id
    if (selNode.kind === 'scene') return sel.parent.id
    return 0
  })

  function fail(e) {
    error = String(e && e.message ? e.message : e)
  }

  async function guard(fn) {
    error = ''
    try {
      return await fn()
    } catch (e) {
      fail(e)
    }
  }

  async function refresh() {
    book = await Book()
    if (selectedId && !find(book.tree, selectedId)) selectedId = 0
  }

  // ----- file commands -----

  // mode: 'empty' or 'import'. formatId: the File > Import From item used
  // ('' = any format the importers know).
  function startNew(mode = 'empty', formatId = '') {
    // The author name from App Options; failing that, the open book's author.
    const author = appOptions['author.name'] || (book ? book.meta.author : '')
    newDialog = { title: '', author, lang: appOptions['spelling.language'] || 'en_US', mode, formatId, preview: null }
    if (mode === 'import') chooseImport()
  }

  // Asks for the file (or folder) to import and shows what it will make.
  // Title and author are filled in from it (and can still be changed).
  async function chooseImport(formatId = newDialog.formatId) {
    const d = newDialog
    await guard(async () => {
      const p = await ChooseImportFile(formatId || '')
      if (!p || newDialog !== d) return // cancelled, or the dialog was closed
      d.preview = p
      d.title = p.title || p.name.replace(/\.[^.]+$/, '')
      if (p.author) d.author = p.author
    })
  }

  // A folder with a file that links to the others: use its order, or the
  // file names' ('').
  async function setImportOrder(index) {
    const d = newDialog
    const old = d.preview
    await guard(async () => {
      const p = await PreviewFolderBy(old.path, index)
      if (newDialog !== d || d.preview !== old) return
      d.preview = p
      if (d.title === old.title) d.title = p.title // not if the author typed one
    })
  }

  function plural(n, word) {
    return `${fmt(n)} ${word}${n === 1 ? '' : 's'}`
  }

  function importSummary(p) {
    const parts = []
    if (p.parts) parts.push(plural(p.parts, 'part'))
    parts.push(plural(p.chapters, 'chapter'), plural(p.scenes, 'scene'), plural(p.words, 'word'))
    if (p.images) parts.push(plural(p.images, 'image'))
    return parts.join(' · ')
  }

  // ----- options -----

  async function openAppOptions(tab) {
    await loadAppOptions()
    optionsDialog = { ...appOptions }
    if (typeof tab === 'string') optionsTab = tab
    try {
      backupInfo = await BackupInfo()
    } catch (e) {
      backupInfo = null
    }
  }

  // The backup folder shown in App Options: the chosen one or the default.
  const backupFolderShown = $derived(
    optionsDialog ? optionsDialog['backup.folder'] || backupInfo?.defaultFolder || '' : '')

  // Warn when the chosen folder is on the open book's drive.
  $effect(() => {
    const folder = optionsDialog ? optionsDialog['backup.folder'] || '' : null
    if (folder === null || !book) {
      sameDrive = false
      return
    }
    SameDriveAsBook(folder).then((v) => (sameDrive = v)).catch(() => (sameDrive = false))
  })

  // keepValue checks the number typed for backup.keep (null if it won't do).
  function keepValue(v) {
    const n = Number(v)
    return Number.isInteger(n) && n >= 1 && n <= 999 ? n : null
  }

  async function chooseBackupFolder() {
    await guard(async () => {
      const dir = await ChooseBackupFolder(optionsDialog['backup.folder'] || '')
      if (dir) optionsDialog['backup.folder'] = dir
    })
  }

  async function saveAppOptions() {
    const values = {
      'author.name': (optionsDialog['author.name'] || '').trim(),
      'books.folder': (optionsDialog['books.folder'] || '').trim(),
      'appearance.theme': optionsDialog['appearance.theme'] || 'system',
      'spelling.language': optionsDialog['spelling.language'] || 'en_US',
      'spelling.as_you_type': !!optionsDialog['spelling.as_you_type'],
      'editor.formatting_marks': optionsDialog['editor.formatting_marks'] || 'hidden',
      'backup.folder': (optionsDialog['backup.folder'] || '').trim(),
      'backup.interval': optionsDialog['backup.interval'] || '15m',
      'revisions.auto_delete': optionsDialog['revisions.auto_delete'] || 'never',
      'backup.on_exit': !!optionsDialog['backup.on_exit'],
      'backup.keep': keepValue(optionsDialog['backup.keep']),
    }
    if (values['backup.keep'] === null) {
      optionsTab = 'backups' // the field says what is wrong
      return
    }
    await guard(async () => {
      await SetAppOptions(values)
      optionsDialog = null
      await loadAppOptions()
    })
  }

  async function createBook() {
    const { title, author, lang } = newDialog
    await guard(async () => {
      await flushEditor()
      if (newDialog.mode === 'import') {
        if (!newDialog.preview) return
        const info = await ImportBook(newDialog.preview.path, title.trim(), author.trim())
        if (!info) return // cancelled in the file dialog
        newDialog = null
        await SetBookOptions({ 'spelling.language': lang })
        book = info
        selectedId = 0 // the book page, with its counts
        return
      }
      const info = await NewBook(title.trim(), author.trim())
      if (!info) return // cancelled in the file dialog
      newDialog = null
      await SetBookOptions({ 'spelling.language': lang })
      book = info
      // Open the starter scene (Chapter 1, Scene 1) so the writer can type at once.
      const ch = info.tree.find((n) => n.kind === 'chapter')
      selectedId = ch && ch.children.length ? ch.children[0].id : 0
    })
  }

  async function openBook() {
    await guard(async () => {
      await flushEditor()
      const info = await OpenBook()
      if (!info) return
      book = info
      selectedId = 0
    })
  }

  // Opens a book from the recent list (welcome screen or File > Open Recent).
  async function openPath(path) {
    await guard(async () => {
      await flushEditor()
      book = await OpenBookAt(path)
      selectedId = 0
    })
    loadRecent()
  }

  async function forget(path) {
    await guard(() => ForgetRecent(path))
    loadRecent()
  }

  function fileName(path) {
    return path.split(/[\\/]/).pop()
  }

  function folder(path) {
    const parts = path.split(/[\\/]/)
    parts.pop()
    return parts.join(path.includes('\\') ? '\\' : '/')
  }

  function when(iso) {
    const d = new Date(iso)
    if (isNaN(d)) return ''
    const days = Math.floor((Date.now() - d) / 86400000)
    if (days < 1 && new Date().toDateString() === d.toDateString()) return 'today'
    if (days < 2) return 'yesterday'
    if (days < 7) return `${days} days ago`
    return d.toLocaleDateString()
  }

  async function saveAs() {
    if (!book) return
    await guard(async () => {
      await flushEditor()
      const info = await SaveBookAs()
      if (info) book = info
    })
  }

  async function closeBook() {
    await guard(async () => {
      await flushEditor()
      await CloseBook()
      book = null
      selectedId = 0
      loadRecent()
    })
  }

  // ----- backups -----

  function backupTime(st) {
    if (!st || !st.time) return ''
    const d = new Date(st.time)
    const today = d.toDateString() === new Date().toDateString()
    const t = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
    return today ? t : `${d.toLocaleDateString()} ${t}`
  }

  function backupDone(st) {
    if (!st) return
    lastBackup = st
    if (!st.ok) error = st.error
    if (optionsDialog) BackupInfo().then((i) => (backupInfo = i)).catch(() => {})
  }

  async function backupNow() {
    if (!book) return
    await guard(async () => {
      await flushEditor()
      backupDone(await BackupNow())
    })
  }

  async function restoreBackup() {
    await guard(async () => {
      await flushEditor()
      const info = await RestoreBackup()
      if (!info) return
      book = info
      selectedId = 0
      optionsDialog = null
    })
  }

  // The File menu (built in menu.go) sends its commands here.
  const menuCommands = {
    new: startNew,
    open: openBook,
    saveAs: () => book && saveAs(),
    close: () => book && closeBook(),
    appOptions: openAppOptions,
    bookOptions: openBookOptions,
    exportEpub: () => book && (exportEpubOpen = true),
    checkSpelling,
    dictionaries: () => (dictionariesOpen = true),
    backupNow,
    restoreBackup,
  }
  // Tools → Check Spelling (F7). Open already: it stays as it is. It
  // closes when the book is closed or another is opened.
  let spellBook = ''
  $effect(() => {
    const p = book ? book.path : ''
    if (p !== spellBook) {
      spellBook = p
      spellFor = ''
    }
  })
  function checkSpelling() {
    if (book && !document.querySelector('.backdrop')) spellFor = book.path
  }
  // F7 is also caught here, for when the focus is somewhere the menu's
  // shortcut doesn't reach; opening twice does nothing.
  window.addEventListener('keydown', (e) => {
    if (e.key === 'F7' && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) {
      e.preventDefault()
      checkSpelling()
    }
  })

  // On Windows the Options menu only shows "Ctrl+," in its label (see
  // menu.go), so the key is caught here. Elsewhere the menu handles it.
  if (navigator.userAgent.includes('Windows')) {
    window.addEventListener('keydown', (e) => {
      if (e.ctrlKey && !e.altKey && !e.shiftKey && e.key === ',') {
        e.preventDefault()
        openAppOptions()
      }
    }, true)
  }

  // ----- Edit menu, and Ctrl+Z / Ctrl+Y outside the text -----

  // A text box (a title, the author) with the focus gets the Edit menu's
  // commands; otherwise they go to the open scene.
  const isTextBox = (el) => el && (el.tagName === 'TEXTAREA' ||
    (el.tagName === 'INPUT' && /^(text|search|number|)$/.test(el.type || '')))

  async function editBox(el, cmd) {
    if (cmd === 'selectAll') return el.select()
    if (cmd !== 'paste') return document.execCommand(cmd)
    const text = (await readClipboard()).replace(/\r?\n/g, ' ')
    if (!text || el.readOnly) return
    if (!document.execCommand('insertText', false, text)) {
      el.setRangeText(text, el.selectionStart, el.selectionEnd, 'end')
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }
  }

  function runEdit(cmd) {
    const el = document.activeElement
    if (isTextBox(el)) editBox(el, cmd)
    else editCommand(cmd)
  }

  // The Edit menu greys out what cannot be used: it follows the focused
  // text box, or else the open scene; with neither, everything is off.
  let editStateSent = ''
  let editStateTimer = null
  function reportEditState() {
    clearTimeout(editStateTimer)
    editStateTimer = setTimeout(() => {
      const el = document.activeElement
      let c
      if (isTextBox(el)) {
        const sel = el.selectionStart !== el.selectionEnd
        c = { undo: !el.readOnly, redo: !el.readOnly, cut: sel && !el.readOnly, copy: sel, paste: !el.readOnly, selectAll: true }
        // In a dialog: the Windows/Linux Edit menu can't reach it (all off
        // there), but macOS's native one does (menu.go, SetEditState).
        if (el.closest('.backdrop')) c.dialog = true
      } else {
        const st = editCommand('state')
        c = st && st !== true
          ? { undo: st.undo, redo: st.redo, cut: st.selection, copy: st.selection, paste: true, selectAll: true }
          : { undo: false, redo: false, cut: false, copy: false, paste: false, selectAll: false }
      }
      const key = JSON.stringify(c)
      if (key === editStateSent) return
      editStateSent = key
      SetEditState(c).catch(() => {})
    }, 80)
  }
  onEditChanged(reportEditState)
  document.addEventListener('selectionchange', reportEditState)
  document.addEventListener('focusin', reportEditState)
  document.addEventListener('focusout', reportEditState)

  // Right-click in the scene or a text box: the Edit commands. (The
  // browser's own menu is off in the built app.)
  let contextMenu = $state(null) // { x, y, items }

  function openContextMenu(e) {
    const box = isTextBox(e.target) ? e.target : null
    const inScene = !box && e.target.closest?.('.cm-editor')
    if (!box && !inScene) return
    e.preventDefault()
    let can
    if (box) {
      box.focus()
      can = { selection: box.selectionStart !== box.selectionEnd, undo: true, redo: true }
    } else {
      can = editCommand('state')
      if (!can || can === true) return
    }
    const mod = navigator.platform.includes('Mac') ? '⌘' : 'Ctrl+'
    const run = (cmd) => () => (box ? (box.focus(), editBox(box, cmd)) : editCommand(cmd))
    const ro = box && box.readOnly
    contextMenu = {
      x: e.clientX, y: e.clientY,
      items: [
        { label: 'Undo', shortcut: mod + 'Z', disabled: !can.undo || ro, run: run('undo') },
        { label: 'Redo', shortcut: mod + 'Y', disabled: !can.redo || ro, run: run('redo') },
        { separator: true },
        { label: 'Cut', shortcut: mod + 'X', disabled: !can.selection || ro, run: run('cut') },
        { label: 'Copy', shortcut: mod + 'C', disabled: !can.selection, run: run('copy') },
        { label: 'Paste', shortcut: mod + 'V', disabled: ro, run: run('paste') },
        { separator: true },
        { label: 'Select All', shortcut: mod + 'A', run: run('selectAll') },
      ],
    }
  }
  window.addEventListener('contextmenu', openContextMenu)

  // Ctrl+Z / Ctrl+Y (and Ctrl+Shift+Z) undo and redo in the open scene even
  // when the focus is elsewhere (the sidebar, a toolbar button), as the
  // Undo and Redo buttons do. Text boxes and the scene keep their own.
  window.addEventListener('keydown', (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey) return
    const k = e.key.toLowerCase()
    const cmd = k === 'z' ? (e.shiftKey ? 'redo' : 'undo') : k === 'y' && !e.shiftKey ? 'redo' : ''
    if (!cmd) return
    const el = document.activeElement
    if (isTextBox(el) || el?.closest?.('.cm-editor') || document.querySelector('.backdrop')) return
    if (editCommand(cmd)) e.preventDefault()
  })

  try {
    EventsOn('edit', runEdit)
    EventsOn('menu', (cmd) => menuCommands[cmd]?.())
    EventsOn('menu:openRecent', (path) => openPath(path))
    EventsOn('open:file', (path) => openPath(path)) // opened from the file manager while running
    EventsOn('menu:import', (formatId) => startNew('import', formatId))
    EventsOn('backup', backupDone) // made by the timer or on closing a book
  } catch (e) {
    // Not running inside Wails.
  }

  // ----- tree commands -----

  async function add(kind, parentId) {
    await guard(async () => {
      const n = await AddNode(kind, parentId, '')
      await refresh()
      selectedId = n.id
    })
  }

  const actions = {
    select: (id) => (selectedId = id),
    add,
    move: (id, delta) => guard(async () => { await MoveNode(id, delta); await refresh() }),
    // Drag and drop: put id under parentId (0 = top level) at index (-1 = end).
    moveTo: (id, parentId, index) => guard(async () => { await MoveNodeTo(id, parentId, index); await refresh() }),
    tree: () => tree,
    rename: (id, title) => guard(async () => { await RenameNode(id, title); await refresh() }),
    remove: (node) => (confirmDelete = node),
    // Make a chapter a part; ask what to do with its scenes, if it has any.
    promote: (node) => (node.children?.length ? (confirmPromote = node) : doPromote(node, false)),
    // Make a part a chapter; its chapters move out after it (nothing is lost, so no question).
    demote: (node) => guard(async () => {
      await flushEditor()
      await DemoteToChapter(node.id)
      await refresh()
      setOpen(node.id, true)
      selectedId = node.id
    }),
    menu: (x, y, items) => (contextMenu = { x, y, items }),
  }

  // ----- sidebar keyboard -----

  // Keys in the sidebar work like a Windows tree view: Up/Down move through
  // the rows shown, Right opens a row (then goes into it), Left closes it
  // (then goes to its parent), Home/End jump to the top and bottom. Enter
  // on a scene moves into its text. The book row counts as the top row.
  function treeKey(e) {
    if (e.target !== e.currentTarget) return // e.g. typing in a rename box
    if (e.altKey || e.ctrlKey || e.metaKey || drag.active) return
    const rows = [{ node: null, parent: null }, ...visibleRows(tree)]
    const idOf = (r) => (r.node ? r.node.id : 0)
    let i = rows.findIndex((r) => idOf(r) === selectedId)
    if (i < 0) i = 0
    const cur = rows[i].node
    const hasKids = !!(cur && cur.children && cur.children.length)
    let next = null
    switch (e.key) {
      case 'ArrowDown':
        if (i < rows.length - 1) next = idOf(rows[i + 1])
        break
      case 'ArrowUp':
        if (i > 0) next = idOf(rows[i - 1])
        break
      case 'Home':
        next = 0
        break
      case 'End':
        next = idOf(rows[rows.length - 1])
        break
      case 'ArrowRight':
        if (!cur) { if (tree.length) next = tree[0].id }
        else if (hasKids && !isOpen(cur.id)) setOpen(cur.id, true)
        else if (hasKids) next = cur.children[0].id
        break
      case 'ArrowLeft':
        if (cur && hasKids && isOpen(cur.id)) setOpen(cur.id, false)
        else if (cur) next = rows[i].parent ? rows[i].parent.id : 0
        break
      case 'Enter':
        if (cur && holdsText(cur.kind)) focusEditor()
        break
      case 'F2':
        if (cur && !isMatter(cur.kind)) renameRequest.id = cur.id
        break
      default:
        return
    }
    e.preventDefault()
    if (next === null || next === selectedId) return
    keepFocusFor(next) // a scene reached this way leaves the focus here
    selectedId = next
    tick().then(() => {
      const el = next ? document.querySelector(`.row[data-id="${next}"]`) : document.querySelector('.bookrow')
      el?.scrollIntoView({ block: 'nearest' })
    })
  }

  async function doDelete() {
    const n = confirmDelete
    confirmDelete = null
    await guard(async () => {
      await flushEditor()
      await DeleteNode(n.id)
      await refresh()
    })
  }

  async function doPromote(n, keepScenes) {
    confirmPromote = null
    await guard(async () => {
      await flushEditor()
      await PromoteToPart(n.id, keepScenes)
      await refresh()
      setOpen(n.id, true)
      selectedId = n.id
    })
  }

  function promoteText(n) {
    const scenes = n.children.length
    const words = n.words ? `, ${fmt(n.words)} word${n.words === 1 ? '' : 's'}` : ''
    return `A part holds chapters, not text, and “${n.title}” has ${scenes} scene${scenes === 1 ? '' : 's'}${words}. ` +
      `Keep them in a new chapter “${n.title}” at the start of the part, or delete them?`
  }

  function deleteText(n) {
    const c = countKinds(n.children || [])
    const parts = []
    if (c.chapter) parts.push(`${c.chapter} chapter${c.chapter > 1 ? 's' : ''}`)
    if (c.scene) parts.push(`${c.scene} scene${c.scene > 1 ? 's' : ''}`)
    const inside = parts.length ? ` and the ${parts.join(' and ')} inside it` : ''
    const words = n.words ? ` (${fmt(n.words)} words)` : ''
    return `This deletes the ${n.kind} “${n.title}”${inside}${words}. It cannot be undone.`
  }

  // ----- book info -----

  let metaTimer
  function metaChanged() {
    clearTimeout(metaTimer)
    metaTimer = setTimeout(() => guard(() => SetMeta({ title: book.meta.title, author: book.meta.author })), 500)
  }

  function titleChanged(e) {
    const t = e.target.value.trim()
    if (t && t !== selNode.title) actions.rename(selNode.id, t)
  }

  function sceneSaved(id, words) {
    // Update word counts in the tree without reloading it.
    const r = find(book.tree, id)
    if (!r) return
    const diff = words - r.node.words
    if (!diff) return
    r.node.words = words
    let p = r.parent
    while (p) {
      p.words += diff
      p = find(book.tree, p.id)?.parent
    }
  }
</script>

<div class="app">
  <header>
    <div class="brand">Idea to Press <span class="dim ver">{version}</span></div>
    {#if book}<div class="file dim" title={book.path}>{book.name}</div>{/if}
    {#if book && lastBackup?.ok}
      <button class="link backedup dim" title="Backed up to {lastBackup.path}. Backup settings: App Options."
        onclick={() => openAppOptions('backups')}>Backed up {backupTime(lastBackup)}</button>
    {/if}
  </header>

  {#if error}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="error" onclick={() => (error = '')} title="Click to dismiss">{error}</div>
  {/if}

  {#if !book}
    <main class="welcome">
      <img class="appicon" src={appIcon} alt="" width="160" height="160" />
      <h1>Idea to Press</h1>
      <p class="dim">Write your book in parts, chapters and scenes. Each book is one file, saved as you type.</p>
      <div class="buttons">
        {#if lastBook}
          <button class="primary" onclick={() => openPath(lastBook.path)} title={lastBook.path}>
            Continue “{lastBook.title || fileName(lastBook.path)}”{lastBookFile ? ` (${lastBookFile})` : ''}
          </button>
          <button onclick={() => startNew()}>New book</button>
        {:else}
          <button class="primary" onclick={() => startNew()}>New book</button>
        {/if}
        <button onclick={() => startNew('import')} title={`Start a new book from another file: ${importNames}`}>Import…</button>
        <button onclick={openBook}>Open a book…</button>
      </div>
      {#if recent.length}
        <section class="recent">
          <h3>Recent books</h3>
          <ul>
            {#each recent as r (r.path)}
              <li class:missing={!r.exists}>
                <button class="open" disabled={!r.exists} onclick={() => openPath(r.path)} title={r.path}>
                  <span class="rtitle">{r.title || fileName(r.path)}</span>
                  <span class="dim rpath">{r.exists ? (twins(r).length ? fileName(r.path) + ' · ' : '') + folder(r.path) : 'File not found: ' + r.path}</span>
                </button>
                <span class="dim rwhen">{when(r.opened)}</span>
                <button class="icon" title="Remove from this list (the file is not deleted)"
                  onclick={() => forget(r.path)}>✕</button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      <p class="dim small">New Book, Open and Open Recent are also in the File menu.</p>
    </main>
  {:else}
    <div class="workspace">
      <aside>
        <div class="addbar">
          <button onclick={() => add('part', 0)} title="Add a part at the end of the book">+ Part</button>
          <button onclick={() => add('chapter', chapterParent)}
            title={chapterParent ? 'Add a chapter to the selected part' : 'Add a chapter at the top level'}>+ Chapter</button>
          <button onclick={() => add('scene', sceneParent)} disabled={!sceneParent}
            title={sceneParent ? 'Add a scene to the selected chapter' : 'Select a chapter first'}>+ Scene</button>
        </div>
        <!-- Takes the keyboard focus when a row is clicked, so the arrow keys work. -->
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="treebox" tabindex="0" role="tree" aria-label="Book contents" onkeydown={treeKey}>
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="bookrow" class:selected={selectedId === 0} onclick={() => (selectedId = 0)}>
            <span class="title">{book.meta.title || 'Untitled book'}</span>
            <span class="dim words">{fmt(totalWords(tree))}</span>
          </div>
          <ul class="tree">
            {#each tree as node, i (node.id)}
              <TreeNode {node} index={i} siblings={tree} {selectedId} {actions} />
            {/each}
          </ul>
        </div>
        {#if drag.active}
          <div class="drag-label" style="left: {drag.x + 14}px; top: {drag.y + 10}px">
            <span class="badge">{KIND_LABEL[drag.kind]}</span> {drag.title}
          </div>
        {/if}
        {#if !tree.some((n) => !isMatter(n.kind))}
          <p class="dim hint">Start with “+ Chapter”, or “+ Part” if your book is split into parts.</p>
        {/if}
      </aside>

      <main class="content">
        {#if !selNode}
          <section class="panel">
            <h2>Book</h2>
            <label for="meta-title">Title</label>
            <input id="meta-title" type="text" bind:value={book.meta.title} oninput={metaChanged} />
            <label for="meta-author">Author</label>
            <input id="meta-author" type="text" bind:value={book.meta.author} oninput={metaChanged} />
            <p class="dim stats">
              {counts.part} part{counts.part === 1 ? '' : 's'} ·
              {counts.chapter} chapter{counts.chapter === 1 ? '' : 's'} ·
              {counts.scene} scene{counts.scene === 1 ? '' : 's'} ·
              {fmt(totalWords(tree))} words
            </p>
            <p class="dim small">File: {book.path}</p>
            <Notes id={0} onerror={fail} />
          </section>
        {:else if holdsText(selNode.kind)}
          <div class="scenehead">
            <span class="badge">{KIND_LABEL[selNode.kind]}</span>
            {#key selNode.id}
              <input type="text" class="scenetitle" value={selNode.title} onchange={titleChanged}
                aria-label="{KIND_LABEL[selNode.kind]} title" />
            {/key}
            <span class="dim">{fmt(selNode.words)} words</span>
          </div>
          {#key editorKey}
          <Editor sceneId={selNode.id} page={selNode.kind === 'page'} marks={opt('editor.formatting_marks') || 'hidden'} onsaved={sceneSaved} onerror={fail}
            styles={textStyles} onfonts={() => openBookOptions('fonts')}
            onsplit={(id) => guard(async () => { await refresh(); selectedId = id })}
            onjoin={(id) => guard(async () => { selectedId = id; await refresh() })} />
          {/key}
        {:else if isMatter(selNode.kind)}
          <section class="panel">
            <h2>{selNode.title}</h2>
            <p class="dim">
              {#if selNode.kind === 'front'}
                The pages before Chapter 1: a title page, copyright, dedication, an epigraph, a foreword…
                The contents page is made when you publish, after these.
              {:else}
                The pages after the last chapter: acknowledgements, About the Author, Also by…
              {/if}
              They are published in this order and not counted in the book's words. A page with no text is
              left out of the ePub.
            </p>
            <h3>Pages</h3>
            {#if selNode.children.length}
              <ol class="children">
                {#each selNode.children as c (c.id)}
                  <li><button class="link" onclick={() => (selectedId = c.id)}>{c.title}</button>
                    <span class="dim">{c.words ? `${fmt(c.words)} words` : 'empty'}</span></li>
                {/each}
              </ol>
            {:else}
              <p class="dim">None yet.</p>
            {/if}
            <button onclick={() => add('page', selNode.id)}>+ Page</button>
            <Notes id={selNode.id} onerror={fail} />
          </section>
        {:else}
          <section class="panel">
            <h2>{KIND_LABEL[selNode.kind]}</h2>
            <label for="node-title">Title</label>
            {#key selNode.id}
              <input id="node-title" type="text" value={selNode.title} onchange={titleChanged} />
            {/key}
            <p class="dim stats">{fmt(selNode.words)} words</p>
            <h3>{KIND_LABEL[CHILD_KIND[selNode.kind]]}s</h3>
            {#if selNode.children.length}
              <ol class="children">
                {#each selNode.children as c (c.id)}
                  <li><button class="link" onclick={() => (selectedId = c.id)}>{c.title}</button>
                    <span class="dim">{fmt(c.words)} words</span></li>
                {/each}
              </ol>
            {:else}
              <p class="dim">None yet.</p>
            {/if}
            <button onclick={() => add(CHILD_KIND[selNode.kind], selNode.id)}>
              + {KIND_LABEL[CHILD_KIND[selNode.kind]]}
            </button>
            <Notes id={selNode.id} onerror={fail} />
          </section>
        {/if}
      </main>
    </div>
  {/if}
</div>

{#if newDialog}
  <Modal title="New book" onclose={() => (newDialog = null)}>
    <fieldset class="startwith">
      <legend>Start with</legend>
      <label><input type="radio" bind:group={newDialog.mode} value="empty" /> An empty book</label>
      <label><input type="radio" bind:group={newDialog.mode} value="import" /> An imported file</label>
    </fieldset>
    {#if newDialog.mode === 'import'}
      <div class="importfile">
        <button onclick={() => chooseImport(newDialog.formatId === folderFormat?.id ? '' : newDialog.formatId)}>Choose file…</button>
        {#if folderFormat}
          <button onclick={() => chooseImport(folderFormat.id)} title={folderFormat.name}>Choose folder…</button>
        {/if}
        <span class:dim={!newDialog.preview}>{newDialog.preview ? newDialog.preview.name : 'Nothing chosen'}</span>
      </div>
      {#if newDialog.preview}
        {#if newDialog.preview.indexFiles?.length}
          <label for="import-order">Do you have one file that links to the others, in order?</label>
          <select id="import-order" value={newDialog.preview.index} onchange={(e) => setImportOrder(e.currentTarget.value)}>
            {#each newDialog.preview.indexFiles as name}
              <option value={name}>Yes: {name}</option>
            {/each}
            <option value="">No, go by the file names</option>
          </select>
        {/if}
        <p class="importsum">Will make {importSummary(newDialog.preview)}.</p>
        {#each newDialog.preview.notes || [] as note}
          <p class="importnote">{note}</p>
        {/each}
      {:else}
        <p class="dim importhint">{importNames}. Headings become chapters (and parts), and scene breaks such as *** split chapters into scenes. In a folder, each file is a chapter.</p>
      {/if}
    {/if}
    <p class="dim">Next you will choose where to save the book file.</p>
    <label for="new-title">Title</label>
    <!-- svelte-ignore a11y_autofocus -->
    <input id="new-title" type="text" bind:value={newDialog.title} autofocus
      onkeydown={(e) => e.key === 'Enter' && createBook()} />
    <label for="new-author">Author</label>
    <input id="new-author" type="text" bind:value={newDialog.author}
      onkeydown={(e) => e.key === 'Enter' && createBook()} />
    <label for="new-lang">Language</label>
    <select id="new-lang" bind:value={newDialog.lang}>
      {#each bookLanguages(languages) as [code, name] (code)}<option value={code}>{name}</option>{/each}
    </select>
    {#snippet footer()}
      <button onclick={() => (newDialog = null)}>Cancel</button>
      <button class="primary" onclick={createBook}
        disabled={newDialog.mode === 'import' && !newDialog.preview}>Create…</button>
    {/snippet}
  </Modal>
{/if}

{#if optionsDialog}
  <Modal title="App Options" onclose={() => (optionsDialog = null)}>
    <p class="dim">Default settings for every book.</p>
    <div class="tabs" role="tablist">
      {#each [['general', 'General'], ['writing', 'Writing'], ['appearance', 'Appearance'], ['backups', 'Backups']] as [id, label]}
        <button role="tab" class="tab" class:active={optionsTab === id} aria-selected={optionsTab === id}
          onclick={() => (optionsTab = id)}>{label}</button>
      {/each}
    </div>
    <div class="tabbody">
    {#if optionsTab === 'general'}
      <label for="opt-author">Author name</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="opt-author" type="text" bind:value={optionsDialog['author.name']} autofocus
        placeholder="Your name as it appears on your books"
        onkeydown={(e) => e.key === 'Enter' && saveAppOptions()} />
      <p class="dim hint-small">Filled in as the author of each new book.</p>
      <label for="opt-booksfolder">Folder for your books</label>
      <div class="folderrow">
        <input id="opt-booksfolder" type="text" readonly value={optionsDialog['books.folder'] || ''}
          placeholder="Wherever you choose each time" title={optionsDialog['books.folder'] || ''} />
        <button onclick={chooseBooksFolder}>Choose…</button>
      </div>
      {#if optionsDialog['books.folder']}
        <button class="link small" onclick={() => (optionsDialog['books.folder'] = '')}>Don't use a folder</button>
      {/if}
      <p class="dim hint-small">New Book and Open start in this folder.</p>
      <p class="setupagain"><button class="link small" onclick={runSetupAgain}>Run the setup wizard again…</button></p>
    {:else if optionsTab === 'writing'}
      <label for="opt-lang">Spelling language</label>
      <select id="opt-lang" bind:value={optionsDialog['spelling.language']}>
        {@render languageChoices(optionsDialog['spelling.language'])}
      </select>
      <button class="link small" onclick={() => (dictionariesOpen = true)}>More languages…</button>
      <p class="dim hint-small">Filled in as the language of each new book.</p>
      {#if book && 'spelling.language' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('spelling.language', bookOwn['spelling.language'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
      <label class="check unavailable">
        <input type="checkbox" bind:checked={optionsDialog['spelling.as_you_type']} disabled={NOT_YET.has('spelling.as_you_type')} />
        Check spelling as you type
      </label>
      <p class="dim hint-small">Not available yet. For now, use Tools → Check Spelling (F7).</p>
      <fieldset class="marksopt">
        <legend>Formatting marks</legend>
        <label class="check"><input type="radio" value="hidden" bind:group={optionsDialog['editor.formatting_marks']} />
          Never show them</label>
        <label class="check"><input type="radio" value="cursor" bind:group={optionsDialog['editor.formatting_marks']} />
          Show them where the cursor is</label>
        <label class="check"><input type="radio" value="shown" bind:group={optionsDialog['editor.formatting_marks']} />
          Always show them (plain Markdown)</label>
      </fieldset>
      {#if book && 'editor.formatting_marks' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('editor.formatting_marks', bookOwn['editor.formatting_marks'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
      <p class="dim hint-small">
        Scenes are kept as Markdown, where **two stars** make text bold. With the marks hidden the
        text looks as it will in the book; use the toolbar or Ctrl+B and Ctrl+I to format it.
      </p>
      <label for="opt-revdel">Delete scene versions older than</label>
      <select id="opt-revdel" bind:value={optionsDialog['revisions.auto_delete']}>
        <option value="never">Never delete them</option>
        <option value="30d">30 days</option>
        <option value="90d">90 days</option>
        <option value="1y">1 year</option>
      </select>
      <p class="dim hint-small">A version of a scene is saved each time you leave it after changing it.
        Old ones are deleted when a book is opened; each scene always keeps its newest version.</p>
      {#if book && 'revisions.auto_delete' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('revisions.auto_delete', bookOwn['revisions.auto_delete'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
    {:else if optionsTab === 'appearance'}
      <p class="appearance-head">Light or dark</p>
      <ThemePicker name="opt-theme" bind:value={optionsDialog['appearance.theme']} />
      <p class="dim hint-small">The window changes as you choose; Cancel puts it back.</p>
    {:else}
      <label for="opt-bfolder">Backup folder</label>
      <div class="folderrow">
        <input id="opt-bfolder" type="text" readonly value={backupFolderShown} title={backupFolderShown} />
        <button onclick={chooseBackupFolder}>Choose…</button>
      </div>
      {#if optionsDialog['backup.folder']}
        <button class="link small" onclick={() => (optionsDialog['backup.folder'] = '')}>Use the default folder</button>
      {/if}
      {#if sameDrive}
        <p class="warn">This folder is on the same drive as the open book. If that drive fails, the backups
          go with it: a USB drive, another disk or a synced folder (OneDrive, Dropbox) is safer.</p>
      {:else}
        <p class="dim hint-small">A folder on another drive, or a synced folder (OneDrive, Dropbox), keeps
          your book safe if this drive fails.</p>
      {/if}
      <label for="opt-binterval">Back up every</label>
      <select id="opt-binterval" bind:value={optionsDialog['backup.interval']}>
        <option value="10m">10 minutes</option>
        <option value="15m">15 minutes</option>
        <option value="30m">30 minutes</option>
        <option value="1h">hour</option>
        <option value="2h">2 hours</option>
        <option value="off">Never while writing</option>
      </select>
      <p class="dim hint-small">Only when the book has changed since its last backup.</p>
      {#if book && 'backup.interval' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('backup.interval', bookOwn['backup.interval'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
      <label class="check">
        <input type="checkbox" bind:checked={optionsDialog['backup.on_exit']} />
        Also back up when a book is closed or the app quits
      </label>
      {#if book && 'backup.on_exit' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('backup.on_exit', bookOwn['backup.on_exit'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
      <label for="opt-bkeep">Backups to keep for each book</label>
      <div class="keeprow">
        <input id="opt-bkeep" type="number" min="1" max="999" step="1" bind:value={optionsDialog['backup.keep']} />
        <span class="dim">newest, from 1 to 999</span>
      </div>
      {#if keepValue(optionsDialog['backup.keep']) === null}
        <p class="warn">Type a whole number from 1 to 999.</p>
      {/if}
      <p class="dim hint-small">Plus one from each of the last seven days. Older ones are deleted.</p>
      {#if book && 'backup.keep' in bookOwn}<p class="override">{book.meta.title || 'This book'} uses its own value: {optionText('backup.keep', bookOwn['backup.keep'])}. <button class="link small" onclick={() => { optionsDialog = null; openBookOptions() }}>Book Options…</button></p>{/if}
      <div class="lastbackup">
        {#if !book}
          <span class="dim">Open a book to back it up.</span>
        {:else if backupInfo?.last?.time && !backupInfo.last.ok}
          <span class="bad">Last backup failed at {backupTime(backupInfo.last)}.</span>
        {:else if backupInfo?.last?.ok}
          <span class="dim">Last backup: {backupTime(backupInfo.last)} ({backupInfo.count} kept for this book).</span>
        {:else}
          <span class="dim">{backupInfo?.count ? `${backupInfo.count} backups of this book in the folder.` : 'No backups of this book yet.'}</span>
        {/if}
        <span class="grow"></span>
        <button onclick={restoreBackup} title="Open a backup as a new book; nothing is overwritten">Restore…</button>
        <button onclick={backupNow} disabled={!book}>Back Up Now</button>
      </div>
      <p class="dim hint-small">Back Up Now and Restore use the folder already saved; Save first if you changed it.</p>
    {/if}
    </div>
    {#snippet footer()}
      <button onclick={() => (optionsDialog = null)}>Cancel</button>
      <button class="primary" onclick={saveAppOptions}>Save</button>
    {/snippet}
  </Modal>
{/if}

{#snippet languageChoices(chosen)}
  {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
  {#if !languages.some((l) => l.code === chosen)}<option value={chosen}>{languageName(chosen)} (not installed)</option>{/if}
{/snippet}

{#snippet follows(name)}
  {#if name in bookOptsDialog.own}
    <p class="setfor"><span class="dot">●</span> Set for this book
      <button class="link small" onclick={() => resetBv(name)} aria-label="Reset: follow the App Options again"
        title="Follow the App Options again ({optionText(name, bookOptsDialog.app[name])})">Reset</button></p>
  {:else}
    <p class="dim following">Following App Options</p>
  {/if}
{/snippet}

{#if bookOptsDialog}
  <Modal title="Book Options: {bookOptsDialog.title || 'Untitled'}" onclose={() => (bookOptsDialog = null)}>
    <p class="bookband">Settings here override the App Options for this book only. Anything not changed here
      follows the App Options.</p>
    <div class="tabs" role="tablist">
      {#each [['writing', 'Writing'], ['fonts', 'Character fonts'], ['backups', 'Backups']] as [id, label]}
        <button role="tab" class="tab" class:active={bookOptsDialog.tab === id} aria-selected={bookOptsDialog.tab === id}
          onclick={() => (bookOptsDialog.tab = id)}>{label}</button>
      {/each}
    </div>
    <div class="tabbody">
    {#if bookOptsDialog.tab === 'writing'}
      <div class="bookopt" class:own={'spelling.language' in bookOptsDialog.own}>
        <label for="bopt-lang">Spelling language</label>
        <select id="bopt-lang" value={bv('spelling.language')} onchange={(e) => setBv('spelling.language', e.currentTarget.value)}>
          {@render languageChoices(bv('spelling.language'))}
        </select>
        <button class="link small" onclick={() => (dictionariesOpen = true)}>More languages…</button>
        {@render follows('spelling.language')}
      </div>
      <div class="bookopt">
        <label class="check unavailable">
          <input type="checkbox" checked={bv('spelling.as_you_type')} disabled={NOT_YET.has('spelling.as_you_type')}
            onchange={(e) => setBv('spelling.as_you_type', e.currentTarget.checked)} />
          Check spelling as you type
        </label>
        <p class="dim following">Not available yet. For now, use Tools → Check Spelling (F7).</p>
      </div>
      <div class="bookopt" class:own={'editor.formatting_marks' in bookOptsDialog.own}>
        <fieldset class="marksopt">
          <legend>Formatting marks</legend>
          {#each [['hidden', 'Never show them'], ['cursor', 'Show them where the cursor is'], ['shown', 'Always show them (plain Markdown)']] as [v, label]}
            <label class="check"><input type="radio" name="book-marks" value={v} checked={bv('editor.formatting_marks') === v}
              onchange={() => setBv('editor.formatting_marks', v)} /> {label}</label>
          {/each}
        </fieldset>
        {@render follows('editor.formatting_marks')}
      </div>
      <div class="bookopt" class:own={'revisions.auto_delete' in bookOptsDialog.own}>
        <label for="bopt-revdel">Delete scene versions older than</label>
        <select id="bopt-revdel" value={bv('revisions.auto_delete')} onchange={(e) => setBv('revisions.auto_delete', e.currentTarget.value)}>
          <option value="never">Never delete them</option>
          <option value="30d">30 days</option>
          <option value="90d">90 days</option>
          <option value="1y">1 year</option>
        </select>
        {@render follows('revisions.auto_delete')}
      </div>
    {:else if bookOptsDialog.tab === 'fonts'}
      <p class="fontsintro">Give a character their own font: a dragon's words, an alien language, a letter
        in someone's handwriting. In a scene, select what they say and pick them from the toolbar's list.
        These belong to this book only.</p>
      {#each bookOptsDialog.styles as s, i (s)}
        <div class="stylerow">
          <input type="text" placeholder="Character, e.g. Xipo the dragon" bind:value={s.name} aria-label="Character"
            oninput={() => (bookOptsDialog.styleError = '')} />
          <select value={String(s.fontId || 0)} onchange={(e) => pickFont(s, e)} aria-label="Font for {s.name || 'this character'}">
            <option value="0">Normal font</option>
            {#each bookOptsDialog.fonts as f}<option value={String(f.id)}>{f.name}</option>{/each}
            <option value="add">Add a font file…</option>
          </select>
          <button class="icon" onclick={() => removeStyle(i)} title="Remove this character" aria-label="Remove {s.name || 'this character'}">✕</button>
        </div>
        <p class="fontsample" style="font-family: {s.fontId ? fontCss(s.fontId) : 'Georgia, serif'}">
          {s.name.trim() || 'Sample'}: The quick brown fox jumps over the lazy dog. 0123456789</p>
      {:else}
        <p class="dim hint-small">No characters yet.</p>
      {/each}
      {#if bookOptsDialog.styleError}<p class="warn">{bookOptsDialog.styleError}</p>{/if}
      <button onclick={addStyle}>+ Add a character</button>
      {#each bookOptsDialog.removed as r}
        <p class="warn"><strong>{r.name}</strong> will be removed when you save{#if r.uses === null}.{:else if r.uses === 0}; it is not used in any scene.{:else}:
          it is used {r.uses} {r.uses === 1 ? 'time' : 'times'}, and that text goes back to the normal font.{/if}
          <button class="link small" onclick={() => undoRemove(r)}>Undo</button></p>
      {/each}
      <p class="dim hint-small">Font files (.ttf, .otf, .woff, .woff2) are stored in the book file, so it looks the same on
        any computer. Before publishing, check that each font's licence allows embedding it in an e-book.</p>
    {:else}
      <div class="bookopt" class:own={'backup.interval' in bookOptsDialog.own}>
        <label for="bopt-binterval">Back up every</label>
        <select id="bopt-binterval" value={bv('backup.interval')} onchange={(e) => setBv('backup.interval', e.currentTarget.value)}>
          <option value="10m">10 minutes</option>
          <option value="15m">15 minutes</option>
          <option value="30m">30 minutes</option>
          <option value="1h">hour</option>
          <option value="2h">2 hours</option>
          <option value="off">Never while writing</option>
        </select>
        {@render follows('backup.interval')}
      </div>
      <div class="bookopt" class:own={'backup.on_exit' in bookOptsDialog.own}>
        <label class="check">
          <input type="checkbox" checked={bv('backup.on_exit')} onchange={(e) => setBv('backup.on_exit', e.currentTarget.checked)} />
          Also back up when this book is closed or the app quits
        </label>
        {@render follows('backup.on_exit')}
      </div>
      <div class="bookopt" class:own={'backup.keep' in bookOptsDialog.own}>
        <label for="bopt-bkeep">Backups to keep</label>
        <div class="keeprow">
          <input id="bopt-bkeep" type="number" min="1" max="999" step="1" value={bv('backup.keep')}
            oninput={(e) => setBv('backup.keep', e.currentTarget.value)} />
          <span class="dim">newest, from 1 to 999</span>
        </div>
        {#if 'backup.keep' in bookOptsDialog.own && keepValue(bookOptsDialog.own['backup.keep']) === null}
          <p class="warn">Type a whole number from 1 to 999.</p>
        {/if}
        {@render follows('backup.keep')}
      </div>
      <p class="dim hint-small">The backup folder is the same for every book: App Options.</p>
    {/if}
    </div>
    {#snippet footer()}
      <button onclick={() => (bookOptsDialog = null)}>Cancel</button>
      <button class="primary" onclick={saveBookOptions}>Save</button>
    {/snippet}
  </Modal>
{/if}

{#if showSetup}
  <Setup defaults={appOptions} onfinish={setupDone} />
{/if}

{#if contextMenu}
  <ContextMenu {...contextMenu} onclose={() => (contextMenu = null)} />
{/if}

{#if book && spellFor === book.path}
  {#key opt('spelling.language')}
    <SpellCheck {tree} bookPath={book.path} {selectedId} onerror={fail} onclose={() => (spellFor = '')}
      lang={opt('spelling.language')} langName={languageName(opt('spelling.language'), languages)}
      ondictionaries={() => (dictionariesOpen = true)} onchecked={languageChecked}
      open={(id) => { keepFocusFor(id); selectedId = id }} />
  {/key}
{/if}

{#if exportEpubOpen && book}
  <ExportEpub onclose={() => (exportEpubOpen = false)} flush={flushEditor}
    onmatter={() => (selectedId = tree.find((n) => n.kind === 'front')?.id || 0)} />
{/if}

{#if confirmPromote}
  <Modal title="Make “{confirmPromote.title}” a part?" onclose={() => (confirmPromote = null)}>
    <p>{promoteText(confirmPromote)}</p>
    <p class="dim">The chapters after it, up to the next part, go inside the new part.</p>
    {#snippet footer()}
      <button onclick={() => (confirmPromote = null)}>Cancel</button>
      <button class="danger" onclick={() => doPromote(confirmPromote, false)}>Delete them</button>
      <button class="primary" onclick={() => doPromote(confirmPromote, true)}>Keep them</button>
    {/snippet}
  </Modal>
{/if}

{#if confirmDelete}
  <Modal title="Delete {confirmDelete.kind}?" onclose={() => (confirmDelete = null)}>
    <p>{deleteText(confirmDelete)}</p>
    {#snippet footer()}
      <button onclick={() => (confirmDelete = null)}>Cancel</button>
      <button class="primary danger-fill" onclick={doDelete}>Delete</button>
    {/snippet}
  </Modal>
{/if}

{#if book && missingLang && !showSetup}
  <MissingLanguage lang={missingLang} name={languageName(missingLang)}
    ondownloaded={loadLanguages} onclose={() => (missingLang = '')} />
{/if}

{#if dictionariesOpen}
  <Dictionaries current={optionsDialog ? optionsDialog['spelling.language'] : opt('spelling.language')}
    appLang={appOptions['spelling.language']} book={book && !optionsDialog ? book.meta.title || book.name : ''} onuse={bookOptsDialog ? null : useLanguage}
    onchange={loadLanguages} onclose={() => (dictionariesOpen = false)} />
{/if}

<style>
  .app { height: 100%; display: flex; flex-direction: column; }
  header {
    display: flex; align-items: center; gap: 8px;
    padding: 8px 12px; background: var(--panel); border-bottom: 1px solid var(--border);
  }
  .brand { font-weight: 700; }
  .ver { font-weight: 400; font-size: 12px; margin-left: 4px; }
  .file { margin-left: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .error {
    background: var(--danger); color: #fff; padding: 8px 14px; cursor: pointer;
  }
  .welcome {
    flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center;
    text-align: center; padding: 24px;
  }
  .welcome .appicon {
    width: 160px; height: 160px; margin-bottom: 12px;
    filter: drop-shadow(0 6px 16px rgba(0, 0, 0, 0.35));
  }
  .welcome h1 { font-family: Georgia, serif; font-size: 34px; margin: 0 0 8px; }
  .welcome .buttons { display: flex; gap: 10px; margin-top: 16px; }
  .welcome .buttons button { padding: 9px 18px; }
  .recent { width: min(560px, 90vw); margin-top: 28px; text-align: left; }
  .recent h3 { font-size: 13px; color: var(--text-dim); margin: 0 0 6px 4px; font-weight: 600; }
  .recent ul { list-style: none; margin: 0; padding: 0; }
  .recent li { display: flex; align-items: center; gap: 8px; border-radius: 8px; padding-right: 4px; }
  .recent li:hover { background: var(--hover); }
  .recent .open {
    flex: 1; min-width: 0; display: flex; flex-direction: column; align-items: flex-start;
    background: none; border: none; padding: 7px 10px; text-align: left;
  }
  .recent .open:hover:not(:disabled) { background: none; }
  .recent .rtitle { font-weight: 600; font-family: Georgia, serif; font-size: 15px; }
  .recent .rpath { font-size: 11px; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .recent .rwhen { font-size: 12px; flex: none; }
  .recent li.missing .rtitle { text-decoration: line-through; color: var(--text-dim); }
  .welcome .small { margin-top: 24px; }
  .workspace { flex: 1; min-height: 0; display: flex; }
  aside {
    width: 320px; flex: none; overflow-y: auto; padding: 10px 8px;
    background: var(--panel); border-right: 1px solid var(--border);
  }
  .addbar { display: flex; gap: 6px; margin-bottom: 10px; }
  .addbar button { flex: 1; padding: 5px 4px; }
  .bookrow {
    display: flex; align-items: center; gap: 6px; height: 32px; padding: 0 8px;
    border-radius: 6px; cursor: pointer; font-weight: 700; font-family: Georgia, serif; font-size: 15px;
  }
  .bookrow:hover { background: var(--hover); }
  .bookrow.selected { background: var(--select); }
  .bookrow .title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .words { font-size: 11px; font-weight: 400; font-family: system-ui, sans-serif; }
  .tree { list-style: none; margin: 0; padding: 0; }
  /* While the sidebar has the keyboard focus, the selected row is outlined. */
  .treebox { outline: none; }
  .treebox:focus .bookrow.selected, .treebox:focus :global(.row.selected) {
    box-shadow: inset 0 0 0 1px var(--accent);
  }
  .drag-label {
    position: fixed; z-index: 50; pointer-events: none; max-width: 260px;
    padding: 4px 8px; border-radius: 6px; font-size: 13px;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
    background: var(--panel-2); border: 1px solid var(--border); box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
  }
  :global(body.tree-dragging), :global(body.tree-dragging *) { cursor: grabbing !important; }
  :global(body.tree-dragging.tree-nodrop), :global(body.tree-dragging.tree-nodrop *) { cursor: no-drop !important; }
  .hint { padding: 8px; font-size: 13px; }
  .content { flex: 1; min-width: 0; display: flex; flex-direction: column; background: var(--editor-bg); }
  .panel { max-width: 560px; padding: 28px 36px; overflow-y: auto; }
  .panel h2 { margin: 0 0 4px; font-family: Georgia, serif; }
  .panel h3 { margin: 24px 0 8px; font-size: 14px; }
  .stats { margin-top: 16px; }
  .small { font-size: 12px; word-break: break-all; }
  /* New book dialog: empty book or imported file. */
  .startwith { border: none; padding: 0; margin: 0 0 12px; display: flex; gap: 18px; align-items: center; }
  .startwith legend { float: left; margin-right: 6px; font-weight: 600; }
  .startwith label { display: inline-flex; align-items: center; gap: 6px; margin: 0; font-weight: 400; }
  .importfile { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; }
  .importfile span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .importsum { margin: 4px 0; }
  .importnote { margin: 2px 0; font-size: 13px; color: var(--text-dim); }
  .importnote::before { content: '⚠ '; }
  .importhint { font-size: 12px; margin: 4px 0 8px; }
  .children { padding-left: 22px; margin: 0 0 12px; }
  .children li { margin: 4px 0; }
  button.link { background: none; border: none; padding: 0; color: var(--accent); text-decoration: underline; }
  .scenehead {
    display: flex; align-items: center; gap: 10px;
    padding: 8px 14px; border-bottom: 1px solid var(--border); background: var(--panel);
  }
  .scenetitle { max-width: 420px; font-weight: 600; }
  .badge {
    font-size: 10px; text-transform: uppercase; letter-spacing: 0.04em;
    color: var(--text-dim); border: 1px solid var(--border); border-radius: 4px; padding: 0 4px;
  }
  .marksopt { border: none; padding: 0; margin: 14px 0 0; }
  .marksopt legend { padding: 0; margin-bottom: 4px; font-weight: 600; }
  .hint-small { font-size: 12px; margin: 4px 0 0; }
  .override { font-size: 12px; margin: 4px 0 0; padding: 4px 8px; border-left: 3px solid var(--accent); }
  .bookband {
    margin: 0 0 4px; padding: 10px 12px; border-radius: 6px; font-size: 13px;
    background: color-mix(in srgb, var(--accent) 16%, var(--panel)); border: 1px solid color-mix(in srgb, var(--accent) 35%, var(--border));
  }
  .fontsintro { font-size: 13px; margin: 8px 0 12px; }
  .stylerow { display: flex; align-items: center; gap: 6px; margin-top: 10px; }
  .stylerow input { flex: 1; min-width: 0; }
  .stylerow select { max-width: 200px; }
  .fontsample { margin: 4px 2px 8px; font-size: 17px; line-height: 1.4; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .bookopt { padding: 8px 10px 6px; margin: 6px 0; border-radius: 6px; border-left: 3px solid transparent; }
  .bookopt.own { border-left-color: var(--accent); background: color-mix(in srgb, var(--accent) 6%, transparent); }
  .bookopt > label:first-child { margin-top: 0; }
  .bookopt .marksopt { margin-top: 0; }
  .following, .setfor { font-size: 12px; margin: 4px 0 0; }
  .following { opacity: 0.7; }
  label.check.unavailable:has(input:disabled) { opacity: 0.5; cursor: default; }
  .setupagain { margin: 18px 0 0; }
  .appearance-head { font-weight: 600; margin: 14px 0 8px; }
  .setfor .dot { color: var(--accent); }
  .tabs { display: flex; gap: 2px; border-bottom: 1px solid var(--border); margin: 12px 0 4px; }
  .tab {
    background: none; border: 1px solid transparent; border-bottom: none; border-radius: 6px 6px 0 0;
    padding: 6px 14px; margin-bottom: -1px; color: var(--text-dim); cursor: pointer;
  }
  .tab.active { background: var(--panel); border-color: var(--border); color: var(--text); font-weight: 600; }
  .tabbody { min-height: 300px; }
  .folderrow { display: flex; gap: 6px; }
  .keeprow { display: flex; align-items: center; gap: 8px; }
  .keeprow input { width: 90px; }
  .folderrow input { flex: 1; min-width: 0; }
  .link.small { font-size: 12px; padding: 0; margin-top: 4px; }
  .warn { font-size: 12px; margin: 6px 0 0; padding: 6px 8px; border-radius: 6px;
    background: color-mix(in srgb, var(--danger) 15%, transparent); }
  .lastbackup { display: flex; align-items: center; gap: 6px; margin-top: 16px; font-size: 13px; }
  .lastbackup .grow { flex: 1; }
  .lastbackup button { white-space: nowrap; }
  .lastbackup .bad { color: var(--danger); }
  .backedup { margin-left: auto; font-size: 12px; }
  :global(button.danger-fill) { background: var(--danger); border-color: var(--danger); color: #fff; }
</style>
