<script lang="ts">
  import {processingText} from './labels.js'
  type Props = {label: string; x?: number; y?: number; min?: number; max?: number; status?: 'live' | 'stale' | 'unavailable'}
  let {label, x, y, min, max, status = 'live'}: Props = $props()
  let finite = $derived(x !== undefined && y !== undefined && Number.isFinite(x) && Number.isFinite(y))
  let bounded = $derived(min !== undefined && max !== undefined && max > min)
  let low = $derived(bounded ? min! : finite ? Math.min(-1, Math.floor(x!), Math.floor(y!)) : -1)
  let high = $derived(bounded ? max! : finite ? Math.max(1, Math.ceil(x!), Math.ceil(y!)) : 1)
  let px = $derived(finite ? Math.min(100, Math.max(0, (x! - low) / (high - low) * 100)) : 50)
  let py = $derived(finite ? Math.min(100, Math.max(0, (high - y!) / (high - low) * 100)) : 50)
  let clipped = $derived(finite && (x! < low || x! > high || y! < low || y! > high))
</script>

<div class="grid min-w-0 gap-2 rounded-lg border border-border bg-surface p-3">
  <strong class="text-sm text-text">{label}</strong>
  <div class="relative mx-auto aspect-square w-full max-w-40 border border-border bg-surface-raised" role="img" aria-label={`${label} X/Y plot`}>
    <span class="absolute inset-y-0 left-1/2 border-l border-border"></span><span class="absolute inset-x-0 top-1/2 border-t border-border"></span>
    {#if finite}<span class="absolute h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-full border border-surface bg-accent" style:left={`${px}%`} style:top={`${py}%`}></span>{/if}
    <span class="absolute bottom-0 right-1 text-xs text-text-muted">X →</span><span class="absolute left-1 top-0 text-xs text-text-muted">Y ↑</span>
  </div>
  <div class="flex justify-between text-xs text-text-muted"><span>{low}</span><span>{high}</span></div>
  <p class="text-center tabular-nums text-text">X {finite ? x : '—'} · Y {finite ? y : '—'}</p>
  {#if !bounded}<p class="text-center text-xs text-text-muted">{processingText('Adaptive display window', '自适应显示范围')}</p>{/if}
  {#if clipped}<p class="text-xs text-danger">{processingText('Outside display range', '超出显示范围')}</p>{/if}
  {#if status !== 'live'}<p class="text-xs text-text-muted">{status}</p>{/if}
</div>
