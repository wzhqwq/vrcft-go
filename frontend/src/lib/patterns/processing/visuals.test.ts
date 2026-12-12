import {fireEvent, render, screen} from '@testing-library/svelte'
import {beforeEach, describe, expect, it} from 'vitest'
import {setLanguagePreference} from '../../../copy/index.svelte.js'
import BoundedNumberField from './BoundedNumberField.svelte'
import ChannelValuePlot from './ChannelValuePlot.svelte'
import XYPlot from './XYPlot.svelte'
import ChannelOverviewLayout from './ChannelOverviewLayout.svelte'

describe('processing controls and plots', () => {
  beforeEach(() => setLanguagePreference('en-US'))
  it('links slider and exact input without emitting invalid interim text', async () => {
    const changes: number[] = []
    render(BoundedNumberField, {props: {label: 'Deadzone', value: 0.25, min: 0, max: 1, maxInclusive: false, onChange: value => changes.push(value)}})
    expect(screen.getByText('0 ≤ value < 1')).toBeVisible()
    await fireEvent.input(screen.getByRole('slider', {name: 'Deadzone'}), {target: {value: '0.5'}})
    expect(changes).toEqual([0.5])
    await fireEvent.input(screen.getByRole('spinbutton', {name: 'Deadzone'}), {target: {value: ''}})
    expect(changes).toEqual([0.5])
    await fireEvent.input(screen.getByRole('spinbutton', {name: 'Deadzone'}), {target: {value: '1'}})
    expect(screen.getByRole('alert')).toBeVisible()
    expect(changes).toEqual([0.5])
  })

  it('shows scalar clipping and exact out-of-range values', () => {
    render(ChannelValuePlot, {props: {label: 'Openness', value: 1.4, min: 0, max: 1}})
    expect(screen.getByText('1.4')).toBeVisible()
    expect(screen.getByText(/outside display range/i)).toBeVisible()
  })

  it('places an XY point with labeled axes and exact coordinates', () => {
    render(XYPlot, {props: {label: 'Left Gaze', x: 0.25, y: -0.5, min: -1, max: 1}})
    expect(screen.getByText('X 0.25 · Y -0.5')).toBeVisible()
    expect(screen.getByLabelText('Left Gaze X/Y plot')).toBeVisible()
  })

  it('organizes side columns and unpaired channels by family', () => {
    render(ChannelOverviewLayout, {props: {values: {'eye.left_gaze_x': 0.25, 'eye.left_gaze_y': -0.5, 'eye.right_openness': 0.8, 'expression:JawOpen': 0.3}}})
    expect(screen.getByRole('region', {name: 'Left'})).toHaveTextContent('Left Gaze')
    expect(screen.getByRole('region', {name: 'Right'})).toHaveTextContent('Right Openness')
    expect(screen.getByRole('region', {name: 'Unpaired'})).toHaveTextContent('Jaw Open')
  })
})
