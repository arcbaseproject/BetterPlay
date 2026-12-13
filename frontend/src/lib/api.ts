export type Tweak = {
  id: string
  name: string
  category: string
  level: 'basic' | 'advanced' | 'expert'
  risk: 'low' | 'medium' | 'high'
  about: string
  effect: string
  downside: string
  doc: string
  unit?: string
  device?: string
  options: string[] | null
  min: number
  max: number
  current: string
  original: string
  applied: string
  changed: boolean
  persist: boolean
  recommended: string
  reason: string
  unavailable: string
  manager: string
  game: string
  switch: { goal: 'games' | 'fix' | 'transfers'; title: string; why: string; cost: string; on: string; off: string } | null
}
export type Write = { tweak: string; path: string; old: string; new: string }
export type Change = { id: string; value: string }
export type Record_ = { time: string; action: 'apply' | 'restore' | 'recover'; writes: Write[] | null; error?: string }
export type Overview = { tweaks: Tweak[]; history: Record_[] | null; interrupted: boolean; gameRunning: boolean; canPersist: boolean }
export type Group = {
  kind: 'system' | 'cpu' | 'memory' | 'gpu' | 'disk' | 'network' | 'display' | 'audio'
  device: string
  title: string
  brief: string
  dies: number[][][] | null
  facts: { name: string; value: string }[]
}
export type Sample = {
  cpu: number
  cores: { id: number; busy: number; mhz: number }[] | null
  memUsed: number
  memTotal: number
  swapUsed: number
  rates: Record<string, number>
  pressure: Record<string, number>
  temps: { name: string; value: number }[] | null
  gpus: { name: string; busy: number; vramUsed: number; vramTotal: number; mhz: number; watts: number; temp: number }[] | null
}

export type Config = { mode: 'on' | 'compare' | 'off'; boosts: string[]; since: string }
export type Run = { time: string; boosted: boolean; seconds: number; fps: number; low1: number; note?: string }
export type Metric = { with: number; without: number; result: 'better' | 'worse' | 'unclear' }
export type Game = {
  id: string
  name: string
  bytes: number
  config: Config
  runs: Run[] | null
  verdict: { with: number; without: number; needed: number; fps: Metric; low1: Metric }
}

export type Settings = {
  theme: 'system' | 'light' | 'dark'
  textSize: number
  animations: boolean
  startPage: 'pc' | 'optimizations' | 'games'
  narrow: boolean
  interval: number
  fahrenheit: boolean
  persist: boolean
}

type Api = {
  Settings(): Promise<Settings>
  DefaultSettings(): Promise<Settings>
  SaveSettings(settings: Settings): Promise<void>
  ClearRuns(): Promise<void>
  HelperOutdated(): Promise<boolean>
  Games(): Promise<Game[] | null>
  SaveGame(id: string, config: Config): Promise<void>
  CanMeasure(): Promise<boolean>
  Hardware(): Promise<Group[]>
  Sample(): Promise<Sample>
  Overview(): Promise<Overview>
  HelperInstalled(): Promise<boolean>
  Preview(changes: Change[]): Promise<Write[]>
  Apply(changes: Change[], persist: boolean): Promise<void>
  Restore(ids: string[]): Promise<void>
}

// Wails injects both objects before the page loads.
declare global {
  interface Window {
    go: { main: { App: Api } }
    runtime: { BrowserOpenURL(url: string): void; ClipboardSetText(text: string): Promise<boolean> }
  }
}

export const api = window.go.main.App
export const openURL = (url: string) => window.runtime.BrowserOpenURL(url)

export const fullName = (t: Tweak) => (t.device ? `${t.name}, ${t.device}` : t.name)

export const label = (t: Tweak, v: string) =>
  isSwitch(t) ? (v === t.options![1] ? 'On' : v === t.options![0] ? 'Off' : v) : v

export const isSwitch = (t: Tweak) => ['0,1', 'N,Y'].includes((t.options ?? []).join())

export function bytes(n: number) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000
    i++
  }
  return `${n.toFixed(i > 1 ? 1 : 0)} ${units[i]}`
}
