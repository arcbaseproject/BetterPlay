<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import { slide } from 'svelte/transition'
  import { api, bytes, label, type Config, type Game, type Metric, type Tweak } from './api'
  import { quick } from './settings.svelte'

  let { tweaks, helper }: { tweaks: Tweak[]; helper: boolean } = $props()

  const command = 'betterplay-run %command%'
  const modes = { on: 'Always boost', compare: 'Compare', off: 'Off' } as const

  let games = $state.raw<Game[]>()
  let canMeasure = $state(true)
  let open = $state('')
  let error = $state('')
  let copied = $state(false)

  const load = async () => {
    try {
      ;[games, canMeasure] = await Promise.all([api.Games().then((g) => g ?? []), api.CanMeasure()])
      if (games.length === 1) open ||= games[0].id
    } catch (e) {
      error = String(e)
    }
  }
  load()

  async function save(g: Game, change: Partial<Config>) {
    error = ''
    try {
      await api.SaveGame(g.id, { ...g.config, ...change })
    } catch (e) {
      error = String(e)
    }
    await load()
  }
  async function copy() {
    await window.runtime.ClipboardSetText(command)
    copied = true
    setTimeout(() => (copied = false), 2000)
  }

  // One entry per boost; a tweak that exists once per card counts as one.
  const boosts = $derived(
    Object.entries(Object.groupBy(tweaks.filter((t) => t.game && !t.unavailable), (t) => t.id.split('@')[0])).map(([id, all]) => ({
      id,
      tweak: all![0],
      already: all!.every((t) => t.current === t.game),
    })),
  )
  const idle = (g: Game) => boosts.filter((b) => g.config.boosts.includes(b.id)).every((b) => b.already)

  function status(g: Game) {
    const v = g.verdict
    if (g.config.mode === 'off') return 'Off'
    if (g.config.mode === 'on') return g.runs?.length ? 'Boosts when you play' : 'Not set up in Steam yet'
    if (v.with < v.needed || v.without < v.needed) return `Comparing, ${v.with + v.without} of ${2 * v.needed} runs done`
    if ([v.fps.result, v.low1.result].includes('worse')) return 'Boost made it slower'
    return [v.fps.result, v.low1.result].includes('better') ? 'Boost helps' : 'Boost makes no clear difference'
  }
  const words = { better: 'Better with boost', worse: 'Worse with boost', unclear: 'No clear difference' }
</script>

{#snippet result(name: string, m: Metric, done: boolean)}
  <tr class="border-line border-b last:border-0">
    <th scope="row" class="py-1.5 text-left font-normal">{name}</th>
    <td class="text-right">{m.without ? m.without.toFixed(0) : '–'}</td>
    <td class="text-right">{m.with ? m.with.toFixed(0) : '–'}</td>
    <td class="pl-6 {done && m.result === 'worse' ? 'text-bad' : done && m.result === 'better' ? 'text-accent' : 'text-dim'}">{done ? words[m.result] : 'Needs more runs'}</td>
  </tr>
{/snippet}

<p class="text-dim mb-5 max-w-prose">A boost switches on when the game starts and everything goes back when it closes, even after a crash. Compare plays with and without it in turn and shows whether it helped.</p>

{#if error}<p class="text-bad mb-4" role="alert">{error}</p>{/if}
{#if !canMeasure}
  <p class="note"><CircleAlert class="text-warn mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>Frame rates cannot be measured until MangoHud is installed. On Arch: <code class="select-text">sudo pacman -S mangohud</code></span></p>
{/if}

<ul>
  {#each games ?? [] as g (g.id)}
    {@const v = g.verdict}
    {@const done = v.with >= v.needed && v.without >= v.needed}
    <li class="border-line border-b last:border-0">
      <button class="hover:bg-raised -mx-3 flex w-[calc(100%+1.5rem)] items-center gap-3 rounded-lg px-3 py-3 text-left" aria-expanded={open === g.id} onclick={() => (open = open === g.id ? '' : g.id)}>
        <ChevronRight class="text-dim size-4 shrink-0 transition-transform {open === g.id ? 'rotate-90' : ''}" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-base font-medium">{g.name}</span>
        <span class="text-dim narrow-type">{bytes(g.bytes)}</span>
        <span class="w-60 text-right">{status(g)}</span>
      </button>

      {#if open === g.id}
        <div class="space-y-6 pt-1 pb-6 pl-7" transition:slide={quick(200)}>
          {#if !g.runs?.length}
            <div>
              <h2 class="font-medium">Set up once</h2>
              <p class="text-dim mt-1 max-w-prose">In Steam, right-click {g.name}, open Properties, and paste this into Launch Options. Then play as usual.</p>
              <p class="mt-2 flex items-center gap-2">
                <code class="field select-text">{command}</code>
                <button class="btn" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button>
              </p>
            </div>
          {/if}

          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <div class="bg-side border-line flex rounded-lg border p-0.5" role="group" aria-label="Boost for {g.name}">
              {#each Object.entries(modes) as [mode, name]}
                <button class="rounded-md px-3 py-1 {g.config.mode === mode ? 'bg-raised font-medium' : 'text-dim hover:text-ink'}" aria-pressed={g.config.mode === mode} onclick={() => save(g, { mode: mode as Config['mode'] })}>{name}</button>
              {/each}
            </div>
            {#if !helper}<span class="text-warn">Boosts need the system helper.</span>{/if}
          </div>

          {#if g.config.mode !== 'off'}
            <fieldset>
              <legend class="mb-1 font-medium">While the game runs</legend>
              {#each boosts as b (b.id)}
                <label class="flex items-start gap-3 py-1.5">
                  <input
                    type="checkbox"
                    class="accent-accent mt-0.5 size-4"
                    checked={g.config.boosts.includes(b.id)}
                    onchange={(e) => save(g, { boosts: e.currentTarget.checked ? [...g.config.boosts, b.id] : g.config.boosts.filter((x) => x !== b.id) })}
                  />
                  <span>
                    {b.tweak.name}: {label(b.tweak, b.tweak.game)}
                    {#if b.already}<span class="text-dim">(already set on this PC)</span>{/if}
                    <span class="text-dim block max-w-prose">{b.tweak.downside}</span>
                  </span>
                </label>
              {/each}
              {#if idle(g)}
                <p class="text-warn mt-1">Your PC already uses all of these, so this boost changes nothing. Pick one that is not set yet, or leave it off.</p>
              {/if}
            </fieldset>
          {/if}

          {#if g.config.mode === 'compare' || v.with + v.without > 0}
            <div>
              <h2 class="font-medium">Did it help?</h2>
              <table class="mt-1 tabular-nums [&_td]:w-28">
                <thead class="text-dim">
                  <tr class="border-line border-b">
                    <th class="w-44 py-1.5 text-left font-normal">Frames per second</th>
                    <th class="text-right font-normal">Normal</th>
                    <th class="text-right font-normal">Boosted</th>
                    <th class="w-52 pl-6 text-left font-normal">Result</th>
                  </tr>
                </thead>
                <tbody>
                  {@render result('Average', v.fps, done)}
                  {@render result('Slowest 1% of frames', v.low1, done)}
                  <tr>
                    <th scope="row" class="text-dim py-1.5 text-left font-normal">Runs counted</th>
                    <td class="text-right">{v.without} of {v.needed}</td>
                    <td class="text-right">{v.with} of {v.needed}</td>
                  </tr>
                </tbody>
              </table>
              <p class="text-dim mt-2 max-w-prose">
                For a fair test, play the same scene for at least a minute each time, with V-Sync and frame limits off. A result only counts if every run on one side beats every run on the other. Luck alone does that about 3% of the time, for each row.
              </p>
              {#if v.with + v.without > 0}
                <button class="btn mt-3" onclick={() => save(g, { since: new Date().toISOString() })}>Start over</button>
              {/if}
            </div>
          {/if}

          {#if g.runs?.length}
            <div>
              <h2 class="font-medium">Last runs</h2>
              <ul class="mt-1">
                {#each g.runs.slice(-5).toReversed() as r}
                  <li class="py-1 tabular-nums">
                    <span class="text-dim">{new Date(r.time).toLocaleString()}</span>
                    {r.boosted ? 'boosted' : 'normal'}{r.seconds ? `, ${r.fps.toFixed(0)} FPS, slowest 1% ${r.low1.toFixed(0)}, ${(r.seconds / 60).toFixed(0)} min` : ''}
                    {#if r.note}<span class="text-warn block">{r.note}</span>{/if}
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
        </div>
      {/if}
    </li>
  {:else}
    {#if games}<li class="text-dim">No Steam games found. For other launchers, put <code class="select-text">betterplay-run</code> in front of the game command.</li>{/if}
  {/each}
</ul>
