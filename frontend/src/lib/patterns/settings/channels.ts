import {getLocale} from '../../../copy/index.svelte.js'

export interface ChannelOption {
  id: string
  label: string
  category: string
}

export type ChannelSide = 'left' | 'right' | 'unpaired'
export type ChannelAxis = 'x' | 'y' | null
export type ChannelFamily = 'gaze' | 'openness' | 'pupil' | 'eye' | 'brow' | 'cheek' | 'mouth' | 'neck' | 'nose' | 'jaw' | 'tongue' | 'other'
export interface ChannelMeta extends ChannelOption {
  side: ChannelSide
  axis: ChannelAxis
  family: ChannelFamily
  pairKey: string
}

const eyeChannels = [
  ['eye.left_gaze_x', 'Left Gaze X'],
  ['eye.left_gaze_y', 'Left Gaze Y'],
  ['eye.right_gaze_x', 'Right Gaze X'],
  ['eye.right_gaze_y', 'Right Gaze Y'],
  ['eye.left_openness', 'Left Openness'],
  ['eye.right_openness', 'Right Openness'],
  ['eye.left_pupil_diameter', 'Left Pupil Diameter'],
  ['eye.right_pupil_diameter', 'Right Pupil Diameter'],
  ['eye.left_pupil_dilation', 'Left Pupil Dilation'],
  ['eye.right_pupil_dilation', 'Right Pupil Dilation'],
] as const

const expressionNames = [
  'EyeSquintRight', 'EyeSquintLeft',
  'BrowPinchRight', 'BrowPinchLeft', 'BrowLowererRight', 'BrowLowererLeft', 'BrowInnerUpRight', 'BrowInnerUpLeft', 'BrowOuterUpRight', 'BrowOuterUpLeft',
  'NoseSneerRight', 'NoseSneerLeft', 'NasalDilationRight', 'NasalDilationLeft', 'NasalConstrictRight', 'NasalConstrictLeft',
  'CheekSquintRight', 'CheekSquintLeft', 'CheekPuffSuckRight', 'CheekPuffSuckLeft',
  'JawOpen', 'MouthClosed', 'JawX', 'JawZ', 'JawClench', 'JawMandibleRaise',
  'LipSuckUpperRight', 'LipSuckUpperLeft', 'LipSuckLowerRight', 'LipSuckLowerLeft', 'LipSuckCornerRight', 'LipSuckCornerLeft',
  'LipFunnelUpperRight', 'LipFunnelUpperLeft', 'LipFunnelLowerRight', 'LipFunnelLowerLeft',
  'LipPuckerUpperRight', 'LipPuckerUpperLeft', 'LipPuckerLowerRight', 'LipPuckerLowerLeft',
  'MouthUpperUpRight', 'MouthUpperUpLeft', 'MouthLowerDownRight', 'MouthLowerDownLeft', 'MouthUpperDeepenRight', 'MouthUpperDeepenLeft', 'MouthUpperX', 'MouthLowerX',
  'MouthCornerPullRight', 'MouthCornerPullLeft', 'MouthCornerSlantRight', 'MouthCornerSlantLeft', 'MouthDimpleRight', 'MouthDimpleLeft',
  'MouthFrownRight', 'MouthFrownLeft', 'MouthStretchRight', 'MouthStretchLeft', 'MouthRaiserUpper', 'MouthRaiserLower',
  'MouthPressRight', 'MouthPressLeft', 'MouthTightenerRight', 'MouthTightenerLeft',
  'TongueOut', 'TongueX', 'TongueY', 'TongueRoll', 'TongueArchY', 'TongueShape', 'TongueTwistRight', 'TongueTwistLeft',
  'SoftPalateClose', 'ThroatSwallow', 'NeckFlexRight', 'NeckFlexLeft',
] as const

const categoryOrder = ['眼动', '眼部表情', '眉部', '鼻部', '面颊', '下颌', '嘴部', '舌部', '颈部与其他'] as const

function expressionCategory(name: string): string {
  if (name.startsWith('Eye')) return '眼部表情'
  if (name.startsWith('Brow')) return '眉部'
  if (name.startsWith('Nose') || name.startsWith('Nasal')) return '鼻部'
  if (name.startsWith('Cheek')) return '面颊'
  if (name.startsWith('Jaw')) return '下颌'
  if (name.startsWith('Mouth') || name.startsWith('Lip')) return '嘴部'
  if (name.startsWith('Tongue')) return '舌部'
  return '颈部与其他'
}

function readableName(name: string): string {
  return name.replace(/([a-z0-9])([A-Z])/g, '$1 $2')
}

export const channels: readonly ChannelOption[] = [
  ...eyeChannels.map(([id, label]) => ({id, label, category: '眼动'})),
  ...expressionNames.map((name) => ({id: `expression:${name}`, label: readableName(name), category: expressionCategory(name)})),
]

function describe(channel: ChannelOption): ChannelMeta {
  const {id, label, category} = channel
  const eye = id.startsWith('eye.')
  const name = eye ? id.slice(4) : id.replace('expression:', '')
  const side: ChannelSide = /(^|[._])left([._]|$)/i.test(name) || /Left/.test(name) ? 'left'
    : /(^|[._])right([._]|$)/i.test(name) || /Right/.test(name) ? 'right' : 'unpaired'
  const axis: ChannelAxis = /(?:_x|X)$/.test(name) ? 'x' : /(?:_y|Y)$/.test(name) ? 'y' : null
  const family: ChannelFamily = eye ? name.includes('gaze') ? 'gaze' : name.includes('openness') ? 'openness' : 'pupil'
    : name.startsWith('Eye') ? 'eye' : name.startsWith('Brow') ? 'brow'
      : name.startsWith('Cheek') ? 'cheek' : name.startsWith('Mouth') || name.startsWith('Lip') ? 'mouth'
        : name.startsWith('Neck') ? 'neck' : name.startsWith('Nose') || name.startsWith('Nasal') ? 'nose'
          : name.startsWith('Jaw') ? 'jaw' : name.startsWith('Tongue') ? 'tongue' : 'other'
  const pairKey = name.replace(/left|right/ig, '').replace(/(?:_x|_y|X|Y)$/, '')
  return {id, label, category, side, axis, family, pairKey}
}

export const channelCatalog: readonly ChannelMeta[] = channels.map(describe)
const catalogById = new Map(channelCatalog.map(channel => [channel.id, channel]))

export function channelMeta(id: string): ChannelMeta | undefined {
  return catalogById.get(id)
}

export function pairedChannels(id: string, dimension: 'side' | 'axis'): string[] {
  const current = channelMeta(id)
  if (!current) return []
  if (dimension === 'side' && current.side === 'unpaired') return [id]
  if (dimension === 'axis' && !current.axis) return [id]
  return channelCatalog.filter(channel => channel.family === current.family && channel.pairKey === current.pairKey
    && (dimension === 'side' ? channel.axis === current.axis && channel.side !== 'unpaired'
      : channel.side === current.side && channel.axis !== null)).map(channel => channel.id)
}

const labels = new Map(channels.map((channel) => [channel.id, channel.label]))

const englishCategories: Record<string, string> = {
  '眼动': 'Eye tracking', '眼部表情': 'Eye expressions', '眉部': 'Brows', '鼻部': 'Nose',
  '面颊': 'Cheeks', '下颌': 'Jaw', '嘴部': 'Mouth', '舌部': 'Tongue', '颈部与其他': 'Neck and other',
}

export function channelGroups(): Array<{category: string; channels: ChannelOption[]}> {
  const english = getLocale() === 'en-US'
  return categoryOrder.map((category) => ({
    category: english ? englishCategories[category]! : category,
    channels: channels.filter((channel) => channel.category === category),
  })).filter((group) => group.channels.length > 0)
}

export function channelLabel(id: string): string {
  return labels.get(id) ?? id
}
