<script module lang="ts">
  let poweredOn = false // the launch sequence plays once, not on every visit
</script>

<script lang="ts">
  import { untrack } from 'svelte'
  import { fade } from 'svelte/transition'
  import { api, bytes, type Group, type Sample } from './api'
  import { degrees, quick, settings } from './settings.svelte'

  // With `only`, shows just that part of the board, without specs.
  let { parts, only }: { parts: Group[]; only?: Group['kind'] } = $props()

  const launch = untrack(() => !only) && !poweredOn
  if (launch) poweredOn = true

  let history = $state.raw<Sample[]>([])
  const s = $derived(history.at(-1))
  let selected = $state('') // nothing open until a part is clicked
  const pick = (id: string) => (selected = selected === id ? '' : id)

  // Polls only while a board is on screen and the window is visible.
  $effect(() => {
    let waiting = false
    const tick = async () => {
      if (document.hidden || waiting) return
      waiting = true
      try {
        const next = await api.Sample()
        // Read history only after the await, or the effect would depend on it and loop.
        history = [...history, next].slice(-60)
      } finally {
        waiting = false
      }
    }
    tick()
    const timer = setInterval(tick, settings.interval * 1000)
    return () => clearInterval(timer)
  })

  const key = (p: Group) => p.kind + p.device
  const of = (...kinds: Group['kind'][]) => parts.filter((p) => kinds.includes(p.kind) && (!only || p.kind === only))
  const top = $derived(of('cpu', 'memory'))
  const bus = $derived(of('gpu', 'disk', 'network'))
  const rest = $derived(of('display', 'audio', 'system'))
  const part = $derived(parts.find((p) => key(p) === selected))

  // Only big jumps glide. Animating every small wobble quadruples the app's CPU use.
  const before = $derived(history.at(-2))
  const jumped = (get: (x: Sample) => number) => !!s && !!before && Math.abs(get(s) - get(before)) > 15
  const busy = (id: number) => (x: Sample) => x.cores?.find((c) => c.id === id)?.busy ?? 0

  const threads = $derived(new Map(s?.cores?.map((c) => [c.id, c])))
  const cpuTemp = $derived(s?.temps?.find((t) => /^(k10temp|coretemp|zenpower)/.test(t.name))?.value)
  const gpu = (x: Sample | undefined, p: Group) => x?.gpus?.find((g) => g.name === p.device)
  const speed = (k: string) => `${bytes(s?.rates[k] ?? 0)}/s`
  const percent = (n: number) => `${n.toFixed(0)}%`

  const graphs: Partial<Record<Group['kind'], (x: Sample) => number>> = {
    cpu: (x) => x.cpu,
    memory: (x) => (100 * x.memUsed) / x.memTotal,
    gpu: (x) => (part && gpu(x, part)?.busy) ?? 0,
  }
  const line = (get: (x: Sample) => number) =>
    history.map((h, i) => `${(60 - history.length + i) * (100 / 59)},${39 - get(h) * 0.38}`).join(' ')

  const facts = $derived.by(() => {
    if (selected === 'temps') return (s?.temps ?? []).map((t) => ({ name: t.name, value: degrees(t.value) }))
    if (selected !== 'kernel') return part?.facts ?? []
    const rate = (k: string) => `${Math.round(s?.rates[k] ?? 0).toLocaleString()} per second`
    const stall = (k: string) => `${(s?.pressure[k] ?? 0).toFixed(1)}% of the last 10 s`
    return [
      { name: 'Waiting for CPU', value: stall('cpu') },
      { name: 'Waiting for memory', value: stall('memory') },
      { name: 'Waiting for disk', value: stall('io') },
      { name: 'Context switches', value: rate('ctxt') },
      { name: 'Interrupts', value: rate('intr') },
      { name: 'Page faults', value: rate('pgfault') },
      { name: 'Page faults from disk', value: rate('pgmajfault') },
      { name: 'Swap in use', value: bytes(s?.swapUsed ?? 0) },
    ]
  })
</script>

{#snippet meter(name: string, value: string, get: (x: Sample) => number)}
  <span class="mt-3 block">
    <span class="narrow-type flex justify-between gap-3 tabular-nums"><span class="text-dim">{name}</span>{value}</span>
    <span class="bg-line/60 mt-1 block h-2"><span class="bg-load block h-full origin-left" class:live={jumped(get)} style:transform="scaleX({s ? Math.min(100, get(s)) / 100 : 0})"></span></span>
  </span>
{/snippet}

{#snippet figure(name: string, value: string)}
  <span class="narrow-type flex justify-between gap-3 tabular-nums"><span class="text-dim">{name}</span>{value}</span>
{/snippet}

{#snippet block(p: Group)}
  {@const g = gpu(s, p)}
  <svelte:element
    this={only ? 'div' : 'button'}
    role={only ? 'group' : 'button'}
    aria-label={p.title}
    aria-pressed={only ? undefined : selected === key(p)}
    onclick={only ? undefined : () => pick(key(p))}
    class="bg-raised flex h-full w-full flex-col items-stretch justify-start rounded-md border p-3.5 text-left transition-colors {only ? 'border-line' : selected === key(p) ? 'border-accent' : 'border-line hover:border-dim'}"
  >
    <span class="flex items-baseline justify-between gap-4">
      <span class="line-clamp-2 min-w-0 text-base leading-snug font-semibold" title={p.title}>{p.title}</span>
      {#if p.kind === 'cpu' && s}
        <span class="narrow-type shrink-0 tabular-nums">{percent(s.cpu)} load{cpuTemp ? `, ${degrees(cpuTemp)}` : ''}</span>
      {/if}
    </span>
    <span class="text-dim narrow-type block">{p.brief}</span>

    {#if p.kind === 'cpu'}
      <span class="mt-3 flex flex-wrap gap-3">
        {#each p.dies ?? [] as die}
          <span class="grid min-w-40 flex-1 grid-cols-[repeat(auto-fit,minmax(2.6rem,1fr))] gap-1.5">
            {#each die as core}
              <span class="text-center">
                <span class="border-line bg-page flex h-20 gap-px border">
                  {#each core as id}
                    <span class="flex-1" title="Thread {id}: {percent(threads.get(id)?.busy ?? 0)}">
                      <span class="bg-load block h-full origin-bottom" class:live={jumped(busy(id))} style:transform="scaleY({(threads.get(id)?.busy ?? 0) / 100})"></span>
                    </span>
                  {/each}
                </span>
                <span class="text-dim narrow-type mt-1 block text-xs tabular-nums">{((threads.get(core[0])?.mhz ?? 0) / 1000).toFixed(1)} GHz</span>
              </span>
            {/each}
          </span>
        {/each}
      </span>
    {:else if s && p.kind === 'memory'}
      {@render meter('In use', bytes(s.memUsed), (x) => (100 * x.memUsed) / x.memTotal)}
      <span class="mt-3 block">{@render figure('In swap', bytes(s.swapUsed))}</span>
    {:else if g}
      {@render meter('Load', percent(g.busy), (x) => gpu(x, p)?.busy ?? 0)}
      {@render meter('Video memory', bytes(g.vramUsed), (x) => (100 * (gpu(x, p)?.vramUsed ?? 0)) / g.vramTotal)}
      <span class="mt-3 block">{@render figure(`${g.mhz.toFixed(0)} MHz`, `${g.watts.toFixed(0)} W, ${degrees(g.temp)}`)}</span>
    {:else if p.kind === 'disk'}
      <span class="mt-3 block space-y-1">{@render figure('Reading', speed(`read:${p.device}`))}{@render figure('Writing', speed(`write:${p.device}`))}</span>
    {:else if p.kind === 'network'}
      <span class="mt-3 block space-y-1">{@render figure('Receiving', speed(`down:${p.device}`))}{@render figure('Sending', speed(`up:${p.device}`))}</span>
    {/if}
  </svelte:element>
{/snippet}

<div class="mb-6" class:launch>
  {#if only}
    <div class="grid grid-cols-[repeat(auto-fit,minmax(15rem,1fr))] gap-3">
      {#each [...top, ...bus] as p (key(p))}{@render block(p)}{/each}
    </div>
  {:else}
    <!-- Lines are the links between parts: memory bus on the right, device bus below. -->
    <div class="memory-row grid sm:grid-cols-[1fr_2rem_14rem]">
      {#each top as p, i (key(p))}
        {#if i}<span class="memory-wire border-dim h-4 border-l max-sm:ml-8 sm:h-auto sm:self-center sm:border-t-2 sm:border-l-0" aria-hidden="true"></span>{/if}
        {@render block(p)}
      {/each}
    </div>
    <span class="trunk border-dim ml-8 block h-4 w-0 border-l-2" aria-hidden="true"></span>
    <!-- Each cell draws its own piece of the bus, so a wrapped row is never wired to the block above it. -->
    <div class="devices overflow-x-clip">
      <div class="-mr-3 grid grid-cols-[repeat(auto-fit,minmax(11.5rem,1fr))] gap-y-4">
        {#each bus as p (key(p))}
          <div class="border-dim flex flex-col border-t-2 pr-3"><span class="border-dim ml-8 block h-4 w-0 shrink-0 border-l-2" aria-hidden="true"></span>{@render block(p)}</div>
        {/each}
      </div>
    </div>

    <div class="mt-8 flex flex-wrap gap-x-5 gap-y-1" role="group" aria-label="More about this PC">
      {#each [...(part && !rest.includes(part) ? [part] : []), ...rest].map((p) => [key(p), p.kind === 'system' ? 'Motherboard' : p.title]).concat([['temps', 'Temperatures'], ['kernel', 'Kernel activity']]) as [id, name]}
        <button
          class="border-b-2 py-1 {selected === id ? 'border-accent font-semibold' : 'text-dim hover:text-ink border-transparent'}"
          aria-pressed={selected === id}
          onclick={() => pick(id)}>{name}</button
        >
      {/each}
    </div>
    {#if selected}
    <div class="border-line flex flex-wrap items-start gap-x-10 gap-y-5 border-t pt-4">
      {#key selected}<dl in:fade={quick(140)} class="grid flex-1 grid-cols-[10.5rem_minmax(12rem,1fr)] gap-x-4 gap-y-1.5">
        {#each facts as f}
          <dt class="text-dim">{f.name}</dt>
          <dd class="break-words tabular-nums">{f.value}</dd>
        {/each}
      </dl>{/key}
      {#if part && graphs[part.kind]}
        <figure class="w-64 max-sm:w-full">
          <svg viewBox="0 0 100 40" preserveAspectRatio="none" class="border-line h-24 w-full border-b" aria-hidden="true">
            <polyline points={line(graphs[part.kind]!)} fill="none" stroke="var(--color-load)" stroke-width="2" vector-effect="non-scaling-stroke" />
          </svg>
          <figcaption class="text-dim narrow-type mt-1">{part.kind === 'memory' ? 'Use' : 'Load'} over the last {settings.interval === 1 ? 'minute' : `${settings.interval} minutes`}, 0 to 100%</figcaption>
        </figure>
      {/if}
    </div>
    {:else}
      <p class="text-dim border-line border-t pt-3">Click a part to see its details.</p>
    {/if}
  {/if}
</div>

<style>
  .live {
    transition: transform 250ms cubic-bezier(0.25, 1, 0.5, 1);
  }

  /* Power-on: current leaves the processor, then the parts it reaches appear. */
  .launch .memory-wire {
    transform-origin: left;
    animation: wire-x 180ms 80ms ease-out backwards;
  }
  .launch .trunk {
    transform-origin: top;
    animation: wire-y 100ms 80ms ease-out backwards;
  }
  .launch .memory-row > :global(:last-child) {
    animation: appear 220ms 220ms ease-out backwards;
  }
  .launch .devices {
    animation: reveal 420ms 180ms cubic-bezier(0.25, 1, 0.5, 1) backwards;
  }
  @keyframes wire-x {
    from {
      transform: scaleX(0);
    }
  }
  @keyframes wire-y {
    from {
      transform: scaleY(0);
    }
  }
  @keyframes appear {
    from {
      opacity: 0;
    }
  }
  @keyframes reveal {
    from {
      clip-path: inset(0 100% 100% 0);
    }
    to {
      clip-path: inset(0);
    }
  }
</style>
