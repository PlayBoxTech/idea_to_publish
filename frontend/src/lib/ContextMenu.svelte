<script>
  // A small right-click menu. items: [{ label, shortcut, disabled, run }]
  // or { separator: true }; x, y: where the mouse was (kept on screen).
  import { tick } from 'svelte'

  let { x, y, items, onclose } = $props()

  let el = $state()
  let left = $state(0)
  let top = $state(0)

  $effect(() => {
    left = x
    top = y
    tick().then(() => {
      if (!el) return
      const r = el.getBoundingClientRect()
      left = Math.max(4, Math.min(x, window.innerWidth - r.width - 4))
      top = Math.max(4, Math.min(y, window.innerHeight - r.height - 4))
      el.querySelector('button:not(:disabled)')?.focus({ preventScroll: true })
    })
  })

  function choose(item) {
    onclose?.()
    item.run()
  }

  function key(e) {
    if (e.key === 'Escape') {
      e.preventDefault()
      onclose?.()
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const bs = [...el.querySelectorAll('button:not(:disabled)')]
      const i = bs.indexOf(document.activeElement)
      bs[(i + (e.key === 'ArrowDown' ? 1 : bs.length - 1)) % bs.length]?.focus()
    }
  }
</script>

<svelte:window onblur={onclose} onresize={onclose} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="cover" onmousedown={(e) => { e.preventDefault(); onclose?.() }}
  oncontextmenu={(e) => { e.preventDefault(); onclose?.() }}></div>
<div class="menu" role="menu" tabindex="-1" bind:this={el} style="left: {left}px; top: {top}px" onkeydown={key}>
  {#each items as item}
    {#if item.separator}
      <div class="sep" role="separator"></div>
    {:else}
      <button role="menuitem" disabled={item.disabled}
        onmousedown={(e) => e.preventDefault()} onclick={() => choose(item)}>
        <span>{item.label}</span><span class="key">{item.shortcut || ''}</span>
      </button>
    {/if}
  {/each}
</div>

<style>
  .cover { position: fixed; inset: 0; z-index: 90; }
  .menu {
    position: fixed; z-index: 91; min-width: 190px; padding: 4px;
    background: var(--panel); border: 1px solid var(--border); border-radius: 8px;
    box-shadow: var(--shadow); outline: none;
  }
  button {
    display: flex; justify-content: space-between; gap: 24px; width: 100%;
    padding: 5px 10px; border: none; border-radius: 4px; background: none;
    color: var(--text); font: inherit; font-size: 13px; text-align: left; cursor: default;
  }
  /* The item under the mouse (or chosen with the arrow keys) is filled with
     the accent colour, like a native menu, so it is plain which one a click picks. */
  button:hover:not(:disabled), button:focus-visible { background: var(--accent); color: var(--accent-text); outline: none; }
  button:hover:not(:disabled) .key, button:focus-visible .key { color: inherit; opacity: 0.85; }
  button:disabled { color: var(--text-dim); opacity: 0.6; }
  .key { color: var(--text-dim); }
  .sep { height: 1px; margin: 4px 6px; background: var(--border); }
</style>
