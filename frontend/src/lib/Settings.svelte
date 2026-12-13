<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import type { Snippet } from 'svelte'
  import { api } from './api'
  import { change, settings } from './settings.svelte'

  let { helper, changed, restore, busy }: { helper: boolean; changed: number; restore: () => void; busy: boolean } = $props()

  let outdated = $state(false)
  let hud = $state(true)
  let runs = $state(0)
  let asking = $state(false)
  let error = $state('')

  const load = async () => {
    try {
      const [o, h, games] = await Promise.all([api.HelperOutdated(), api.CanMeasure(), api.Games()])
      outdated = o
      hud = h
      runs = (games ?? []).reduce((n, g) => n + (g.runs?.length ?? 0), 0)
    } catch (e) {
      error = String(e)
    }
  }
  load()

  async function clearRuns() {
    asking = false
    try {
      await api.ClearRuns()
    } catch (e) {
      error = String(e)
    }
    await load()
  }
</script>

{#snippet row(name: string, about: string, control: Snippet)}
  <div class="border-line flex flex-wrap items-center gap-x-6 gap-y-2 border-b py-3 last:border-0">
    <div class="min-w-56 flex-1">
      <h3 class="text-base font-medium">{name}</h3>
      {#if about}<p class="text-dim">{about}</p>{/if}
    </div>
    {@render control()}
  </div>
{/snippet}

{#snippet choice(name: string, about: string, value: string | number, options: [string | number, string][], set: (v: string) => void)}
  {#snippet control()}
    <select class="field w-44" aria-label={name} {value} onchange={(e) => set(e.currentTarget.value)}>
      {#each options as [v, text]}<option value={v}>{text}</option>{/each}
    </select>
  {/snippet}
  {@render row(name, about, control)}
{/snippet}

{#snippet toggle(name: string, about: string, value: boolean, set: (v: boolean) => void)}
  {#snippet control()}<input type="checkbox" role="switch" class="switch" aria-label={name} checked={value} onchange={(e) => set(e.currentTarget.checked)} />{/snippet}
  {@render row(name, about, control)}
{/snippet}

{#snippet status(ok: boolean, text: string)}
  <span class="flex items-center gap-2">
    {#if ok}<CircleCheck class="text-accent size-4" aria-hidden="true" />{:else}<CircleAlert class="text-warn size-4" aria-hidden="true" />{/if}{text}
  </span>
{/snippet}

{#if error}<p class="text-bad mb-4" role="alert">{error}</p>{/if}

<section class="mb-8">
  <h2 class="section">Appearance</h2>
  {@render choice('Theme', '', settings.theme, [['system', 'Same as system'], ['light', 'Light'], ['dark', 'Dark']], (v) => change({ theme: v as typeof settings.theme }))}
  {@render choice('Text size', '', settings.textSize, [[12, 'Small'], [14, 'Normal'], [16, 'Large'], [18, 'Very large']], (v) => change({ textSize: +v }))}
  {@render toggle('Animations', 'Always off if your system asks for reduced motion.', settings.animations, (v) => change({ animations: v }))}
</section>

<section class="mb-8">
  <h2 class="section">Behavior</h2>
  {@render choice('Open on', 'The page you see when BetterPlay starts.', settings.startPage, [['pc', 'This PC'], ['optimizations', 'Optimizations'], ['games', 'Games']], (v) => change({ startPage: v as typeof settings.startPage }))}
  {@render choice('Show settings for', 'How many settings the Processor to Power pages list.', settings.level, [['basic', 'Basic'], ['advanced', 'Advanced'], ['expert', 'Expert']], (v) => change({ level: v as typeof settings.level }))}
  {@render toggle('Keep changes after reboot', 'Ticks that box for you when you review changes. You can still untick it.', settings.persist, (v) => change({ persist: v }))}
</section>

<section class="mb-8">
  <h2 class="section">Live readings</h2>
  {@render choice('Update every', 'Slower updates use less processor time.', settings.interval, [[1, '1 second'], [2, '2 seconds'], [5, '5 seconds'], [10, '10 seconds']], (v) => change({ interval: +v }))}
  {@render choice('Temperature', '', String(settings.fahrenheit), [['false', 'Celsius'], ['true', 'Fahrenheit']], (v) => change({ fahrenheit: v === 'true' }))}
</section>

<section class="mb-8">
  <h2 class="section">Components</h2>
  {#snippet helperStatus()}{@render status(helper && !outdated, !helper ? 'Not installed' : outdated ? 'Out of date' : 'Installed')}{/snippet}
  {@render row('System helper', helper && !outdated ? 'Applies your changes. Nothing else runs as administrator.' : 'Run sudo scripts/install.sh in the project folder, then restart BetterPlay.', helperStatus)}
  {#snippet hudStatus()}{@render status(hud, hud ? 'Installed' : 'Not installed')}{/snippet}
  {@render row('MangoHud', hud ? 'Measures frame rates for Compare.' : 'Needed to measure frame rates. On Arch: sudo pacman -S mangohud', hudStatus)}
</section>

<section>
  <h2 class="section">Reset</h2>
  {#snippet restoreAll()}<button class="btn" disabled={busy || !helper || !changed} onclick={restore}>Restore everything</button>{/snippet}
  {@render row('System settings', changed ? `${changed} changed by BetterPlay. Puts the original values back.` : 'BetterPlay is not changing any setting right now.', restoreAll)}
  {#snippet clear()}
    {#if asking}
      <span class="flex gap-2"><button class="btn" onclick={() => (asking = false)}>Cancel</button><button class="btn text-bad" onclick={clearRuns}>Delete for good</button></span>
    {:else}
      <button class="btn" disabled={!runs} onclick={() => (asking = true)}>Delete game history</button>
    {/if}
  {/snippet}
  {@render row('Game history', asking ? 'This also deletes your comparison results. It cannot be undone.' : `${runs} recorded ${runs === 1 ? 'run' : 'runs'} of your Steam games.`, clear)}
  {#snippet defaults()}<button class="btn" onclick={async () => change(await api.DefaultSettings())}>Use defaults</button>{/snippet}
  {@render row('BetterPlay settings', 'Sets this page back to how it was at first start.', defaults)}
</section>
