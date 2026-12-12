<script lang="ts">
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
  let profile = $state<ProcessingDraft['defaultChannel'] | null>(null)
  let profileKey = $state('')
  let now = $state(Date.now())
  let previewStatus = $derived<'live' | 'stale' | 'unavailable'>(!processing.state.previewSample ? 'unavailable' : now - processing.state.previewReceivedAt > 2000 ? 'stale' : 'live')
  let overviewStatus = $derived<'live' | 'stale' | 'unavailable'>(!processing.state.overviewSample ? 'unavailable' : now - processing.state.overviewReceivedAt > 2000 ? 'stale' : 'live')
  let overviewValues = $derived(Object.fromEntries((processing.state.overviewSample?.channels ?? []).map(item => [item.channel, item.appliedValid ? item.applied : undefined])))
  let sample = $derived(processing.state.previewSample?.channels.find(item => item.channel === (previewChannel ?? selected[0])))
  let tabs = $derived([
    {value: 'edit', label: copy.processingWorkbench.dataProcessing},
    {value: 'groups', label: copy.text.mutualExclusion},
    {value: 'overview', label: copy.processingWorkbench.dataOverview},
  ] satisfies Array<{value: Section; label: string}>)
  let differing = $derived(selected.length > 1 && processing.state.draft !== null && selected.some(id => {
    const first = processing.state.draft!.overrides.find(item => item.name === selected[0])?.channel ?? processing.state.draft!.defaultChannel
    const current = processing.state.draft!.overrides.find(item => item.name === id)?.channel ?? processing.state.draft!.defaultChannel
    return JSON.stringify(first) !== JSON.stringify(current)
  }))
  let effectiveProfile = $derived(profile ?? processing.state.draft?.defaultChannel ?? null)

  $effect(() => {
    const draft = processing.state.draft
    if (draft && selected.length > 0 && !processing.state.dirty) {
      profile = clone(draft.overrides.find(item => item.name === selected[0])?.channel ?? draft.defaultChannel)
    }
  })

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
    const first = values[0]
    const draft = processing.state.draft
    profile = draft && first ? clone(draft.overrides.find(item => item.name === first)?.channel ?? draft.defaultChannel) : null
    profileKey = values.join('|')
  }
  function clone(value: ProcessingDraft['defaultChannel']): ProcessingDraft['defaultChannel'] {
    return {calibration: {...value.calibration}, tuning: {...value.tuning}, filter: {...value.filter}, dropout: {...value.dropout}}
  }
  function applyProfile() {
    if (!profile || selected.length === 0) return
    processing.updateDraft(draft => {
      for (const id of selected) {
        const index = draft.overrides.findIndex(item => item.name === id)
        if (index < 0) draft.overrides.push({name: id, channel: clone(profile!)})
        else draft.overrides[index] = {name: id, channel: clone(profile!)}
      }
    })
  }
  function clearOverrides() {
    processing.updateDraft(draft => { draft.overrides = draft.overrides.filter(item => !selected.includes(item.name)) })
    profile = processing.state.draft ? clone(processing.state.draft.defaultChannel) : null
  }
  function setProfile(value: ProcessingDraft['defaultChannel']) {
    if (selected.length === 1) {
      profile = clone(value)
      processing.updateDraft(draft => {
        const index = draft.overrides.findIndex(item => item.name === selected[0])
        if (index < 0) draft.overrides.push({name: selected[0]!, channel: clone(value)})
        else draft.overrides[index] = {name: selected[0]!, channel: clone(value)}
      })
    } else if (selected.length > 1) profile = clone(value)
    else processing.updateDraft(draft => { draft.defaultChannel = clone(value) })
  }
</script>

<main class="page-grid min-w-0" aria-label={copy.navigation.processing}>
  <PageHeader title={copy.navigation.processing} description={copy.processingWorkbench.description} />
  {#if processing.state.status === 'loading'}
    <p role="status">{copy.state.loading}</p>
  {:else if processing.state.draft === null}
    <p role="alert">{copy.text.settingsUnavailable}</p>
  {:else}
    {@const draft = processing.state.draft}
    <Stack gap="lg">
      {#if processing.state.problem}<ProblemBanner title={processing.state.problem.title} detail={processing.state.problem.detail} tone={processing.state.problem.tone} />{/if}
      {#if processing.state.dirty}<p role="status" class="rounded-lg border border-warning bg-warning/10 px-4 py-3 text-warning">{copy.processingWorkbench.unsavedPreview}</p>{/if}
      <Tabs items={tabs} bind:value={section}>
        {#if section === 'edit'}
          <FormSection title={copy.text.processingProfiles} description={copy.text.processingProfilesDescription}>
            <NumberField label={`${copy.text.activeStale} (> 0)`} value={draft.activeStaleAfterMs} min={1} step={1} oninput={event => {
              const value = event.currentTarget.valueAsNumber
              if (Number.isFinite(value)) processing.updateDraft(next => { next.activeStaleAfterMs = value })
            }} />
            <ChannelSelectorDialog selected={selected} triggerLabel={copy.processingWorkbench.selectChannels} title={copy.processingWorkbench.selectChannels} onChange={choose} />
            {#if selected.length > 0}
              {#if differing}<p role="status" class="text-warning">{copy.processingWorkbench.mixedValues}</p>{/if}
              <div class="flex flex-wrap gap-2">
                <Button label={copy.processingWorkbench.applyProfile} onclick={applyProfile} />
                <Button label={copy.processingWorkbench.clearOverrides} tone="secondary" onclick={clearOverrides} />
              </div>
              <label class="flex items-center gap-2 text-text"><input type="checkbox" bind:checked={previewOn} />{copy.processingWorkbench.livePreview}</label>
              {#if previewOn}
                <label class="grid gap-1 text-sm font-semibold text-text">{copy.processingWorkbench.previewChannel}
                  <select class="form-control focus-ring" value={previewChannel ?? selected[0]} onchange={event => previewChannel = event.currentTarget.value}>
                    {#each selected as id}<option value={id}>{channelLabel(id)}</option>{/each}
                  </select>
                </label>
                {#if !processing.state.canSave}<p role="alert" class="text-danger">{copy.processingWorkbench.invalidDraftPreview}</p>{/if}
                <p role="status" class="text-sm text-text-muted">{previewStatus === 'live' ? copy.processingWorkbench.live : previewStatus === 'stale' ? copy.processingWorkbench.stale : copy.processingWorkbench.previewUnavailable}</p>
                {#if processing.state.previewSample?.warmup}<p class="text-warning">{copy.processingWorkbench.warmup}</p>{/if}
                <div class="grid min-w-0 gap-2 min-[641px]:grid-cols-3">
                  <div class="surface-card"><p class="text-sm text-text-muted">{copy.processingWorkbench.input}</p><strong class="text-xl tabular-nums">{sample?.inputValid ? sample.input : '—'}</strong></div>
                  <div class="surface-card"><p class="text-sm text-text-muted">{copy.processingWorkbench.draftResult}</p><strong class="text-xl tabular-nums">{sample?.draftValid ? sample.draft : '—'}</strong></div>
                  <div class="surface-card"><p class="text-sm text-text-muted">{copy.processingWorkbench.appliedResult}</p><strong class="text-xl tabular-nums">{sample?.appliedValid ? sample.applied : '—'}</strong></div>
                </div>
                {#if sample}
                  {@const values = [sample.inputValid ? sample.input : undefined, sample.draftValid ? sample.draft : undefined, sample.appliedValid ? sample.applied : undefined]}
                  {@const known = values.filter((value): value is number => value !== undefined && Number.isFinite(value))}
                  {@const lower = channelMeta(previewChannel ?? selected[0] ?? '')?.family === 'gaze' ? -1 : Math.min(0, ...known)}
                  {@const upper = channelMeta(previewChannel ?? selected[0] ?? '')?.family === 'gaze' ? 1 : Math.max(1, ...known)}
                  <div class="grid gap-1 rounded-lg border border-border bg-surface p-3" aria-label={copy.processingWorkbench.sharedAxis}>
                    {#each values as value, index}
                      <div class="flex items-center gap-2"><span class="w-24 shrink-0 text-xs text-text-muted">{[copy.processingWorkbench.input, copy.processingWorkbench.draftResult, copy.processingWorkbench.appliedResult][index]}</span><div class="relative h-2 flex-1 rounded bg-surface-raised">{#if value !== undefined}<span class="absolute h-2 w-1 bg-accent" style:left={`${Math.max(0, Math.min(100, (value - lower) / Math.max(0.001, upper - lower) * 100))}%`}></span>{/if}</div></div>
                    {/each}
                    <div class="flex justify-between text-xs text-text-muted"><span>{lower}</span><span>{upper}</span></div>
                  </div>
                {/if}
              {/if}
            {/if}
            {#if effectiveProfile}
              {#key profileKey}
                <ProcessingChannelFields value={effectiveProfile} onChange={setProfile} />
              {/key}
            {/if}
          </FormSection>
        {:else if section === 'groups'}
          <FormSection title={copy.text.mutualExclusion} description={copy.text.mutualDescription}>
            <MutualExclusionEditor values={draft.mutualExclusion} onChange={values => processing.updateDraft(next => { next.mutualExclusion = values })} />
          </FormSection>
        {:else}
          <section class="grid min-w-0 gap-3">
            <h2 class="text-lg font-semibold text-text">{copy.processingWorkbench.dataOverview}</h2>
            <p role="status" class="text-text-muted">{overviewStatus === 'live' ? copy.processingWorkbench.live : overviewStatus === 'stale' ? copy.processingWorkbench.stale : copy.processingWorkbench.overviewUnavailable}</p>
            <ChannelOverviewLayout values={overviewValues} status={overviewStatus} />
          </section>
        {/if}
      </Tabs>
      {#if processing.state.dirty}
        <div class="flex flex-wrap gap-2">
          <Button label={copy.processingWorkbench.saveApply} disabled={!processing.state.canSave} onclick={() => void processing.save()} />
          <Button label={copy.text.discard} tone="secondary" onclick={() => processing.discard()} />
        </div>
      {/if}
    </Stack>
  {/if}
</main>
