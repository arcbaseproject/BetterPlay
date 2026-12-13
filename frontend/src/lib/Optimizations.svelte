<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import Cpu from '@lucide/svelte/icons/cpu'
  import Gpu from '@lucide/svelte/icons/gpu'
  import MemoryStick from '@lucide/svelte/icons/memory-stick'
  import Network from '@lucide/svelte/icons/network'
  import Zap from '@lucide/svelte/icons/zap'
  import type { Tweak } from './api'

  let { tweaks, pending, busy, choose }: {
    tweaks: Tweak[]
    pending: Record<string, string>
    busy: boolean
    choose: (t: Tweak, value: string) => void
  } = $props()

  const groups = [
    { id: 'cpu', name: 'Processor', icon: Cpu },
    { id: 'gpu', name: 'Graphics', icon: Gpu },
    { id: 'memory', name: 'Memory', icon: MemoryStick },
    { id: 'network', name: 'Network', icon: Network },
    { id: 'power', name: 'Power', icon: Zap },
  ]
  const usable = $derived(tweaks.filter((t) => t.switch && !t.unavailable))
  const isOn = (t: Tweak) => (pending[t.id] ?? t.current) === t.switch!.on
  const onCount = $derived(usable.filter(isOn).length)

  function toggle(t: Tweak) {
    const s = t.switch!
    if (!isOn(t)) return choose(t, s.on)
    // Off means the value from before BetterPlay, unless that was already the optimized one.
    const before = t.changed ? t.original : t.current
    choose(t, before === s.on || before === 'mixed' ? s.off : before)
  }
  function note(t: Tweak) {
    if (pending[t.id] !== undefined) return 'Not applied yet'
    if (t.changed) return 'Set by BetterPlay'
    return isOn(t) ? 'Already on' : ''
  }
</script>

<p class="text-dim mb-4">{onCount} of {usable.length} on. Flip switches, then review and apply them together below.</p>
{#each Object.entries(Object.groupBy(usable.filter((t) => t.manager), (t) => t.manager)) as [daemon, list]}
  <p class="note"><CircleAlert class="text-warn mt-0.5 size-4 shrink-0" aria-hidden="true" /><span>{daemon} is running and may change these back: {list!.map((t) => t.switch!.title).join(', ')}.</span></p>
{/each}

{#each groups as { id, name, icon: Icon }}
  {@const list = usable.filter((t) => t.category === id)}
  {#if list.length}
    <section class="mb-7">
      <h2 class="border-line flex items-center gap-2 border-b pb-2 text-base font-semibold"><Icon class="text-dim size-5" strokeWidth={1.75} aria-hidden="true" />{name}</h2>
      <ul>
        {#each list as t (t.id)}
          <li class="border-line border-b last:border-0">
            <label class="hover:bg-raised -mx-3 flex items-center gap-5 rounded-lg px-3 py-3 {busy ? '' : 'cursor-pointer'}">
              <span class="min-w-0 flex-1">
                <span class="text-base font-medium">{t.switch!.title}</span>
                {#if t.device}<span class="text-dim">{t.device}</span>{/if}
                {#if t.risk !== 'low'}<span class="text-warn ml-2 inline-flex items-center gap-1 align-middle"><CircleAlert class="size-3.5" aria-hidden="true" />Medium risk</span>{/if}
                <span class="block">{t.switch!.why}</span>
                <span class="text-dim block">Downside: {t.switch!.cost}</span>
              </span>
              <span class="w-32 shrink-0 max-sm:hidden text-right {pending[t.id] !== undefined ? 'text-accent' : 'text-dim'}">{note(t)}</span>
              <input type="checkbox" role="switch" class="switch" aria-label={t.switch!.title} checked={isOn(t)} disabled={busy} onchange={() => toggle(t)} />
            </label>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/each}

<p class="text-dim">Want exact values? The pages under Processor to Power in the sidebar have every setting.</p>
