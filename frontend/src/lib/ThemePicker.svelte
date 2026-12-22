<script>
  // Follow the system / Light / Dark, as three cards with a swatch each
  // (the setup wizard and App Options → Appearance).
  let { value = $bindable('system'), name = 'theme' } = $props()

  const CHOICES = [
    ['system', 'Follow the system', 'Light or dark, as your computer is set'],
    ['light', 'Light', 'Dark text on a light page'],
    ['dark', 'Dark', 'Light text on a dark page'],
  ]
</script>

<div class="themes" role="radiogroup" aria-label="Appearance">
  {#each CHOICES as [val, label, help]}
    <label class="themecard {val}" class:on={value === val}>
      <input type="radio" {name} value={val} bind:group={value} />
      <span class="swatch" aria-hidden="true"><span></span><span></span></span>
      <strong>{label}</strong>
      <span class="dim">{help}</span>
    </label>
  {/each}
</div>

<style>
  .themes { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
  .themecard {
    display: flex; flex-direction: column; gap: 4px; padding: 10px; margin: 0;
    border: 1px solid var(--border); border-radius: 8px; color: var(--text); font-size: 12px; cursor: pointer;
  }
  .themecard strong { font-size: 13px; }
  .themecard.on { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .themecard input { position: absolute; opacity: 0; pointer-events: none; }
  .swatch { display: flex; height: 54px; border-radius: 5px; overflow: hidden; border: 1px solid var(--border); margin-bottom: 4px; }
  .swatch span { flex: 1; }
  .themecard.light .swatch span { background: #faf8f4; }
  .themecard.dark .swatch span { background: #1e1e20; }
  .themecard.system .swatch span:first-child { background: #faf8f4; }
  .themecard.system .swatch span:last-child { background: #1e1e20; }
  .themecard:has(input:focus-visible) { outline: 2px solid var(--accent); }
</style>
