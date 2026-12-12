import {describe, expect, it} from 'vitest'
import {createProcessingModule} from './module.svelte.js'
import type {ProcessingPort} from '../../wails/ports.js'
import type {ProcessingSampleWire, ProcessingSettingsWire} from '../../wails/types.js'

function sample(): ProcessingSettingsWire {
  return {activeStaleAfterMs: 1000, mutualExclusion: [], overrides: [], defaultChannel: {
    calibration: {enabled: true, neutral: 0, min: -1, max: 1, gain: 1, invert: false},
    tuning: {deadzone: 0, gain: 1, exponent: 1, clampEnabled: false, clampMin: -1, clampMax: 1},
    filter: {mode: 'ema', emaAlpha: 0.5, minCutoff: 1, beta: 0, derivativeCutoff: 1},
    dropout: {holdDurationMs: 10, decayDurationMs: 20, staleAfterMs: 30},
  }}
}

describe('independent Processing draft', () => {
  it('keeps a dirty draft through unrelated saved refresh and saves only Processing', async () => {
    const saved = sample()
    const calls: Array<[ProcessingSettingsWire, ProcessingSettingsWire]> = []
    const port: ProcessingPort = {
      get: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: saved}),
      validate: async value => ({revision: 1, updatedAt: '', processing: value}),
      save: async (expected, proposed) => { calls.push([expected, proposed]); return {revision: 2, updatedAt: '', fileRevision: 2, processing: proposed, persisted: true, applied: true} },
    }
    const module = createProcessingModule(port)
    await module.start()
    module.updateDraft(next => { next.activeStaleAfterMs = 2000 })
    await module.refresh()
    expect(module.state.draft?.activeStaleAfterMs).toBe(2000)
    expect(module.state.dirty).toBe(true)
    expect(await module.save()).toBe(true)
    expect(calls[0]?.[0].activeStaleAfterMs).toBe(1000)
    expect(calls[0]?.[1].activeStaleAfterMs).toBe(2000)
    expect(module.state.dirty).toBe(false)
  })

  it('retains draft and error when save is rejected or not applied', async () => {
    const port: ProcessingPort = {
      get: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: sample()}),
      validate: async value => ({revision: 1, updatedAt: '', processing: value}),
      save: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: sample(), persisted: false, applied: false, problem: {code: 'conflict', message: 'Changed elsewhere'}}),
    }
    const module = createProcessingModule(port)
    await module.start()
    module.updateDraft(next => { next.activeStaleAfterMs = 2000 })
    expect(await module.save()).toBe(false)
    expect(module.state.draft?.activeStaleAfterMs).toBe(2000)
    expect(module.state.conflict).toBe(true)
  })

  it('rejects invalid numeric draft before preview or save', async () => {
    let validated = 0
    const port: ProcessingPort = {
      get: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: sample()}),
      validate: async value => { validated++; return {revision: 1, updatedAt: '', processing: value} },
      save: async () => { throw new Error('must not save') },
    }
    const module = createProcessingModule(port)
    await module.start()
    module.updateDraft(next => { next.defaultChannel.tuning.deadzone = 1 })
    expect(module.state.canSave).toBe(false)
    module.updateDraft(next => { next.defaultChannel.tuning.deadzone = 0; next.activeStaleAfterMs = 0 })
    expect(module.state.canSave).toBe(false)
    module.updateDraft(next => { next.activeStaleAfterMs = 1000; next.defaultChannel.dropout.staleAfterMs = 0 })
    expect(module.state.canSave).toBe(false)
    expect(await module.save()).toBe(false)
    expect(validated).toBe(0)
  })

  it('accepts matching preview samples and releases the consumer when hidden', async () => {
    let listener: ((value: ProcessingSampleWire) => void) | undefined
    const stopped: number[] = []
    const port: ProcessingPort = {
      get: async () => ({revision: 1, updatedAt: '', fileRevision: 1, processing: sample()}),
      validate: async value => ({revision: 1, updatedAt: '', processing: value}),
      save: async (_expected, value) => ({revision: 2, updatedAt: '', fileRevision: 2, processing: value, persisted: true, applied: true}),
      startPreview: async () => ({token: 1}),
      updatePreview: async token => ({token}),
      stopPreview: async token => { stopped.push(token); return {token} },
      onSample: callback => { listener = callback; return () => { listener = undefined } },
    }
    const module = createProcessingModule(port)
    await module.start()
    await module.setStream('preview', ['eye.left_openness'], module.state.draft)
    listener?.({token: 2, generation: 1, revision: 1, atNs: 1, warmup: false, channels: [{channel: 'eye.left_openness', input: 0.2, inputValid: true, applied: 0.3, appliedValid: true, draft: 0.4, draftValid: true}]})
    expect(module.state.previewSample).toBeNull()
    listener?.({token: 1, generation: 1, revision: 1, atNs: 2, warmup: false, channels: [{channel: 'eye.left_openness', input: 0.2, inputValid: true, applied: 0.3, appliedValid: true, draft: 0.4, draftValid: true}]})
    expect(module.state.previewSample?.channels[0]?.draft).toBe(0.4)
    await module.clearStream('preview')
    expect(stopped).toEqual([1])
    expect(module.state.previewSample).toBeNull()
  })
})
