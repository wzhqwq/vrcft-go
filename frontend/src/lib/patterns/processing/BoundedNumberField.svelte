<script lang="ts">
  import {processingText} from './labels.js'
  type Props = {
    label: string;
    value: number;
    min: number;
    max: number;
    minInclusive?: boolean;
    maxInclusive?: boolean;
    step?: number;
    id?: string;
    onChange: (value: number) => void;
  }

  let {label, value, min, max, minInclusive = true, maxInclusive = true, step = 0.01, id = globalThis.crypto?.randomUUID?.() ?? 'bounded-value', onChange}: Props = $props()
  let typed = $state<string | null>(null)
  let text = $derived(typed ?? String(value))
  let lower = $derived(minInclusive ? min : min + step)
  let upper = $derived(maxInclusive ? max : max - step)
  let range = $derived(`${min} ${minInclusive ? '≤' : '<'} value ${maxInclusive ? '≤' : '<'} ${max}`)
  let invalid = $derived(typed !== null && (typed.trim() === '' || !Number.isFinite(Number(typed)) || Number(typed) < min || Number(typed) > max || (!minInclusive && Number(typed) === min) || (!maxInclusive && Number(typed) === max)))

  function exact(input: string) {
    typed = input
    const number = Number(input)
    if (input.trim() !== '' && Number.isFinite(number) && number >= min && number <= max && (minInclusive || number !== min) && (maxInclusive || number !== max)) onChange(number)
  }
  function slide(input: string) {
    typed = null
    onChange(Number(input))
  }
</script>

<div class="grid min-w-0 gap-1.5">
  <label class="font-semibold text-text" for={`${id}-number`}>{label}</label>
  <p class="text-sm text-text-muted" id={`${id}-range`}>{range}</p>
  <div class="flex min-w-0 items-center gap-3">
    <input type="range" class="focus-ring min-w-0 flex-1 accent-accent" aria-label={label} min={lower} max={upper} {step} value={Math.min(upper, Math.max(lower, value))} oninput={event => slide(event.currentTarget.value)} />
    <input type="number" class="form-control focus-ring w-24 min-w-0" id={`${id}-number`} aria-describedby={`${id}-range`} aria-invalid={invalid ? 'true' : undefined} {step} value={text} oninput={event => exact(event.currentTarget.value)} />
  </div>
  {#if invalid}<p class="text-sm text-danger" role="alert">{processingText('Enter a value in the stated range.', '请输入所示范围内的数值。')}</p>{/if}
</div>
