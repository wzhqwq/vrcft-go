import {fireEvent, render, screen, waitFor} from '@testing-library/svelte'
import {describe, expect, it} from 'vitest'
import {setLanguagePreference} from '../copy/index.svelte.js'
import {createProcessingModule} from '../lib/modules/processing/module.svelte.js'
import type {ProcessingPort} from '../lib/wails/ports.js'
import type {ProcessingSettingsWire} from '../lib/wails/types.js'
import ProcessingPage from './ProcessingPage.svelte'

function sample(): ProcessingSettingsWire {
  return {activeStaleAfterMs: 1000, overrides: [], mutualExclusion: [], defaultChannel: {
    calibration: {enabled: true, neutral: 0, min: -1, max: 1, gain: 1, invert: false},
    tuning: {deadzone: 0, gain: 1, exponent: 1, clampEnabled: false, clampMin: -1, clampMax: 1},
    filter: {mode: 'ema', emaAlpha: 0.5, minCutoff: 1, beta: 0, derivativeCutoff: 1},
    dropout: {holdDurationMs: 10, decayDurationMs: 20, staleAfterMs: 30},
  }}
}

function module() {
  const port: ProcessingPort = {
    get: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: sample()}),
    validate: async value => ({revision: 1, updatedAt: '', processing: value}),
    save: async (_expected, value) => ({revision: 2, updatedAt: '', fileRevision: 2, processing: value, persisted: true, applied: true}),
  }
  return createProcessingModule(port)
}

describe('Processing page', () => {
  it('keeps its draft across internal tabs and explains unsaved preview', async () => {
    setLanguagePreference('en-US')
    const processing = module()
    await processing.start()
    render(ProcessingPage, {props: {processing}})
    await fireEvent.input(screen.getByRole('spinbutton', {name: /Active channel timeout \(ms\)/}), {target: {value: '2000'}})
    expect(screen.getByText(/Preview uses unsaved changes/)).toBeVisible()
    await fireEvent.click(screen.getByRole('tab', {name: 'Mutual exclusion groups'}))
    await fireEvent.click(screen.getByRole('tab', {name: 'Data processing'}))
    expect(screen.getByRole('spinbutton', {name: /Active channel timeout \(ms\)/})).toHaveValue(2000)
  })

  it('applies one profile to selected channels on edit and restores defaults', async () => {
    setLanguagePreference('en-US')
    const processing = module()
    await processing.start()
    render(ProcessingPage, {props: {processing}})
    await fireEvent.click(screen.getByRole('button', {name: 'Select channels to edit'}))
    await fireEvent.click(screen.getByRole('button', {name: 'Left Openness'}))
    await fireEvent.click(screen.getByRole('button', {name: 'Right Openness'}))
    await fireEvent.click(screen.getByRole('button', {name: 'Done'}))
    expect(processing.state.draft?.overrides).toEqual([])
    await fireEvent.click(screen.getByRole('switch', {name: 'Enable input calibration'}))
    await waitFor(() => expect(processing.state.draft?.overrides.map(item => item.name)).toEqual(['eye.left_openness', 'eye.right_openness']))
    expect(screen.getByRole('button', {name: 'Restore defaults'})).toBeVisible()
    await fireEvent.click(screen.getByRole('button', {name: 'Restore defaults'}))
    expect(processing.state.draft?.overrides).toEqual([])
  })
})
