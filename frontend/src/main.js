import { mount } from 'svelte'
import './style.css'
import App from './App.svelte'
import { initTheme } from './lib/theme.js'

initTheme()

export default mount(App, { target: document.getElementById('app') })
