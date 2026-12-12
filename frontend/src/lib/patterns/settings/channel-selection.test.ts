import {fireEvent, render, screen, within} from '@testing-library/svelte'
import {beforeEach, describe, expect, it} from 'vitest'
import ChannelSelector from './ChannelSelector.svelte'
import {channelMeta, pairedChannels} from './channels.js'
import {setLanguagePreference} from '../../../copy/index.svelte.js'

describe('channel selection semantics', () => {
  beforeEach(() => setLanguagePreference('zh-CN'))
  it('identifies side and axis relationships for eye and expression channels', () => {
    expect(channelMeta('eye.left_gaze_x')).toMatchObject({side: 'left', axis: 'x', family: 'gaze'})
    expect(pairedChannels('eye.left_gaze_x', 'side')).toEqual(['eye.left_gaze_x', 'eye.right_gaze_x'])
    expect(pairedChannels('eye.left_gaze_x', 'axis')).toEqual(['eye.left_gaze_x', 'eye.left_gaze_y'])
    expect(pairedChannels('expression:JawOpen', 'side')).toEqual(['expression:JawOpen'])
  })

  it('selects a visible side pair and respects unavailable channels', async () => {
    const changes: string[][] = []
    render(ChannelSelector, {props: {selected: [], unavailable: {'eye.right_openness': 'Assigned'}, onChange: value => changes.push(value)}})
    await fireEvent.input(screen.getByRole('searchbox', {name: '搜索通道'}), {target: {value: 'openness'}})
    const group = screen.getByRole('region', {name: '眼动'})
    await fireEvent.click(within(group).getByRole('button', {name: '选择左右：Left Openness'}))
    expect(changes.at(-1)).toEqual(['eye.left_openness'])
    expect(within(group).getByRole('button', {name: 'Right Openness'})).toBeDisabled()
  })

  it('selects an X/Y pair in one action', async () => {
    const changes: string[][] = []
    render(ChannelSelector, {props: {selected: [], onChange: value => changes.push(value)}})
    await fireEvent.input(screen.getByRole('searchbox', {name: '搜索通道'}), {target: {value: 'left gaze'}})
    await fireEvent.click(screen.getByRole('button', {name: '选择 X/Y：Left Gaze X'}))
    expect(changes.at(-1)).toEqual(['eye.left_gaze_x', 'eye.left_gaze_y'])
  })
})
