<script lang="ts">
  import {channelCatalog, type ChannelFamily, type ChannelMeta, type ChannelSide} from '../settings/channels.js'
  import ChannelValuePlot from './ChannelValuePlot.svelte'
  import XYPlot from './XYPlot.svelte'
  import {processingText} from './labels.js'

  type Props = {values: Readonly<Record<string, number | undefined>>; status?: 'live' | 'stale' | 'unavailable'}
  let {values, status = 'live'}: Props = $props()
  const order: ChannelFamily[] = ['gaze', 'openness', 'pupil', 'eye', 'brow', 'cheek', 'mouth', 'neck', 'nose', 'jaw', 'tongue', 'other']
  const familyNames: Record<ChannelFamily, string> = {
    gaze: 'Gaze', openness: 'Openness', pupil: 'Pupil', eye: 'Eye expressions', brow: 'Brows',
    cheek: 'Cheeks', mouth: 'Mouth and lip', neck: 'Neck', nose: 'Nose', jaw: 'Jaw', tongue: 'Tongue', other: 'Other',
  }
  function items(side: ChannelSide, family: ChannelFamily): ChannelMeta[] {
    return channelCatalog.filter(channel => channel.side === side && channel.family === family
      && Object.hasOwn(values, channel.id) && channel.axis !== 'y')
  }
  function yPartner(channel: ChannelMeta): ChannelMeta | undefined {
    if (channel.axis !== 'x') return undefined
    return channelCatalog.find(candidate => candidate.side === channel.side && candidate.family === channel.family
      && candidate.pairKey === channel.pairKey && candidate.axis === 'y' && Object.hasOwn(values, candidate.id))
  }
  function scale(channel: ChannelMeta): {min?: number; max?: number} {
    if (channel.family === 'gaze') return {min: -1, max: 1}
    if (channel.family === 'openness' || channel.family === 'pupil' && channel.id.includes('dilation')) return {min: 0, max: 1}
    return {}
  }
  const columns = [{side: 'left', label: 'Left'}, {side: 'right', label: 'Right'}, {side: 'unpaired', label: 'Unpaired'}] as const
  const chineseFamilies: Record<ChannelFamily, string> = {
    gaze: '注视', openness: '睁眼', pupil: '瞳孔', eye: '眼部表情', brow: '眉部', cheek: '面颊',
    mouth: '嘴部与嘴唇', neck: '颈部', nose: '鼻部', jaw: '下颌', tongue: '舌部', other: '其他',
  }
</script>

<div class="grid min-w-0 gap-4 min-[641px]:grid-cols-2">
  {#each columns as column}
    {@const sideLabel = processingText(column.label, column.side === 'left' ? '左侧' : column.side === 'right' ? '右侧' : '无侧别')}
    <section class={`grid min-w-0 content-start gap-4 ${column.side === 'unpaired' ? 'min-[641px]:col-span-2' : ''}`} aria-label={sideLabel}>
      <h2 class="text-lg font-semibold text-text">{sideLabel}</h2>
      {#each order as family}
        {@const shown = items(column.side, family)}
        {#if shown.length}
          <div class="grid min-w-0 gap-2">
            <h3 class="text-sm font-semibold text-text-muted">{processingText(familyNames[family], chineseFamilies[family])}</h3>
            <div class="grid min-w-0 gap-2 min-[900px]:grid-cols-2">
              {#each shown as channel (channel.id)}
                {@const partner = yPartner(channel)}
                {#if partner}
                  <XYPlot label={channel.label.replace(/ X$/, '')} x={values[channel.id]} y={values[partner.id]} {...scale(channel)} {status} />
                {:else}
                  <ChannelValuePlot label={channel.label} value={values[channel.id]} {...scale(channel)} unit={channel.id.includes('pupil_diameter') ? ' mm' : ''} {status} />
                {/if}
              {/each}
            </div>
          </div>
        {/if}
      {/each}
    </section>
  {/each}
</div>
