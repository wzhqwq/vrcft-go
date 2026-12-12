<script lang="ts">
  import {processingText} from './labels.js'
  type Props = {label: string; value?: number; min?: number; max?: number; unit?: string; status?: 'live' | 'stale' | 'unavailable'}
  let {label, value, min, max, unit = '', status = 'live'}: Props = $props()
  let finite = $derived(value !== undefined && Number.isFinite(value))
  let bounded = $derived(min !== undefined && max !== undefined && max > min)
  let windowMin = $derived(bounded ? min! : finite ? Math.min(0, Math.floor(value!)) : 0)
  let windowMax = $derived(bounded ? max! : finite ? Math.max(1, Math.ceil(value!)) : 1)
  let position = $derived(finite ? Math.min(100, Math.max(0, (value! - windowMin) / (windowMax - windowMin) * 100)) : 0)
  let clipped = $derived(finite && (value! < windowMin || value! > windowMax))
</script>

<div class="grid min-w-0 gap-2 rounded-lg border border-border bg-surface p-3" aria-label={`${label} value plot`}>
  <div class="flex items-baseline justify-between gap-2"><span class="min-w-0 text-sm font-semibold text-text">{label}</span><strong class="tabular-nums text-lg text-text">{finite ? value : '—'}{unit}</strong></div>
  <div class="relative h-3 rounded-full bg-surface-raised" role="img" aria-label={`${label}: ${finite ? value : status}`}>
    {#if finite}<span class="absolute top-0 h-3 w-1 rounded bg-accent" style:left={`${position}%`}></span>{/if}
  </div>
  <div class="flex justify-between text-xs tabular-nums text-text-muted"><span>{windowMin}</span><span>{bounded ? '' : processingText('Adaptive display window', '自适应显示范围')}</span><span>{windowMax}</span></div>
  {#if clipped}<p class="text-xs text-danger">{processingText('Outside display range', '超出显示范围')}</p>{/if}
  {#if status !== 'live'}<p class="text-xs text-text-muted">{status}</p>{/if}
</div>
