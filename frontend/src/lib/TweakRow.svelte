<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Undo2 from '@lucide/svelte/icons/undo-2'
  import { slide } from 'svelte/transition'
  import { fullName, isSwitch, label, openURL, type Tweak } from './api'
  import { quick } from './settings.svelte'

  let { tweak: t, value, busy, onchange, onrestore }: {
    tweak: Tweak
    value: string | undefined
    busy: boolean
    onchange: (value: string) => void
    onrestore: () => void
  } = $props()

  let open = $state(false)
  const options = $derived(t.options ?? [])
  const shown = $derived(value ?? t.current)
  const on = $derived(shown === options[1])
</script>

<li class="border-line border-b last:border-0">
  <div class="flex flex-wrap items-center gap-x-4">
    <button class="hover:bg-raised -ml-3 flex min-w-64 flex-1 items-start gap-3 rounded-lg px-3 py-3 text-left" aria-expanded={open} onclick={() => (open = !open)}>
      <ChevronRight class="text-dim mt-0.5 size-4 shrink-0 transition-transform {open ? 'rotate-90' : ''}" aria-hidden="true" />
      <span>
        <span class="text-base font-medium">{t.name}</span>
        {#if t.device}<span class="text-dim">{t.device}</span>{/if}
        {#if t.risk !== 'low'}
          <span class="text-warn ml-2 inline-flex items-center gap-1 align-middle"><CircleAlert class="size-3.5" aria-hidden="true" />{t.risk === 'high' ? 'High' : 'Medium'} risk</span>
        {/if}
        <span class="text-dim block max-w-prose">{t.about}</span>
      </span>
    </button>

    {#if !t.unavailable}
      <div class="flex w-48 items-center justify-end gap-2 py-2 max-sm:ml-7">
        {#if isSwitch(t)}
          <span class="text-dim">{label(t, shown)}</span>
          <button
            role="switch"
            aria-checked={on}
            aria-label={fullName(t)}
            disabled={busy}
            onclick={() => onchange(on ? options[0] : options[1])}
            class="h-6 w-10 rounded-full border p-0.5 transition-colors disabled:cursor-not-allowed disabled:opacity-50 {on ? 'bg-accent border-accent' : 'bg-raised border-dim'}"
          >
            <span class="block size-4.5 rounded-full transition-transform {on ? 'bg-on-accent translate-x-4' : 'bg-dim'}"></span>
          </button>
        {:else if options.length}
          <select class="field min-w-0 flex-1" aria-label={fullName(t)} disabled={busy} value={shown} onchange={(e) => onchange(e.currentTarget.value)}>
            {#if !options.includes(shown)}<option value={shown} disabled>{shown}</option>{/if}
            {#each options as o}<option value={o}>{o}{t.unit ? ` ${t.unit}` : ''}</option>{/each}
          </select>
        {:else}
          <input
            class="field min-w-0 flex-1 text-right tabular-nums"
            type="number"
            step="1"
            min={t.min}
            max={t.max}
            aria-label={fullName(t)}
            disabled={busy}
            value={shown}
            onchange={(e) => onchange(e.currentTarget.value || t.current)}
          />
          {#if t.unit}<span class="text-dim">{t.unit}</span>{/if}
        {/if}
      </div>
    {/if}
  </div>

  <div class="space-y-1.5 pl-7 [&>*:last-child]:mb-3">
    {#if t.unavailable}<p class="text-dim">{t.unavailable}</p>{/if}
    {#if value !== undefined}<p transition:slide={quick(160)} class="text-accent">Not applied yet. Now: {label(t, t.current)}</p>{/if}
    {#if t.changed}
      <p class="flex flex-wrap items-center gap-x-2">
        Changed from {label(t, t.original)}{t.persist ? ', kept after reboot' : ', until reboot'}
        <button class="text-accent inline-flex items-center gap-1 underline underline-offset-2" disabled={busy} onclick={onrestore}><Undo2 class="size-3.5" aria-hidden="true" />Restore</button>
        {#if t.applied !== t.current}<span class="text-warn">Another program has since set it to {label(t, t.current)}.</span>{/if}
      </p>
    {/if}
    {#if t.recommended && t.recommended !== shown}
      <p class="flex items-start gap-2">
        <Lightbulb class="text-accent mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <span>
          Suggested: {label(t, t.recommended)}. {t.reason}
          <button class="text-accent underline underline-offset-2" disabled={busy} onclick={() => onchange(t.recommended)}>Use it</button>
        </span>
      </p>
    {/if}
    {#if open}
      <dl transition:slide={quick(200)} class="grid max-w-prose grid-cols-[6rem_1fr] gap-x-4 gap-y-1.5 pt-1">
        <dt class="text-dim">Effect</dt>
        <dd>{t.effect}</dd>
        <dt class="text-dim">Downside</dt>
        <dd>{t.downside}</dd>
        {#if t.max > t.min}
          <dt class="text-dim">Range</dt>
          <dd>{t.min} to {t.max}</dd>
        {/if}
        <dt class="text-dim">Reference</dt>
        <dd><button class="text-accent text-left break-all underline underline-offset-2" onclick={() => openURL(t.doc)}>{t.doc}</button></dd>
      </dl>
    {/if}
  </div>
</li>
