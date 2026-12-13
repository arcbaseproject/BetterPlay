<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Computer from '@lucide/svelte/icons/computer'
  import Cpu from '@lucide/svelte/icons/cpu'
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2'
  import Gpu from '@lucide/svelte/icons/gpu'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import MemoryStick from '@lucide/svelte/icons/memory-stick'
  import Moon from '@lucide/svelte/icons/moon'
  import Network from '@lucide/svelte/icons/network'
  import PanelLeft from '@lucide/svelte/icons/panel-left'
  import Search from '@lucide/svelte/icons/search'
  import SettingsIcon from '@lucide/svelte/icons/settings'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Sun from '@lucide/svelte/icons/sun'
  import SunMoon from '@lucide/svelte/icons/sun-moon'
  import Undo2 from '@lucide/svelte/icons/undo-2'
  import Zap from '@lucide/svelte/icons/zap'
  import { scale, slide } from 'svelte/transition'
  import { api, fullName, label, type Group, type Overview, type Tweak, type Write } from './lib/api'
  import Board from './lib/Board.svelte'
  import Games from './lib/Games.svelte'
  import Optimizations from './lib/Optimizations.svelte'
  import SettingsPage from './lib/Settings.svelte'
  import { change, quick, saving, settings } from './lib/settings.svelte'
  import TweakRow from './lib/TweakRow.svelte'

  const pages = {
    pc: { name: 'This PC', icon: Computer },
    optimizations: { name: 'Optimizations', icon: SlidersHorizontal },
    games: { name: 'Games', icon: Gamepad2 },
    cpu: { name: 'Processor', icon: Cpu },
    gpu: { name: 'Graphics', icon: Gpu },
    memory: { name: 'Memory', icon: MemoryStick },
    storage: { name: 'Storage', icon: HardDrive },
    network: { name: 'Network', icon: Network },
    power: { name: 'Power', icon: Zap },
    changes: { name: 'Changes', icon: Undo2 },
    settings: { name: 'Settings', icon: SettingsIcon },
  }
  type Page = keyof typeof pages
  // The part of the board shown live above each page of settings.
  const boardPart: Partial<Record<Page, Group['kind']>> = { cpu: 'cpu', gpu: 'gpu', memory: 'memory', storage: 'disk', network: 'network' }
  const levels = ['basic', 'advanced', 'expert'] as const
  const themes = ['system', 'light', 'dark'] as const
  const themeIcons = { system: SunMoon, light: Sun, dark: Moon }

  let page = $state<Page>(settings.startPage in pages ? settings.startPage : 'pc')
  let query = $state('')
  const level = $derived(settings.level)
  const theme = $derived(settings.theme)
  const narrow = $derived(settings.narrow)
  let data = $state.raw<Overview>()
  let hardware = $state.raw<Group[]>()
  let helper = $state(true)
  let pending = $state<Record<string, string>>({})
  let writes = $state.raw<Write[]>([])
  let persist = $state(false)
  let busy = $state(false)
  let error = $state('')
  let searchBox: HTMLInputElement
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
  const names = $derived(Object.fromEntries(tweaks.map((t) => [t.id, fullName(t)])))
  const changes = $derived(Object.entries(pending).map(([id, value]) => ({ id, value })))
  const changed = $derived(tweaks.filter((t) => t.changed))
  const inPage = $derived(tweaks.filter((t) => t.category === page))
  const shown = $derived.by(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean)
    if (!words.length) return inPage.filter((t) => levels.indexOf(t.level) <= levels.indexOf(level))
    return tweaks.filter((t) => {
      const text = `${t.id} ${t.name} ${t.device ?? ''} ${t.about} ${t.effect}`.toLowerCase()
      return words.every((w) => text.includes(w))
    })
  })

  const available = $derived(shown.filter((t) => !t.unavailable))
  const missing = $derived(shown.filter((t) => t.unavailable))
  const managed = $derived(Object.entries(Object.groupBy(available.filter((t) => t.manager), (t) => t.manager)))
  const suggested = $derived(tweaks.filter((t) => t.recommended && t.recommended !== t.current && !pending[t.id]))

  async function attempt(work: () => Promise<unknown>) {
    busy = true
    error = ''
    try {
      await work()
    } catch (e) {
      error = String(e)
    }
    busy = false
  }
  const reload = async () => ([data, helper] = await Promise.all([api.Overview(), api.HelperInstalled()]))
  attempt(reload)
  api.Hardware().then((h) => (hardware = h))

  function choose(t: Tweak, value: string) {
    if (value === t.current) delete pending[t.id]
    else pending[t.id] = value
  }
  const openReview = () =>
    attempt(async () => {
      writes = await api.Preview(changes)
      persist = settings.persist && !!data?.canPersist
      review.showModal()
    })
  const apply = () =>
    attempt(async () => {
      review.close()
      try {
        await api.Apply(changes, persist)
        pending = {}
      } finally {
        await reload()
      }
    })
  const restore = (ids: string[]) =>
    attempt(async () => {
      try {
        await api.Restore(ids)
      } finally {
        await reload()
      }
    })

  function keys(e: KeyboardEvent) {
    if ((e.ctrlKey && e.key === 'k') || (e.key === '/' && !(e.target instanceof HTMLInputElement))) {
      e.preventDefault()
      searchBox.focus()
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
      <span class="bg-raised absolute inset-x-2 top-0 rounded-lg transition duration-200 ease-out {query ? 'opacity-0' : ''}" style:transform="translateY({markAt.top}rem)" style:height="{markAt.height}rem" aria-hidden="true"></span>
    {/if}
    {#each Object.entries(pages) as [id, { name, icon: Icon }]}
      {@const active = page === id && !query}
      {#if id === 'cpu' || id === 'changes'}<hr class="border-line mx-2 my-2" />{/if}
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
          <h1 class="title mr-auto text-2xl">{query ? 'Search results' : pages[page].name}</h1>
          {#if inPage.length && !query}
            <div class="bg-side border-line flex rounded-lg border p-0.5" role="group" aria-label="Which settings to show">
              {#each levels as l}
                <button class="rounded-md px-3 py-1 capitalize {level === l ? 'bg-raised font-medium' : 'text-dim hover:text-ink'}" aria-pressed={level === l} onclick={() => change({ level: l })}>{l}</button>
              {/each}
            </div>
          {/if}
          <label class="field focus-within:border-accent flex w-60 items-center gap-2">
            <Search class="text-dim size-4 shrink-0" aria-hidden="true" />
            <input bind:this={searchBox} bind:value={query} class="w-full min-w-0 bg-transparent outline-none" placeholder="Find a setting (Ctrl+K)" aria-label="Find a setting" onkeydown={(e) => e.key === 'Escape' && (query = '')} />
          </label>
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

        {#if query || inPage.length}
          {#if !query && hardware && boardPart[page]}
            {#key page}<Board parts={hardware} only={boardPart[page]} />{/key}
          {/if}
          {#each managed as [daemon, list]}
            <p class="note"><CircleAlert class="text-warn mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>{daemon} is running and may overwrite {list!.map(fullName).join(', ')}.</span></p>
          {/each}
          {@render rows(available)}
          {#if !shown.length}
            <p class="text-dim">{query ? 'No setting matches.' : 'No settings at this level.'}</p>
          {/if}
          {#if !query && shown.length < inPage.length}
            <button class="text-accent mt-4 underline underline-offset-2" onclick={() => change({ level: 'expert' })}>Show {inPage.length - shown.length} more for advanced users</button>
          {/if}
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
          <Optimizations {tweaks} {pending} busy={busy || !helper} {choose} />
        {:else if page === 'games'}
          <Games {tweaks} {helper} />
        {:else if page === 'pc'}
          {#if suggested.length}
            <section class="mb-6">
              <h2 class="mb-2 flex items-center gap-2 text-base font-medium"><Lightbulb class="text-accent size-5" aria-hidden="true" />Suggested for this PC</h2>
              <ul>
                {#each suggested as t (t.id)}
                  <li class="border-line flex items-center gap-4 border-b py-2">
                    <span class="flex-1">{fullName(t)}: {label(t, t.current)} to {label(t, t.recommended)}<span class="text-dim block">{t.reason}</span></span>
                    <button class="btn" aria-label="Use suggestion for {fullName(t)}" disabled={busy || !helper} onclick={() => choose(t, t.recommended)}>Use it</button>
                  </li>
                {/each}
              </ul>
              {#if suggested.length > 1}
                <button class="btn-main mt-3" disabled={busy || !helper} onclick={() => suggested.forEach((t) => choose(t, t.recommended))}>Use all {suggested.length}</button>
              {/if}
            </section>
          {:else if data && !changes.length}
            <p class="note"><CircleCheck class="text-accent mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>Nothing to suggest. Your settings already match what BetterPlay recommends for this PC.</span></p>
          {/if}
          {#if hardware}<Board parts={hardware} />{/if}
        {:else if page === 'settings'}
          <SettingsPage {helper} changed={changed.length} restore={() => restore([])} {busy} />
        {:else if page === 'changes'}
          {#if changed.length}
            <ul class="mb-4">
              {#each changed as t (t.id)}
                <li class="border-line flex flex-wrap items-center justify-between gap-3 border-b py-2">
                  <span>{fullName(t)}: {label(t, t.original)} → {label(t, t.applied)} <span class="text-dim">{t.persist ? 'kept after reboot' : 'until reboot'}</span></span>
                  <button class="btn" aria-label="Restore {fullName(t)}" disabled={busy || !helper} onclick={() => restore([t.id])}>Restore</button>
                </li>
              {/each}
            </ul>
            <button class="btn" disabled={busy || !helper} onclick={() => restore([])}>Restore everything</button>
          {:else}
            <p class="text-dim">BetterPlay is not changing any setting right now.</p>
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
  {#if data?.canPersist}
    <label class="flex items-center gap-2"><input type="checkbox" bind:checked={persist} class="accent-accent size-4" /> Keep after reboot</label>
  {/if}
  <div class="mt-5 flex justify-end gap-2">
    <button class="btn" onclick={() => review.close()}>Cancel</button>
    <button class="btn-main" onclick={apply}>Apply</button>
  </div>
</dialog>
