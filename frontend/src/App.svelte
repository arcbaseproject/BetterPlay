<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import Computer from '@lucide/svelte/icons/computer'
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Moon from '@lucide/svelte/icons/moon'
  import PanelLeft from '@lucide/svelte/icons/panel-left'
  import Search from '@lucide/svelte/icons/search'
  import SettingsIcon from '@lucide/svelte/icons/settings'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Sun from '@lucide/svelte/icons/sun'
  import SunMoon from '@lucide/svelte/icons/sun-moon'
  import Undo2 from '@lucide/svelte/icons/undo-2'
  import Zap from '@lucide/svelte/icons/zap'
  import { tick } from 'svelte'
  import { fly, scale, slide } from 'svelte/transition'
  import { api, fullName, label, type Game, type Group, type Overview, type Tweak, type Write } from './lib/api'
  import Board from './lib/Board.svelte'
  import Games from './lib/Games.svelte'
  import Optimizations from './lib/Optimizations.svelte'
  import SettingsPage from './lib/Settings.svelte'
  import { change, quick, saving, settings } from './lib/settings.svelte'
  import TweakRow from './lib/TweakRow.svelte'

  const pages = {
    pc: { name: 'Home', icon: Computer },
    optimizations: { name: 'Optimize', icon: Zap },
    games: { name: 'Games', icon: Gamepad2 },
    changes: { name: 'Changes', icon: Undo2 },
    advanced: { name: 'Advanced', icon: SlidersHorizontal },
    settings: { name: 'Settings', icon: SettingsIcon },
  }
  type Page = keyof typeof pages
  // `part` is shown live above the settings.
  const categories: { id: string; name: string; part?: Group['kind'] }[] = [
    { id: 'cpu', name: 'Processor', part: 'cpu' },
    { id: 'gpu', name: 'Graphics', part: 'gpu' },
    { id: 'memory', name: 'Memory', part: 'memory' },
    { id: 'storage', name: 'Storage', part: 'disk' },
    { id: 'network', name: 'Network', part: 'network' },
    { id: 'power', name: 'Power' },
  ]
  const levels = ['basic', 'advanced', 'expert']
  const themes = ['system', 'light', 'dark'] as const
  const themeIcons = { system: SunMoon, light: Sun, dark: Moon }

  let page = $state<Page>(settings.startPage in pages ? settings.startPage : 'pc')
  let category = $state('cpu')
  let query = $state('')
  let games = $state.raw<Game[]>([])
  let toast = $state.raw<{ text: string; undo?: () => void }>()
  let toastTimer = 0
  const theme = $derived(settings.theme)
  const narrow = $derived(settings.narrow)
  let data = $state.raw<Overview>()
  let hardware = $state.raw<Group[]>()
  let helper = $state(true)
  let pending = $state<Record<string, string>>({})
  let writes = $state.raw<Write[]>([])
  let busy = $state(false)
  let error = $state('')
  let searchBox = $state<HTMLInputElement>()
  let items = $state<Partial<Record<string, HTMLElement>>>({})
  // In rem, so it stays on the item when the text size changes.
  const markAt = $derived.by(() => {
    const item = items[page]
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
    return item && { top: item.offsetTop / rem, height: item.offsetHeight / rem }
  })
  let review: HTMLDialogElement

  $effect(() => {
    const root = document.documentElement
    root.dataset.theme = theme
    root.style.fontSize = `${settings.textSize}px`
    root.toggleAttribute('data-still', !settings.animations)
  })

  const tweaks = $derived(data?.tweaks ?? [])
  const names = $derived(Object.fromEntries(tweaks.map((t) => [t.id, t.switch?.title ?? fullName(t)])))
  const changes = $derived(Object.entries(pending).map(([id, value]) => ({ id, value })))
  const changed = $derived(tweaks.filter((t) => t.changed))
  const shown = $derived.by(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean)
    if (!words.length) return tweaks.filter((t) => t.category === category).toSorted((a, b) => levels.indexOf(a.level) - levels.indexOf(b.level))
    return tweaks.filter((t) => {
      const text = `${t.id} ${t.name} ${t.device ?? ''} ${t.about} ${t.effect} ${t.switch?.title ?? ''}`.toLowerCase()
      return words.every((w) => text.includes(w))
    })
  })

  const available = $derived(shown.filter((t) => !t.unavailable))
  const missing = $derived(shown.filter((t) => t.unavailable))
  const managed = $derived(Object.entries(Object.groupBy(available.filter((t) => t.manager), (t) => t.manager)))
  const suggested = $derived(tweaks.filter((t) => t.recommended && t.recommended !== t.current && !t.unavailable))
  const switches = $derived(tweaks.filter((t) => t.switch && !t.unavailable))
  const connected = $derived(games.filter((g) => g.runs?.length).length)
  const on = $derived(switches.filter((t) => t.current === t.switch!.on).length)

  async function attempt(work: () => Promise<unknown>) {
    busy = true
    error = ''
    try {
      await work()
    } catch (e) {
      error = String(e)
    }
    busy = false
    return !error
  }
  function say(text: string, undo?: () => void) {
    clearTimeout(toastTimer)
    toast = { text, undo }
    toastTimer = setTimeout(() => (toast = undefined), 6000)
  }
  const reload = async () => ([data, helper] = await Promise.all([api.Overview(), api.HelperInstalled()]))
  attempt(reload)
  api.Hardware().then((h) => (hardware = h))
  // Refreshed on every visit home, since the Games page changes them.
  $effect(() => {
    if (page === 'pc') api.Games().then((g) => (games = g ?? []), () => {})
  })

  function choose(t: Tweak, value: string) {
    if (value === t.current) delete pending[t.id]
    else pending[t.id] = value
  }
  const openReview = () =>
    attempt(async () => {
      writes = await api.Preview(changes)
      review.showModal()
    })
  // What is really in effect wins over the saved preference.
  const keeps = $derived(!!data?.canPersist && (changed.length ? changed.every((t) => t.persist) : settings.persist))

  // Every write goes through here, so the page always shows what the kernel reports afterwards.
  const write = (work: () => Promise<void>) =>
    attempt(async () => {
      try {
        await work()
      } finally {
        await reload()
      }
    })
  async function apply() {
    review.close()
    const n = changes.length
    if (await write(() => api.Apply(changes, keeps))) {
      pending = {}
      say(`${n} ${n === 1 ? 'setting' : 'settings'} applied.`)
    }
  }
  async function restore(ids: string[]) {
    if (await write(() => api.Restore(ids))) say(ids.length === 1 && names[ids[0]] ? `${names[ids[0]]} is back to normal.` : 'Everything is back to normal.')
  }
  // Applies at once. Going back to the original value is a restore, which also forgets the change.
  async function set(t: Tweak, value: string) {
    if (busy) return
    const before = t.current
    const ok = await write(() => (t.changed && t.original === value ? api.Restore([t.id]) : api.Apply([{ id: t.id, value }], keeps)))
    const name = t.switch?.title ?? fullName(t)
    const state = t.switch ? (value === t.switch.on ? 'on' : 'off') : `set to ${label(t, value)}`
    if (ok) say(`${name}: ${state}`, () => {
      const now = tweaks.find((x) => x.id === t.id)
      if (now) set(now, before)
    })
  }
  async function keep(on: boolean) {
    if (busy) return
    await change({ persist: on })
    const again = changed.filter((t) => t.persist !== on && t.applied !== 'mixed').map((t) => ({ id: t.id, value: t.applied }))
    if (again.length) await write(() => api.Apply(again, on))
  }

  function keys(e: KeyboardEvent) {
    if ((e.ctrlKey && e.key === 'k') || (e.key === '/' && !(e.target instanceof HTMLInputElement))) {
      e.preventDefault()
      page = 'advanced'
      tick().then(() => searchBox?.focus())
    }
  }
</script>

<svelte:window onkeydown={keys} />

{#snippet rows(list: Tweak[])}
  <ul>
    {#each list as t (t.id)}
      <TweakRow tweak={t} value={pending[t.id]} busy={busy || !helper} onchange={(v) => choose(t, v)} onrestore={() => restore([t.id])} />
    {/each}
  </ul>
{/snippet}

<div class="flex h-screen">
  <nav class="bg-side border-line relative flex shrink-0 flex-col gap-0.5 overflow-x-hidden overflow-y-auto border-r p-2 transition-[width] duration-200 ease-out {narrow ? 'w-14' : 'w-48'}" aria-label="Pages">
    {#if markAt}
      <span class="bg-raised absolute inset-x-2 top-0 rounded-lg transition duration-200 ease-out" style:transform="translateY({markAt.top}rem)" style:height="{markAt.height}rem" aria-hidden="true"></span>
    {/if}
    {#each Object.entries(pages) as [id, { name, icon: Icon }]}
      {@const active = page === id}
      {#if id === 'advanced'}<hr class="border-line mx-2 my-2" />{/if}
      <button
        bind:this={items[id]}
        class="nav-item {active ? 'text-ink font-medium' : 'text-dim hover:bg-raised'}"
        aria-current={active ? 'page' : undefined}
        aria-label={name}
        title={narrow ? name : undefined}
        onclick={() => {
          page = id as Page
          query = ''
        }}
      >
        <Icon class="size-5 shrink-0 {active ? 'text-accent' : ''}" strokeWidth={1.75} aria-hidden="true" />
        <span class="nav-label {narrow ? 'opacity-0' : ''}">{name}</span>
        {#if id === 'changes' && changed.length}<span class="text-accent ml-auto tabular-nums transition-opacity {narrow ? 'opacity-0' : ''}">{changed.length}</span>{/if}
      </button>
    {/each}

    <div class="mt-auto flex flex-col gap-0.5 pt-4">
      <button class="nav-item text-dim hover:bg-raised" aria-label="Theme: {theme}. Switch theme" title="Switch theme" onclick={() => change({ theme: themes[(themes.indexOf(theme) + 1) % themes.length] })}>
        {#key theme}
          {@const Icon = themeIcons[theme]}
          <span class="shrink-0" in:scale={{ ...quick(200), start: 0.5 }}><Icon class="size-5" strokeWidth={1.75} aria-hidden="true" /></span>
        {/key}
        <span class="nav-label block first-letter:uppercase {narrow ? 'opacity-0' : ''}">{theme} theme</span>
      </button>
      <button class="nav-item text-dim hover:bg-raised" aria-expanded={!narrow} aria-label="{narrow ? 'Expand' : 'Collapse'} sidebar" title="{narrow ? 'Expand' : 'Collapse'} sidebar" onclick={() => change({ narrow: !narrow })}>
        <PanelLeft class="size-5 shrink-0" strokeWidth={1.75} aria-hidden="true" />
        <span class="nav-label {narrow ? 'opacity-0' : ''}">Collapse</span>
      </button>
    </div>
  </nav>

  <div class="flex min-w-0 flex-1 flex-col">
    <main class="flex-1 overflow-y-auto px-8 py-6">
      <div class="mx-auto max-w-4xl">
        <div class="mb-5 flex flex-wrap items-center gap-3">
          <h1 class="title mr-auto text-2xl">{pages[page].name}</h1>
          {#if page === 'advanced'}
            <label class="field focus-within:border-accent flex w-64 items-center gap-2">
              <Search class="text-dim size-4 shrink-0" aria-hidden="true" />
              <input bind:this={searchBox} bind:value={query} class="w-full min-w-0 bg-transparent outline-none" placeholder="Find a setting (Ctrl+K)" aria-label="Find a setting" onkeydown={(e) => e.key === 'Escape' && (query = '')} />
            </label>
          {/if}
        </div>

        <div role="alert">
          {#if saving.error}<p class="text-bad mb-4">{saving.error}</p>{/if}
          {#if error}<p class="text-bad mb-4 whitespace-pre-wrap">{error}</p>{/if}
        </div>
        {#if !helper}
          <p class="note"><CircleAlert class="text-warn mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>Settings are read-only until the system helper is installed. Run <code class="select-text">sudo scripts/install.sh</code> in the project folder, then restart BetterPlay.</span></p>
        {/if}
        {#if data?.gameRunning}
          <p class="note"><Gamepad2 class="text-accent mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>A game boost is active. Settings go back to normal when the game closes, and can be changed then.</span></p>
        {/if}
        {#if data?.interrupted}
          <p class="text-warn mb-4">
            An earlier change was interrupted. Its old values are saved.
            <button class="underline" disabled={busy || !helper} onclick={() => restore(['recover'])}>Undo it now</button>
          </p>
        {/if}

        {#if page === 'advanced'}
          {#if !query}
            <div class="border-line mb-5 flex flex-wrap gap-x-5 border-b" role="group" aria-label="Part of the PC">
              {#each categories as c}
                <button class="-mb-px border-b-2 py-1.5 {category === c.id ? 'border-accent font-semibold' : 'text-dim hover:text-ink border-transparent'}" aria-pressed={category === c.id} onclick={() => (category = c.id)}>{c.name}</button>
              {/each}
            </div>
            {@const part = categories.find((c) => c.id === category)?.part}
            {#if hardware && part}
              {#key part}<Board parts={hardware} only={part} />{/key}
            {/if}
          {/if}
          {#each managed as [daemon, list]}
            <p class="note"><CircleAlert class="text-warn mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>{daemon} is running and may overwrite {list!.map(fullName).join(', ')}.</span></p>
          {/each}
          {@render rows(available)}
          {#if !shown.length}<p class="text-dim">No setting matches.</p>{/if}
          {#if missing.length}
            <details class="group mt-6">
              <summary class="text-dim hover:text-ink flex cursor-pointer list-none items-center gap-2">
                <ChevronRight class="size-4 transition-transform group-open:rotate-90" aria-hidden="true" />
                {missing.length} not available on this PC
              </summary>
              {@render rows(missing)}
            </details>
          {/if}
        {:else if page === 'optimizations'}
          <Optimizations {tweaks} disabled={!helper || !!data?.gameRunning} {set} {keeps} canKeep={!!data?.canPersist} {keep} />
        {:else if page === 'games'}
          <Games {tweaks} {helper} />
        {:else if page === 'pc'}
          <ul class="mb-7">
            {#each suggested as t (t.id)}
              <li class="todo">
                <Lightbulb class="text-accent size-6 shrink-0" strokeWidth={1.6} aria-hidden="true" />
                <span class="flex-1"><span class="block text-base font-medium">{t.switch?.title ?? fullName(t)}</span><span class="text-dim">{t.reason}</span></span>
                <button class="btn-main" disabled={busy || !helper} onclick={() => set(t, t.recommended)}>Use {label(t, t.recommended)}</button>
              </li>
            {/each}
            {#if data}
              <li class="todo">
                <Zap class="text-accent size-6 shrink-0" strokeWidth={1.6} aria-hidden="true" />
                <span class="flex-1"><span class="block text-base font-medium">{on} of {switches.length} optimizations on</span><span class="text-dim">{on < switches.length ? `${switches.length - on} more you can turn on. Not all suit every PC.` : 'Nothing left to turn on.'}</span></span>
                <button class="btn" onclick={() => (page = 'optimizations')}>Open Optimize</button>
              </li>
              <li class="todo">
                <Gamepad2 class="text-accent size-6 shrink-0" strokeWidth={1.6} aria-hidden="true" />
                <span class="flex-1"><span class="block text-base font-medium">{connected ? `${connected} of ${games.length} games connected` : 'No games connected yet'}</span><span class="text-dim">{connected ? 'See whether the boost helps.' : 'Boost a game while it runs, and measure whether it helps.'}</span></span>
                <button class="btn" onclick={() => (page = 'games')}>{connected ? 'Open Games' : 'Set up a game'}</button>
              </li>
            {/if}
          </ul>
          {#if hardware}<Board parts={hardware} />{/if}
        {:else if page === 'settings'}
          <SettingsPage {helper} changed={changed.length} restore={() => restore([])} {keeps} {keep} {busy} />
        {:else if page === 'changes'}
          {#if changed.length}
            <ul class="mb-4">
              {#each changed as t (t.id)}
                <li class="border-line flex flex-wrap items-center justify-between gap-3 border-b py-2">
                  <span><span class="block text-base font-medium">{t.switch?.title ?? fullName(t)}</span><span class="text-dim">{t.name}: {label(t, t.original)} → {label(t, t.applied)}, {t.persist ? 'kept after reboot' : 'until reboot'}</span></span>
                  <button class="btn" aria-label="Restore {fullName(t)}" disabled={busy || !helper} onclick={() => restore([t.id])}>Restore</button>
                </li>
              {/each}
            </ul>
            <button class="btn" disabled={busy || !helper} onclick={() => restore([])}>Restore everything</button>
          {:else}
            <p class="text-dim">Nothing changed. When you turn something on, you can undo it here.</p>
          {/if}

          {#if data?.history?.length}
            <h2 class="mt-8 mb-2 font-medium">History</h2>
            <ol>
              {#each data.history.toReversed() as r}
                <li class="border-line border-b py-2 last:border-0">
                  <p>
                    <span class="text-dim tabular-nums">{new Date(r.time).toLocaleString()}</span>
                    {r.error ? `${r.action} failed` : { apply: 'Applied', restore: 'Restored', recover: 'Undid an interrupted change' }[r.action]}
                  </p>
                  {#if r.error}<p class="text-bad">{r.error}</p>{/if}
                  {#each new Set((r.writes ?? []).map((w) => `${names[w.tweak] ?? w.tweak}: ${w.old} → ${w.new}`)) as text}<p>{text}</p>{/each}
                </li>
              {/each}
            </ol>
          {/if}
        {/if}
      </div>
    </main>

    {#if changes.length}
      <footer transition:slide={quick(180)} class="border-line bg-raised flex items-center justify-end gap-2 border-t px-6 py-2.5">
        <span class="mr-auto">{changes.length} {changes.length === 1 ? 'change' : 'changes'} not applied</span>
        <button class="btn" disabled={busy} onclick={() => (pending = {})}>Discard</button>
        <button class="btn-main" disabled={busy || !helper} onclick={openReview}>Review</button>
      </footer>
    {/if}
  </div>
</div>

<dialog bind:this={review} class="bg-page text-ink border-line m-auto w-[min(42rem,92vw)] rounded-lg border p-5 backdrop:bg-black/40" aria-labelledby="review-title">
  <h2 id="review-title" class="text-lg font-semibold">Apply these changes?</h2>
  <p class="text-dim mt-1">If one fails, all of them are undone.</p>
  <ul class="border-line my-4 max-h-72 overflow-y-auto border-y">
    {#each writes as w}
      <li class="border-line border-b py-1.5 last:border-0">
        <p>{names[w.tweak]}: {w.old} → {w.new}</p>
        <p class="text-dim font-mono text-xs break-all">{w.path}</p>
      </li>
    {/each}
  </ul>
  <p>{keeps ? 'They stay after a reboot.' : 'They last until you reboot.'} <span class="text-dim">You can change this in Settings.</span></p>
  <div class="mt-5 flex justify-end gap-2">
    <button class="btn" onclick={() => review.close()}>Cancel</button>
    <button class="btn-main" onclick={apply}>Apply</button>
  </div>
</dialog>

<div class="pointer-events-none fixed inset-x-0 bottom-6 flex justify-center {changes.length ? 'mb-12' : ''}" role="status">
  {#if toast}
    <p class="bg-ink text-page pointer-events-auto flex items-center gap-4 rounded-lg px-4 py-2.5" transition:fly={{ ...quick(180), y: 12 }}>
      {toast.text}
      {#if toast.undo}<button class="font-semibold underline underline-offset-2" disabled={busy} onclick={toast.undo}>Undo</button>{/if}
    </p>
  {/if}
</div>
