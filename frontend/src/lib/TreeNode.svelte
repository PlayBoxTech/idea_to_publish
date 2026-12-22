<script>
  import TreeNode from './TreeNode.svelte'
  import { KIND_LABEL, CHILD_KIND, fmt, isMatter } from './tree.js'
  import { drag, beginDrag } from './drag.svelte.js'
  import { isOpen, setOpen, renameRequest } from './treeview.svelte.js'

  // actions: { select, add, move, moveTo, rename, remove, tree, menu }
  // siblings: the row's siblings, index its place among them.
  let { node, depth = 0, index, siblings, selectedId, actions } = $props()

  // Front Matter and Back Matter can't be renamed, moved or deleted, and
  // nothing can be moved past them.
  const fixed = $derived(isMatter(node.kind))
  const upOk = $derived(!fixed && index > 0 && !isMatter(siblings[index - 1].kind))
  const downOk = $derived(!fixed && index < siblings.length - 1 && !isMatter(siblings[index + 1].kind))

  const open = $derived(isOpen(node.id))
  let editing = $state(false)
  let draft = $state('')
  let inputEl = $state()

  const childKind = $derived(CHILD_KIND[node.kind])
  const hasChildren = $derived(node.children && node.children.length > 0)
  const dropShow = $derived(drag.active && drag.overId === node.id ? drag.show : '')

  function onPointerDown(e) {
    if (e.button !== 0 || editing || fixed || e.target.closest('button, input')) return
    beginDrag(e, node, actions)
  }

  // Holding a dragged item over a closed row that can take it opens the row.
  $effect(() => {
    if (dropShow === 'inside' && !open) {
      const t = setTimeout(() => setOpen(node.id, true), 600)
      return () => clearTimeout(t)
    }
  })

  function startRename() {
    if (fixed) return
    draft = node.title
    editing = true
    queueMicrotask(() => { inputEl?.focus(); inputEl?.select() })
  }

  // F2 or Rename in the right-click menu.
  $effect(() => {
    if (renameRequest.id === node.id) {
      renameRequest.id = 0
      startRename()
    }
  })

  // Right-click: the row's actions (the same as its buttons).
  function onContextMenu(e) {
    if (e.target.closest('input')) return // the rename box gets the Edit menu
    e.preventDefault()
    e.stopPropagation()
    const add = () => { setOpen(node.id, true); actions.add(childKind, node.id) }
    if (fixed) {
      actions.menu(e.clientX, e.clientY, [{ label: 'Add Page', run: add }])
      return
    }
    const items = [{ label: 'Rename', shortcut: 'F2', run: () => (renameRequest.id = node.id) }]
    if (childKind) {
      items.push({ label: `Add ${KIND_LABEL[childKind]}`, run: add })
    }
    if (node.kind === 'part') {
      items.push({ label: 'Make It a Chapter', run: () => actions.demote(node) })
    }
    if (node.kind === 'chapter') {
      // Asks first only if it holds scenes (a part can't).
      items.push({ label: node.children?.length ? 'Make It a Part…' : 'Make It a Part', run: () => actions.promote(node) })
    }
    items.push(
      { separator: true },
      { label: 'Move Up', disabled: !upOk, run: () => actions.move(node.id, -1) },
      { label: 'Move Down', disabled: !downOk, run: () => actions.move(node.id, 1) },
      { separator: true },
      { label: `Delete ${KIND_LABEL[node.kind]}…`, run: () => actions.remove(node) },
    )
    actions.menu(e.clientX, e.clientY, items)
  }

  function commit() {
    if (!editing) return
    editing = false
    const t = draft.trim()
    if (t && t !== node.title) actions.rename(node.id, t)
  }

  function onKey(e) {
    if (e.key === 'Enter') commit()
    else if (e.key === 'Escape') editing = false
  }
</script>

<li class={node.kind} class:matter={fixed} class:drop-after-all={dropShow === 'after-all'} style="--indent: {8 + depth * 16}px">
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="row"
    class:selected={selectedId === node.id}
    class:dragged={drag.active && drag.id === node.id}
    class:drop-before={dropShow === 'before'}
    class:drop-after={dropShow === 'after'}
    class:drop-first={dropShow === 'first-inside'}
    class:drop-inside={dropShow === 'inside'}
    data-id={node.id}
    data-open={open && hasChildren}
    style="padding-left: var(--indent)"
    onpointerdown={onPointerDown}
    onclick={() => actions.select(node.id)}
    ondblclick={startRename}
    oncontextmenu={onContextMenu}
    title={fixed ? `${node.title}: the pages ${node.kind === 'front' ? 'before Chapter 1' : 'after the last chapter'} (title page, copyright, acknowledgements…). Right-click to add one.`
      : 'Double-click (or F2) to rename, right-click for more, drag to move'}
  >
    {#if childKind}
      <button class="icon twisty" aria-label={open ? 'Collapse' : 'Expand'}
        onclick={(e) => { e.stopPropagation(); setOpen(node.id, !open) }}
        style:visibility={hasChildren ? 'visible' : 'hidden'}>{open ? '▾' : '▸'}</button>
    {:else}
      <span class="twisty-space"></span>
    {/if}
    {#if !fixed}<span class="badge">{KIND_LABEL[node.kind]}</span>{/if}
    {#if editing}
      <input type="text" bind:this={inputEl} bind:value={draft} onblur={commit} onkeydown={onKey}
        onclick={(e) => e.stopPropagation()} />
    {:else}
      <span class="title">{node.title || '(untitled)'}</span>
      {#if !fixed}<span class="words dim">{fmt(node.words)}</span>{/if}
    {/if}
    <span class="tools">
      {#if childKind}
        <button class="icon" title="Add {KIND_LABEL[childKind].toLowerCase()}"
          onclick={(e) => { e.stopPropagation(); setOpen(node.id, true); actions.add(childKind, node.id) }}>＋</button>
      {/if}
      {#if !fixed}
        <button class="icon" title="Move up" disabled={!upOk}
          onclick={(e) => { e.stopPropagation(); actions.move(node.id, -1) }}>↑</button>
        <button class="icon" title="Move down" disabled={!downOk}
          onclick={(e) => { e.stopPropagation(); actions.move(node.id, 1) }}>↓</button>
        <button class="icon" title="Rename" onclick={(e) => { e.stopPropagation(); startRename() }}>✎</button>
        <button class="icon del" title="Delete"
          onclick={(e) => { e.stopPropagation(); actions.remove(node) }}>✕</button>
      {/if}
    </span>
  </div>
  {#if open && hasChildren}
    <ul>
      {#each node.children as child, i (child.id)}
        <TreeNode node={child} depth={depth + 1} index={i} siblings={node.children} {selectedId} {actions} />
      {/each}
    </ul>
  {/if}
</li>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  li { list-style: none; position: relative; }
  .row {
    position: relative;
    display: flex; align-items: center; gap: 6px;
    height: 30px; padding-right: 6px;
    border-radius: 6px; cursor: pointer;
  }
  /* Drag and drop: the item being moved, and where it would land. */
  .row.dragged { opacity: 0.4; }
  .row.drop-inside { background: var(--select); box-shadow: inset 0 0 0 2px var(--accent); }
  .row.drop-before::before, .row.drop-after::after, .row.drop-first::after, li.drop-after-all::after {
    content: ''; position: absolute; left: var(--indent); right: 4px; height: 2px;
    background: var(--accent); border-radius: 1px; pointer-events: none;
  }
  .row.drop-before::before { top: -1px; }
  .row.drop-after::after, .row.drop-first::after, li.drop-after-all::after { bottom: -1px; }
  /* "First inside" sits one level in. */
  .row.drop-first::after { left: calc(var(--indent) + 16px); }
  .row:hover { background: var(--hover); }
  .row.selected { background: var(--select); }
  .twisty { width: 18px; padding: 0; font-size: 11px; }
  .twisty-space { width: 18px; flex: none; }
  .badge {
    flex: none; font-size: 10px; text-transform: uppercase; letter-spacing: 0.04em;
    color: var(--text-dim); border: 1px solid var(--border); border-radius: 4px; padding: 0 4px;
  }
  .part > .row .title { font-weight: 700; }
  .chapter > .row .title { font-weight: 600; }
  /* Front Matter and Back Matter: quieter than the story's rows. */
  .matter > .row .title { font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-dim); font-weight: 600; }
  li.front { margin-bottom: 4px; }
  li.back { margin-top: 4px; }
  .title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .words { font-size: 11px; flex: none; }
  input { height: 24px; padding: 2px 6px; flex: 1; min-width: 0; }
  .tools { display: none; flex: none; }
  .row:hover .tools { display: flex; }
  .row:hover .words { display: none; }
  .tools .del:hover { color: var(--danger); }
</style>
