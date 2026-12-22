<script>
  // A Font Awesome Free icon drawn as inline SVG in the current text colour.
  // icon is a definition from @fortawesome/free-solid-svg-icons, e.g. faBold.
  // Font Awesome Free icons: CC BY 4.0 (see THIRD_PARTY_NOTICES.md).
  let { icon } = $props()
  const [w, h, , , path] = $derived(icon.icon)
</script>

<svg class="fa" viewBox="0 0 {w} {h}" aria-hidden="true" focusable="false">
  {#each Array.isArray(path) ? path : [path] as d}<path {d} fill="currentColor" />{/each}
</svg>

<style>
  .fa { height: 1em; width: auto; vertical-align: -0.125em; overflow: visible; }
</style>
