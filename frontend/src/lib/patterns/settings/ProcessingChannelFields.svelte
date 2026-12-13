<script lang="ts">
  import {Tabs as BitsTabs} from 'bits-ui'
  import {copy} from '../../../copy/index.svelte.js'
  import {ResponsiveGrid} from '../../components/layout/index.js'
  import {NumberField, SelectField, SwitchField} from '../../components/ui/index.js'
  import BoundedNumberField from '../processing/BoundedNumberField.svelte'
  import type {ProcessingChannel} from '../../modules/settings/form.js'

  type ProcessingStage = 'calibration' | 'tuning' | 'filter' | 'dropout'
  type Props = {
    value: Readonly<ProcessingChannel>;
    defaults?: ProcessingChannel;
    id?: string;
    onChange: (value: ProcessingChannel) => void;
  }

  let stages = $derived([
    {value: 'calibration', label: copy.text.calibration},
    {value: 'tuning', label: copy.text.tuning},
    {value: 'filter', label: copy.text.filter},
    {value: 'dropout', label: copy.text.dropout},
  ] satisfies Array<{value: ProcessingStage; label: string}>)
  let filterModes = $derived([
    {value: 'none', label: copy.text.noFilter},
    {value: 'ema', label: 'EMA'},
    {value: 'one_euro', label: 'One Euro'},
  ])

  let {value, defaults, id = 'processing-channel', onChange}: Props = $props()
  let stage = $state<ProcessingStage>('calibration')

  function marked<S extends ProcessingStage>(label: string, section: S, key: keyof ProcessingChannel[S]) {
    return defaults && defaults[section][key] !== value[section][key] ? label + '  ◆' : label
  }

  function update(next: ProcessingChannel) {
    onChange({
      calibration: {...next.calibration},
      tuning: {...next.tuning},
      filter: {...next.filter},
      dropout: {...next.dropout},
    })
  }

  function calibration(key: keyof ProcessingChannel['calibration'], next: number | boolean) {
    update({...value, calibration: {...value.calibration, [key]: next}})
  }

  function tuning(key: keyof ProcessingChannel['tuning'], next: number | boolean) {
    update({...value, tuning: {...value.tuning, [key]: next}})
  }

  function filter(key: keyof ProcessingChannel['filter'], next: number | string) {
    update({...value, filter: {...value.filter, [key]: next}})
  }

  function dropout(key: keyof ProcessingChannel['dropout'], next: number) {
    update({...value, dropout: {...value.dropout, [key]: next}})
  }
</script>

<div class="min-h-0 min-w-0" id={id} tabindex="-1">
  <BitsTabs.Root bind:value={stage} orientation="horizontal" class="grid h-full min-w-0 grid-rows-[auto_minmax(0,1fr)] gap-3">
    <BitsTabs.List class="flex min-w-0 overflow-x-auto gap-1 border-b border-border pb-2">
      {#each stages as item (item.value)}
        <BitsTabs.Trigger
          value={item.value}
          class="focus-ring whitespace-nowrap rounded-md px-3 py-2 text-left font-semibold text-text-muted transition-colors data-[state=active]:bg-surface-raised data-[state=active]:text-text"
        >
          {item.label}
          {#if defaults && JSON.stringify(defaults[item.value]) !== JSON.stringify(value[item.value])}<span class="text-xs text-accent">◆</span>{/if}
        </BitsTabs.Trigger>
      {/each}
    </BitsTabs.List>
    <BitsTabs.Content value={stage} class="min-h-0 min-w-0 overflow-y-auto px-1 pb-2 [scrollbar-gutter:stable]">
      {#if stage === 'calibration'}
        <ResponsiveGrid>
          <div class="col-span-full"><SwitchField label={marked(copy.text.enableCalibration, 'calibration', 'enabled')} description={copy.text.enableCalibrationDescription} bind:checked={() => value.calibration.enabled, (next) => calibration('enabled', next)} /></div>
          {#if value.calibration.enabled}
            <NumberField label={marked(copy.text.neutral, 'calibration', 'neutral')} description={`${copy.text.neutralDescription} min ≤ neutral ≤ max`} value={value.calibration.neutral} step="any" oninput={(event) => calibration('neutral', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.min, 'calibration', 'min')} description={`${copy.text.minDescription} min ≤ neutral; min ≠ max`} value={value.calibration.min} step="any" oninput={(event) => calibration('min', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.max, 'calibration', 'max')} description={`${copy.text.maxDescription} max ≥ neutral; max ≠ min`} value={value.calibration.max} step="any" oninput={(event) => calibration('max', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.calibrationGain, 'calibration', 'gain')} description={`${copy.text.calibrationGainDescription} > 0`} value={value.calibration.gain} step="any" oninput={(event) => calibration('gain', event.currentTarget.valueAsNumber)} />
            <div class="col-span-full"><SwitchField label={marked(copy.text.invertCalibration, 'calibration', 'invert')} description={copy.text.invertCalibrationDescription} bind:checked={() => value.calibration.invert, (next) => calibration('invert', next)} /></div>
          {/if}
        </ResponsiveGrid>
      {:else if stage === 'tuning'}
        <ResponsiveGrid>
          <BoundedNumberField label={marked(copy.text.deadzone, 'tuning', 'deadzone')} value={value.tuning.deadzone} min={0} max={1} maxInclusive={false} onChange={next => tuning('deadzone', next)} />
          <NumberField label={marked(copy.text.tuningGain, 'tuning', 'gain')} description={`${copy.text.tuningGainDescription} > 0`} value={value.tuning.gain} step="any" oninput={(event) => tuning('gain', event.currentTarget.valueAsNumber)} />
          <NumberField label={marked(copy.text.exponent, 'tuning', 'exponent')} description={`${copy.text.exponentDescription} > 0`} value={value.tuning.exponent} step="any" oninput={(event) => tuning('exponent', event.currentTarget.valueAsNumber)} />
          <div class="col-span-full"><SwitchField label={marked(copy.text.enableClamp, 'tuning', 'clampEnabled')} description={copy.text.enableClampDescription} bind:checked={() => value.tuning.clampEnabled, (next) => tuning('clampEnabled', next)} /></div>
          {#if value.tuning.clampEnabled}
            <NumberField label={marked(copy.text.clampMin, 'tuning', 'clampMin')} description="min < max" value={value.tuning.clampMin} step="any" oninput={(event) => tuning('clampMin', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.clampMax, 'tuning', 'clampMax')} description="max > min" value={value.tuning.clampMax} step="any" oninput={(event) => tuning('clampMax', event.currentTarget.valueAsNumber)} />
          {/if}
        </ResponsiveGrid>
      {:else if stage === 'filter'}
        <ResponsiveGrid>
          <SelectField label={marked(copy.text.filterMode, 'filter', 'mode')} description={copy.text.filterModeDescription} value={value.filter.mode} options={filterModes} onValueChange={(next) => filter('mode', next)} />
          {#if value.filter.mode === 'ema'}
            <BoundedNumberField label={marked(copy.text.emaAlpha, 'filter', 'emaAlpha')} value={value.filter.emaAlpha} min={0} max={1} minInclusive={false} onChange={next => filter('emaAlpha', next)} />
          {:else if value.filter.mode === 'one_euro'}
            <NumberField label={marked(copy.text.minCutoff, 'filter', 'minCutoff')} description={`${copy.text.minCutoffDescription} > 0`} value={value.filter.minCutoff} step="any" oninput={(event) => filter('minCutoff', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.filterBeta, 'filter', 'beta')} description={`${copy.text.filterBetaDescription} ≥ 0`} value={value.filter.beta} min={0} step="any" oninput={(event) => filter('beta', event.currentTarget.valueAsNumber)} />
            <NumberField label={marked(copy.text.derivativeCutoff, 'filter', 'derivativeCutoff')} description={`${copy.text.derivativeCutoffDescription} > 0`} value={value.filter.derivativeCutoff} step="any" oninput={(event) => filter('derivativeCutoff', event.currentTarget.valueAsNumber)} />
          {/if}
        </ResponsiveGrid>
      {:else}
        <ResponsiveGrid>
          <NumberField label={marked(copy.text.holdDuration, 'dropout', 'holdDurationMs')} description={`${copy.text.holdDurationDescription} ≥ 0 ms`} value={value.dropout.holdDurationMs} min={0} step={1} oninput={(event) => dropout('holdDurationMs', event.currentTarget.valueAsNumber)} />
          <NumberField label={marked(copy.text.decayDuration, 'dropout', 'decayDurationMs')} description={`${copy.text.decayDurationDescription} ≥ 0 ms`} value={value.dropout.decayDurationMs} min={0} step={1} oninput={(event) => dropout('decayDurationMs', event.currentTarget.valueAsNumber)} />
          <NumberField label={marked(copy.text.staleAfter, 'dropout', 'staleAfterMs')} description={`${copy.text.staleAfterDescription} > 0 ms`} value={value.dropout.staleAfterMs} min={1} step={1} oninput={(event) => dropout('staleAfterMs', event.currentTarget.valueAsNumber)} />
        </ResponsiveGrid>
      {/if}
    </BitsTabs.Content>
  </BitsTabs.Root>
</div>
