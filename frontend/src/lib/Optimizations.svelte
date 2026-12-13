<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import type { Tweak } from './api'

  let { tweaks, disabled, set, keeps, canKeep, keep }: {
    tweaks: Tweak[]
    disabled: boolean
    set: (t: Tweak, value: string) => Promise<void>
    keeps: boolean
    canKeep: boolean
    keep: (on: boolean) => void
  } = $props()

  const goals = [
    { id: 'games', name: 'Smoother games' },
    { id: 'fix', name: 'Fix a problem' },
    { id: 'transfers', name: 'Faster transfers' },
  ]
  const usable = $derived(tweaks.filter((t) => t.switch && !t.unavailable))
  const isOn = (t: Tweak) => t.current === t.switch!.on

  // Decided once per visit, so a switch stays where it is when you flip it.
  let already = $state.raw<Set<string>>()
  $effect.pre(() => {
    if (!already && usable.length) already = new Set(usable.filter((t) => isOn(t) && !t.changed).map((t) => t.id))
  })

  async function flip(id: string, box: HTMLInputElement) {
    const find = () => usable.find((t) => t.id === id)!
    const t = find()
    // Off means the value from before BetterPlay, unless that was already the optimized one.
    const before = t.changed ? t.original : t.current
    await set(t, !isOn(t) ? t.switch!.on : before === t.switch!.on || before === 'mixed' ? t.switch!.off : before)
    box.checked = isOn(find()) // the change may have been refused
  }
</script>

{#snippet list(items: Tweak[])}
  <ul>
    {#each items as t (t.id)}
      <li class="border-line border-b last:border-0">
        <label class="hover:bg-raised -mx-3 flex items-center gap-6 rounded-lg px-3 py-3 {disabled ? '' : 'cursor-pointer'}">
          <span class="min-w-0 flex-1">
            <span class="text-base font-medium">{t.switch!.title}</span>
            <span class="block">{t.switch!.why}</span>
            <span class="text-dim block">Downside: {t.switch!.cost}</span>
            {#if t.manager && t.changed}
              <span class="text-warn flex items-center gap-1.5"><CircleAlert class="size-3.5" aria-hidden="true" />{t.manager} may change this back.</span>
            {/if}
          </span>
          <input type="checkbox" role="switch" class="switch" aria-label={t.switch!.title} checked={isOn(t)} {disabled} onchange={(e) => flip(t.id, e.currentTarget)} />
        </label>
      </li>
    {/each}
  </ul>
{/snippet}

<div class="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
  <p class="text-dim">Switches work right away. Flip one back to undo it.</p>
  {#if canKeep}
    <label class="flex cursor-pointer items-center gap-2">
      <input type="checkbox" class="accent-accent size-4" checked={keeps} {disabled} onchange={(e) => keep(e.currentTarget.checked)} />
      Keep after reboot
    </label>
  {/if}
</div>

{#if already}
  {#each goals as { id, name }}
    {@const items = usable.filter((t) => t.switch!.goal === id && !already!.has(t.id))}
    {#if items.length}
      <section class="mb-7">
        <h2 class="section">{name}</h2>
        {@render list(items)}
      </section>
    {/if}
  {/each}

  {#if already.size}
    <details class="group">
      <summary class="hover:text-ink text-dim flex cursor-pointer list-none items-center gap-2 py-2">
        <ChevronRight class="size-4 transition-transform group-open:rotate-90" aria-hidden="true" />
        {already.size} were already on before BetterPlay
      </summary>
      {@render list(usable.filter((t) => already!.has(t.id)))}
    </details>
  {/if}
{/if}
