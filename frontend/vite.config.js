import {defineConfig} from 'vite'
import {svelte} from '@sveltejs/vite-plugin-svelte'

// https://vitejs.dev/config/
export default defineConfig({
  build: { chunkSizeWarningLimit: 1000 },
  // No index.html for unknown paths in wails dev, so requests such as
  // /images/<name> reach the Go handler (images.go) as in the built app.
  appType: 'mpa',
  plugins: [svelte()]
})
