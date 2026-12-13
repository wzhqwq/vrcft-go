<script lang="ts">
  import {processingText as t} from '../lib/patterns/processing/labels.js'
  import {copy} from '../copy/index.svelte.js'
  import {onMount} from 'svelte'
  import {Button, NumberField, Tabs} from '../lib/components/ui/index.js'
  import {PageHeader, Stack} from '../lib/components/layout/index.js'
  import {FormSection, ProblemBanner} from '../lib/patterns/index.js'
  import ChannelSelectorDialog from '../lib/patterns/settings/ChannelSelectorDialog.svelte'
  import MutualExclusionEditor from '../lib/patterns/settings/MutualExclusionEditor.svelte'
  import ProcessingChannelFields from '../lib/patterns/settings/ProcessingChannelFields.svelte'
  import ChannelOverviewLayout from '../lib/patterns/processing/ChannelOverviewLayout.svelte'
  import {channelCatalog, channelLabel, channelMeta, pairedChannels} from '../lib/patterns/settings/channels.js'
  import type {ProcessingModule, ProcessingDraft} from '../lib/modules/processing/module.svelte.js'

  type Section = 'edit' | 'groups' | 'overview'
  type Props = {processing: ProcessingModule}
  let {processing}: Props = $props()
  let section = $state<Section>('edit')
  let selected = $state<string[]>([])
  let previewChannel = $state<string | null>(null)
  let previewOn = $state(false)
  let now = $state(Date.now())
  let sample = $derived(processing.state.previewSample?.channels.find(item => item.channel === (previewChannel ?? selected[0])))
  let previewStatus = $derived<'live' | 'stale' | 'unavailable'>(!sample || !sample.inputValid && !sample.appliedValid && !sample.draftValid ? 'unavailable' : now - processing.state.previewReceivedAt > 2000 ? 'stale' : 'live')
  let overviewStatus = $derived<'live' | 'stale' | 'unavailable'>(!processing.state.overviewSample ? 'unavailable' : now - processing.state.overviewReceivedAt > 2000 ? 'stale' : 'live')
  let overviewValues = $derived(Object.fromEntries((processing.state.overviewSample?.channels ?? []).map(item => [item.channel, item.appliedValid ? item.applied : undefined])))
  let tabs = $derived([
    {value: 'edit', label: copy.processingWorkbench.dataProcessing},
    {value: 'groups', label: copy.text.mutualExclusion},
    {value: 'overview', label: copy.processingWorkbench.dataOverview},
  ] satisfies Array<{value: Section; label: string}>)
  let overrides = $derived(processing.state.draft?.overrides.map(item => item.name) ?? [])
  let customCount = $derived(selected.filter(id => overrides.includes(id)).length)
  function profileFor(id?: string) {
    const draft = processing.state.draft
    return draft?.overrides.find(item => item.name === id)?.channel ?? draft?.defaultChannel
  }
  let effectiveProfile = $derived(profileFor(selected[0]))
  let differing = $derived(selected.slice(1).some(id => JSON.stringify(profileFor(id)) !== JSON.stringify(effectiveProfile)))

  onMount(() => {
    const timer = window.setInterval(() => { now = Date.now() }, 500)
    return () => { window.clearInterval(timer); void processing.clearStream('preview'); void processing.clearStream('overview') }
  })

  $effect(() => {
    if (section !== 'overview') { void processing.clearStream('overview'); return }
    void processing.setStream('overview', channelCatalog.map(channel => channel.id), null)
    return () => { void processing.clearStream('overview') }
  })

  $effect(() => {
    const draft = processing.state.draft
    const channel = previewChannel ?? selected[0]
    if (!previewOn || section !== 'edit' || !channel || !draft || !processing.state.canSave) {
      void processing.clearStream('preview')
      return
    }
    const axes = pairedChannels(channel, 'axis')
    const channels = axes.length > 1 ? axes : [channel]
    const timer = window.setTimeout(() => { void processing.setStream('preview', channels, draft) }, 180)
    return () => window.clearTimeout(timer)
  })

  function choose(values: string[]) {
    selected = values
    if (previewChannel && !values.includes(previewChannel)) previewChannel = values[0] ?? null
    if (!values.length) previewOn = false
  }
  function clearOverrides() {
    processing.updateDraft(draft => { draft.overrides = draft.overrides.filter(item => !selected.includes(item.name)) })
  }
  function setProfile(value: ProcessingDraft['defaultChannel']) {
    processing.updateDraft(draft => {
      if (!selected.length) { draft.defaultChannel = value; return }
      for (const name of selected) {
        const channel = {calibration: {...value.calibration}, tuning: {...value.tuning}, filter: {...value.filter}, dropout: {...value.dropout}}
        const existing = draft.overrides.find(item => item.name === name)
        if (existing) existing.channel = channel
        else draft.overrides.push({name, channel})
      }
    })
  }
</script>

<main class="flex h-full min-w-0 flex-col gap-3" aria-label={copy.navigation.processing}>
  <PageHeader title={copy.navigation.processing} description={copy.processingWorkbench.description} />
  {#if processing.state.status === 'loading'}
    <p role="status">{copy.state.loading}</p>
  {:else if processing.state.draft === null}
    <p role="alert">{copy.text.settingsUnavailable}</p>
  {:else}
    {@const draft = processing.state.draft}
    <Stack gap="md" class="min-h-0 flex-1">
      {#if processing.state.problem}<ProblemBanner title={processing.state.problem.title} detail={processing.state.problem.detail} tone={processing.state.problem.tone} />{/if}
      <Tabs fill items={tabs} bind:value={section}>
        {#if section === 'edit'}
          <div class="flex h-full min-w-0 flex-col gap-3">
          <section class="surface-card shrink-0 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 class="font-semibold">{t('Global settings','全局设置')}</h2>
              <p class="text-sm text-text-muted">{t('Channels without input for this long become inactive.','所有通道共用此时限。超过时限没有输入，通道将变为非活跃。')}</p>
            </div>
            <div class="w-60">
              <NumberField label={copy.text.activeStale} description="≥ 1 ms" value={draft.activeStaleAfterMs} min={1} step={1} oninput={event => {
                const value = event.currentTarget.valueAsNumber
                if (Number.isFinite(value)) processing.updateDraft(next => { next.activeStaleAfterMs = value })
              }} />
            </div>
          </section>
          <section class="surface-card flex min-w-0 flex-1 flex-col gap-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h2 class="text-lg font-semibold">{copy.text.processingProfiles}</h2>
              <div class="flex rounded-lg border border-border p-1">
                <button class="focus-ring rounded-md px-4 py-2 font-semibold text-text-muted aria-pressed:bg-surface-raised aria-pressed:text-text" aria-pressed={!selected.length} onclick={() => choose([])}>{t('Defaults','默认配置')}</button>
                <ChannelSelectorDialog scope {selected} {overrides} emptyText={t('Specific channels','指定通道') + (selected.length ? ' · ' + selected.length : '')} triggerLabel={copy.processingWorkbench.selectChannels} title={copy.processingWorkbench.selectChannels} onChange={choose} />
              </div>
            </div>
            {#if !selected.length}
              <p class="text-sm text-text-muted">{t('Used by all channels without a custom profile.','适用于所有未单独配置的通道。要单独调整，请选择「指定通道」。')}</p>
            {:else}
              <div class="flex flex-wrap items-center gap-2">
                {#each selected.slice(0,4) as id}
                  <span class="rounded-md bg-surface-raised px-2 py-1 text-sm">{channelLabel(id)}{#if overrides.includes(id)} <span class="text-warning">◆</span>{/if}</span>
                {/each}
                {#if selected.length > 4}<span>+{selected.length - 4}</span>{/if}
                {#if customCount}
                  <button class="focus-ring ml-auto text-sm text-accent" onclick={clearOverrides}>{t('Restore defaults','恢复默认配置')}</button>
                {/if}
              </div>
              {#if differing}
                <div class="flex flex-wrap items-center gap-3 rounded-lg border border-warning p-3">
                  <p>{t('These profiles differ. Copy all settings from','所选配置不同。将以下通道的全部参数复制给其他选中通道')} · {channelLabel(selected[0]!)}</p>
                  <Button label={t('Unify in draft','在草稿中统一配置')} onclick={() => setProfile(effectiveProfile!)} />
                </div>
              {:else}
                <p class="text-sm text-text-muted">{t('Changes affect all selected channels.','修改将同步到所有选中通道。')} {#if customCount}<span class="text-warning">◆</span> {t('Custom profile','独立配置')} · <span class="text-accent">◆</span> {t('Differs from defaults','参数与默认值不同')}{/if}</p>
              {/if}
            {/if}
            <div class="editor" class:split={selected.length > 0 && !differing}>
              {#if selected.length}
              <aside class="min-w-0 self-start rounded-lg border border-border px-3 py-2">
                <div class="flex flex-wrap items-center gap-3">
                  <label class="flex items-center gap-2 font-semibold"><input type="checkbox" class="accent-accent" bind:checked={previewOn} />{copy.processingWorkbench.livePreview}</label>
                  {#if previewOn}
                    <span class="text-sm text-text-muted" role="status">{!processing.state.canSave ? copy.processingWorkbench.invalidDraftPreview : previewStatus === 'unavailable' ? t('Waiting for input','等待输入') : previewStatus === 'stale' ? copy.processingWorkbench.stale : processing.state.previewSample?.warmup ? copy.processingWorkbench.warmup : copy.processingWorkbench.live}</span>
                    {#if selected.length > 1}
                      <select class="focus-ring ml-auto max-w-full rounded-md bg-surface-raised px-2 py-1 text-sm" aria-label={copy.processingWorkbench.previewChannel} value={previewChannel ?? selected[0]} onchange={event => previewChannel = event.currentTarget.value}>
                        {#each selected as id}<option value={id}>{channelLabel(id)}</option>{/each}
                      </select>
                    {/if}
                  {/if}
                </div>
                {#if previewOn}
                  {@const values = [sample?.inputValid ? sample.input : undefined, sample?.appliedValid ? sample.applied : undefined, sample?.draftValid ? sample.draft : undefined]}
                  {@const known = values.filter((v): v is number => v !== undefined)}
                  {@const lower = Math.min(channelMeta(previewChannel ?? selected[0]!)?.family === 'gaze' ? -1 : 0, ...known)}
                  {@const upper = Math.max(1, ...known)}
                  <div class="mt-2 grid grid-cols-[auto_auto_1fr] items-center gap-x-4 gap-y-1 text-sm">
                    {#each values as v,i}
                      <span>{[copy.processingWorkbench.input,t('Applied','当前生效'),t('Draft','草稿预览')][i]}</span>
                      <strong class="text-right font-mono text-lg" title={v?.toString()}>{v?.toFixed(3) ?? '—'}</strong>
                      <div class="relative mx-1 h-1.5 rounded-full bg-surface-raised">
                        {#if v !== undefined}
                          {@const point = (v-lower)/(upper-lower)*100}
                          {@const zero = -lower/(upper-lower)*100}
                          <span class="absolute h-full rounded-full opacity-50" style:background={['#94a3b8','#60a5fa','var(--color-accent)'][i]} style:left={Math.min(point,zero)+'%'} style:width={Math.abs(point-zero)+'%'}></span>
                          <span class="absolute top-1/2 size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full motion-safe:transition-[left] motion-safe:duration-100" style:background={['#94a3b8','#60a5fa','var(--color-accent)'][i]} style:left={point+'%'}></span>
                        {/if}
                      </div>
                    {/each}
                    <div class="col-start-3 flex justify-between text-xs text-text-muted"><span>{lower}</span><span>{upper}</span></div>
                  </div>
                {/if}
              </aside>
            {/if}
            {#if effectiveProfile && !differing}
              <ProcessingChannelFields value={effectiveProfile} defaults={selected.length ? draft.defaultChannel : undefined} onChange={setProfile} />
            {/if}
            </div>
          </section>
          </div>
        {:else if section === 'groups'}
          <FormSection title={copy.text.mutualExclusion} description={copy.text.mutualDescription}>
            <MutualExclusionEditor {overrides} values={draft.mutualExclusion} onChange={values => processing.updateDraft(next => { next.mutualExclusion = values })} />
          </FormSection>
        {:else}
          <section class="grid min-w-0 gap-3">
            <h2 class="text-lg font-semibold text-text">{copy.processingWorkbench.dataOverview}</h2>
            <p role="status" class="text-text-muted">{overviewStatus === 'live' ? copy.processingWorkbench.live : overviewStatus === 'stale' ? copy.processingWorkbench.stale : copy.processingWorkbench.overviewUnavailable}</p>
            <ChannelOverviewLayout values={overviewValues} status={overviewStatus} />
          </section>
        {/if}
      </Tabs>
    </Stack>
    <footer class="surface-sticky-footer shrink-0 mt-auto items-center">
      <p class="min-w-0 flex-1 text-sm" class:text-warning={processing.state.dirty} role="status">{processing.state.dirty ? copy.processingWorkbench.unsavedPreview : t('No unsaved changes','没有未保存的更改')}</p>
      <Button label={copy.text.discard} disabled={!processing.state.dirty || processing.state.saving} tone="secondary" onclick={() => processing.discard()} />
      <Button label={copy.processingWorkbench.saveApply} disabled={!processing.state.dirty || !processing.state.canSave} onclick={() => void processing.save()} />
    </footer>
  {/if}
</main>

<style>
  .editor {
    display: grid;
    flex: 1 0 14rem;
    min-width: 0;
    gap: .75rem;
    grid-template-rows: minmax(0, 1fr);
  }
  .editor :global(#processing-channel) { contain: size; min-height: 14rem; }
  .editor.split {
    flex-basis: auto;
    min-height: min-content;
    grid-template-rows: auto minmax(14rem, 1fr);
  }
  @media (min-width: 70rem) {
    .editor.split {
      min-height: 14rem;
      flex-basis: 14rem;
      grid-template-columns: minmax(0, 1fr) minmax(21rem, 32%);
      grid-template-rows: minmax(0, 1fr);
    }
    .split aside { grid-column: 2; grid-row: 1; }
  }
</style>
