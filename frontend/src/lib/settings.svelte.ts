import { cubicOut } from 'svelte/easing'
import { prefersReducedMotion } from 'svelte/motion'
import { api, type Settings } from './api'

export const settings = $state({} as Settings)
export const saving = $state({ error: '' })

// Runs before the window is drawn, so it never starts in the wrong theme.
export async function loadSettings() {
  try {
    Object.assign(settings, await api.Settings())
  } catch (e) {
    Object.assign(settings, await api.DefaultSettings())
    saving.error = `Your settings file could not be read, so defaults are in use. ${e}`
  }
}

export async function change(values: Partial<Settings>) {
  Object.assign(settings, values)
  try {
    await api.SaveSettings($state.snapshot(settings))
    saving.error = ''
  } catch (e) {
    saving.error = `Your settings could not be saved. ${e}`
  }
}

// For Svelte transitions, which the rules in app.css cannot reach.
export const quick = (duration: number) => ({
  duration: settings.animations && !prefersReducedMotion.current ? duration : 0,
  easing: cubicOut,
})

export const degrees = (celsius: number) =>
  settings.fahrenheit ? `${(celsius * 1.8 + 32).toFixed(0)} °F` : `${celsius.toFixed(0)} °C`
