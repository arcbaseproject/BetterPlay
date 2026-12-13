import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { loadSettings } from './lib/settings.svelte'

await loadSettings()
mount(App, { target: document.getElementById('app')! })
