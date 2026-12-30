<script>
  let { title, onclose, children, footer, wide = false } = $props()

  let backdrop = $state()

  // Escape closes only the window on top (Dictionaries can be opened from
  // App Options).
  function key(e) {
    if (e.key === 'Escape' && [...document.querySelectorAll('.backdrop')].at(-1) === backdrop) onclose?.()
  }
</script>

<svelte:window onkeydown={key} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" bind:this={backdrop} onclick={(e) => e.target === e.currentTarget && onclose?.()}>
  <div class="modal" class:wide role="dialog" aria-modal="true" aria-label={title}>
    <h2>{title}</h2>
    <div class="body">{@render children()}</div>
    <div class="actions">{@render footer()}</div>
  </div>
</div>

<style>
  .backdrop {
    position: fixed; inset: 0; z-index: 50;
    background: rgba(0, 0, 0, 0.35);
    display: flex; align-items: center; justify-content: center;
  }
  .modal {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--shadow);
    width: min(440px, 90vw);
    padding: 20px 22px 18px;
  }
  .modal.wide { width: min(640px, 94vw); }
  .modal.wide .body { max-height: min(560px, 70vh); overflow-y: auto; padding-right: 4px; }
  h2 { margin: 0 0 4px; font-size: 17px; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 20px; }
</style>
