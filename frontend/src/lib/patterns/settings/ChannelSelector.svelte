<script lang="ts">
  import {copy, getLocale} from '../../../copy/index.svelte.js'
  import {TextField} from '../../components/ui/index.js'
  import {channelGroups, channelMeta} from './channels.js'

  type Props = {
    overrides?: string[];
    selected: readonly string[];
    mode?: 'single' | 'multiple';
    unavailable?: Readonly<Record<string, string>>;
    id?: string;
    onChange: (selected: string[]) => void;
  }

  let {selected, overrides = [], mode = 'multiple', unavailable = {}, id = 'channel-selector', onChange}: Props = $props()
  let query = $state('')
  let normalizedQuery = $derived(query.trim().toLocaleLowerCase())
  let groups = $derived(channelGroups().map((group) => ({
    ...group,
    channels: group.channels.filter((channel) => !normalizedQuery
      || channel.label.toLocaleLowerCase().includes(normalizedQuery)
      || label(channel).toLowerCase().includes(normalizedQuery)
      || channel.id.toLocaleLowerCase().includes(normalizedQuery)),
  })).filter((group) => group.channels.length > 0))

  import {processingText as t} from '../processing/labels.js'
  import type {ChannelOption} from './channels.js'

  function rows(items: ChannelOption[]) {
    const result = new Map<string, ChannelOption[]>()
    for (const item of items) {
      const meta = channelMeta(item.id)!
      const key = meta.side === 'unpaired' ? item.id : meta.family + ':' + meta.pairKey + ':' + meta.axis
      const row = result.get(key) ?? []
      row.push(item)
      result.set(key, row)
    }
    return [...result.values()].map(row => row.sort((a,b) => channelMeta(a.id)!.side.localeCompare(channelMeta(b.id)!.side)))
  }
  function label(item: ChannelOption) {
    const name = item.label.replace(/\b(Left|Right)\b/g, '').trim()
    const eye: Record<string,string> = {'Gaze X':'水平注视 X','Gaze Y':'垂直注视 Y','Openness':'睁眼程度','Pupil Diameter':'瞳孔直径','Pupil Dilation':'瞳孔扩张'}
    return getLocale() === 'zh-CN' ? eye[name] ?? name : name
  }

  function toggle(channel: string) {
    if (mode === 'single') {
      if (!selected.includes(channel)) onChange([channel])
      return
    }
    onChange(selected.includes(channel)
      ? selected.filter((current) => current !== channel)
      : [...selected, channel])
  }

  function toggleMany(ids: readonly string[]) {
    const available = ids.filter(id => selected.includes(id) || !unavailable[id])
    const allSelected = available.every(id => selected.includes(id))
    onChange(allSelected ? selected.filter(id => !available.includes(id)) : [...new Set([...selected, ...available])])
  }
</script>

{#snippet cell(channel: ChannelOption, name: string)}
  {@const reason = selected.includes(channel.id) ? undefined : unavailable[channel.id]}
  {@const custom = overrides.includes(channel.id)}
  <button type="button" class="focus-ring flex min-w-0 items-center justify-center gap-1 rounded-md border border-border bg-surface-raised px-2 py-1.5 text-sm aria-pressed:border-accent aria-pressed:bg-accent/15 aria-pressed:text-accent disabled:opacity-40"
    aria-label={channel.label} aria-pressed={selected.includes(channel.id)} aria-describedby={reason || custom ? id + channel.id : undefined}
    title={reason ?? channel.label} disabled={!!reason} onclick={() => toggle(channel.id)}>
    <span aria-hidden="true" class="w-3">{selected.includes(channel.id) ? '✓' : ''}</span>{name}
    {#if custom}<span class="text-xs text-warning">◆</span>{/if}
  </button>
  {#if reason || custom}<span class="sr-only" id={id + channel.id}>{reason ?? t('Custom profile','独立配置')}</span>{/if}
{/snippet}

<div class="grid min-w-0 gap-3" {id}>
  <TextField type="search" label={copy.text.searchChannels} bind:value={query} placeholder={copy.text.searchChannelsPlaceholder} />
  <div class="flex justify-between text-xs text-text-muted">
    <span aria-live="polite">{t('Selected','已选')} {selected.length}</span>
    {#if overrides.length}<span><span class="text-warning">◆</span> {t('Custom profile','独立配置')}</span>{/if}
  </div>
  <div class="grid max-h-[min(25rem,calc(100dvh-17rem))] min-w-0 gap-5 overflow-y-auto pr-2">
    {#each groups as group (group.category)}
      {@const ids = group.channels.map(item => item.id)}
      <section class="grid gap-1.5" aria-labelledby={id + group.category}>
        <div class="flex items-center justify-between border-b border-border pb-2">
          <h4 class="font-semibold" id={id + group.category}>{group.category}</h4>
          {#if mode === 'multiple'}
            <button class="focus-ring text-sm text-accent" onclick={() => toggleMany(ids)}>{ids.every(i => selected.includes(i) || unavailable[i]) ? t('Clear group','取消全选') : t('Select group','全选本组')}</button>
          {/if}
        </div>
        {#if mode === 'multiple' && ids.some(i => channelMeta(i)?.axis === 'x')}
          <div class="matrix text-xs text-accent">
            <span class="text-text-muted">{t('Gaze','注视方向')}</span>
            {#each ['left','right'] as side}
              {@const axes = ids.filter(i => channelMeta(i)?.side === side && channelMeta(i)?.axis)}
              <div class="text-center">
                {#if axes.length === 2}
                  <button class="focus-ring py-1" aria-label={t('Select X/Y','选择 X/Y') + '：' + channelMeta(axes[0]!)!.label} onclick={() => toggleMany(axes)}>
                    {side === 'left' ? t('Left • both axes','左眼双轴') : t('Right • both axes','右眼双轴')}
                  </button>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
        {#each rows(group.channels) as row}
          {#if row.length === 2}
            <div class="matrix">
              <span class="text-sm text-text-muted">{label(row[0]!)}</span>
              {@render cell(row[0]!, t('Left','左侧'))}
              {@render cell(row[1]!, t('Right','右侧'))}
              {#if mode === 'multiple'}
                <button class="focus-ring text-xs text-accent" aria-label={t('Select Left/Right','选择左右') + '：' + row[0]!.label} onclick={() => toggleMany(row.map(item => item.id))}>
                  {row.every(item => selected.includes(item.id) || unavailable[item.id]) ? t('Clear pair','取消双选') : t('Both','选两侧')}
                </button>
              {/if}
            </div>
          {:else}
            {#each row as item}{@render cell(item, item.label)}{/each}
          {/if}
        {/each}
      </section>
    {:else}
      <p class="text-sm text-text-muted">{copy.text.noMatchingChannels}</p>
    {/each}
  </div>
</div>

<style>
  .matrix {display:grid;grid-template-columns:minmax(0,1.6fr) repeat(2,minmax(0,1fr)) 4rem;gap:.5rem;align-items:center}
</style>
