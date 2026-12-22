// Picks light.css or dark.css from the OS setting, which the Go side reads
// (internal/theme), and swaps it when the OS setting changes.
import { Theme } from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'

// applyTheme shows light.css or dark.css (the setup wizard previews with it).
export function applyTheme(mode) {
  apply(mode)
}

function apply(mode) {
  const name = mode === 'dark' ? 'dark' : 'light'
  const link = document.getElementById('theme-css')
  const href = `/themes/${name}.css`
  if (link && link.getAttribute('href') !== href) link.setAttribute('href', href)
  document.documentElement.dataset.theme = name
}

export async function initTheme() {
  try {
    apply(await Theme())
    EventsOn('theme:changed', apply)
  } catch (e) {
    // Not running inside Wails (e.g. plain `vite` in a browser): follow the browser.
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    apply(mq.matches ? 'dark' : 'light')
    mq.addEventListener('change', (ev) => apply(ev.matches ? 'dark' : 'light'))
  }
}
