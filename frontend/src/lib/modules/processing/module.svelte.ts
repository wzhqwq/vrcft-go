import type {ProcessingPort, Stop} from '../../wails/ports.js'
import type {ProcessingSampleWire, ProcessingSettingsWire, ProblemWire} from '../../wails/types.js'
import {presentProblem, type ProblemView} from '../../presentation/problem.js'
import type {SettingsCandidate} from '../settings/form.js'

export type ProcessingDraft = SettingsCandidate['processing']

function clone(value: ProcessingSettingsWire | ProcessingDraft): ProcessingDraft {
  const channel = (item: ProcessingDraft['defaultChannel']) => ({calibration: {...item.calibration}, tuning: {...item.tuning}, filter: {...item.filter}, dropout: {...item.dropout}})
  return {
    activeStaleAfterMs: value.activeStaleAfterMs,
    defaultChannel: channel(value.defaultChannel),
    overrides: (value.overrides ?? []).map(item => ({name: item.name, channel: channel(item.channel)})),
    mutualExclusion: (value.mutualExclusion ?? []).map(group => [...(group ?? [])]),
  }
}

export function validProcessing(value: ProcessingDraft): boolean {
  const finite = (item: unknown): boolean => typeof item === 'number' ? Number.isFinite(item)
    : item === null || typeof item !== 'object' ? true : Object.values(item).every(finite)
  const validChannel = (channel: ProcessingDraft['defaultChannel']) => finite(channel)
    && channel.tuning.deadzone >= 0 && channel.tuning.deadzone < 1
    && (channel.filter.mode !== 'ema' || channel.filter.emaAlpha > 0 && channel.filter.emaAlpha <= 1)
    && (!channel.calibration.enabled || channel.calibration.min <= channel.calibration.neutral
      && channel.calibration.neutral <= channel.calibration.max
      && channel.calibration.min !== channel.calibration.max && channel.calibration.gain > 0)
    && channel.tuning.gain > 0 && channel.tuning.exponent > 0
    && (!channel.tuning.clampEnabled || channel.tuning.clampMin < channel.tuning.clampMax)
    && channel.dropout.holdDurationMs >= 0 && channel.dropout.decayDurationMs >= 0 && channel.dropout.staleAfterMs > 0
    && (channel.filter.mode !== 'one_euro' || channel.filter.minCutoff > 0 && channel.filter.beta >= 0 && channel.filter.derivativeCutoff > 0)
  const names = value.overrides.map(item => item.name.trim())
  const grouped = value.mutualExclusion.flat()
  return value.activeStaleAfterMs > 0 && Number.isFinite(value.activeStaleAfterMs)
    && validChannel(value.defaultChannel) && value.overrides.every(item => validChannel(item.channel))
    && names.every(Boolean) && new Set(names).size === names.length
    && grouped.every(Boolean) && new Set(grouped).size === grouped.length
}

export interface ProcessingState {
  readonly server: ProcessingDraft | null
  readonly draft: ProcessingDraft | null
  readonly status: 'loading' | 'ready' | 'problem' | 'stale'
  readonly dirty: boolean
  readonly canSave: boolean
  readonly saving: boolean
  readonly problem: ProblemView | null
  readonly conflict: boolean
  readonly previewSample: ProcessingSampleWire | null
  readonly overviewSample: ProcessingSampleWire | null
  readonly previewReceivedAt: number
  readonly overviewReceivedAt: number
}

export interface ProcessingModule {
  readonly state: ProcessingState
  start(): Promise<void>
  refresh(): Promise<void>
  updateDraft(update: (draft: ProcessingDraft) => void): void
  save(): Promise<boolean>
  discard(): void
  dispose(): void
  setStream(kind: 'preview' | 'overview', channels: string[], draft: ProcessingDraft | null): Promise<void>
  clearStream(kind: 'preview' | 'overview'): Promise<void>
}

export function createProcessingModule(port: ProcessingPort): ProcessingModule {
  const data = $state<{server: ProcessingDraft | null; draft: ProcessingDraft | null; status: ProcessingState['status']; saving: boolean; problem: ProblemView | null; conflict: boolean; previewSample: ProcessingSampleWire | null; overviewSample: ProcessingSampleWire | null; previewReceivedAt: number; overviewReceivedAt: number}>({
    server: null, draft: null, status: 'loading', saving: false, problem: null, conflict: false, previewSample: null, overviewSample: null, previewReceivedAt: 0, overviewReceivedAt: 0,
  })
  let disposed = false
  let revision = -1
  let request = 0
  let draftVersion = 0
  let saveTask: Promise<boolean> | null = null
  const sessions: Record<'preview' | 'overview', {token: number; key: string; sequence: number}> = {
    preview: {token: 0, key: '', sequence: 0}, overview: {token: 0, key: '', sequence: 0},
  }
  let stopSamples: Stop | null = null
  const dirty = () => data.server !== null && data.draft !== null && JSON.stringify(data.server) !== JSON.stringify(data.draft)
  const state: ProcessingState = {
    get server() { return data.server }, get draft() { return data.draft }, get status() { return data.status },
    get dirty() { return dirty() }, get canSave() { return !disposed && data.draft !== null && validProcessing(data.draft) && !data.saving },
    get saving() { return data.saving }, get problem() { return data.problem }, get conflict() { return data.conflict },
    get previewSample() { return data.previewSample }, get overviewSample() { return data.overviewSample },
    get previewReceivedAt() { return data.previewReceivedAt }, get overviewReceivedAt() { return data.overviewReceivedAt },
  }
  const module: ProcessingModule = {
    state,
    start() {
      if (!stopSamples && port.onSample) stopSamples = port.onSample(receiveSample)
      return module.refresh()
    },
    async refresh() {
      if (disposed) return
      const id = ++request
      try {
        const response = await port.get()
        if (disposed || id !== request || response.revision < revision) return
        const wasDirty = dirty()
        const previous = data.server
        revision = response.revision
        data.server = clone(response.processing)
        if (!wasDirty || data.draft === null) data.draft = clone(response.processing)
        else if (JSON.stringify(previous) !== JSON.stringify(data.server)) data.conflict = true
        data.problem = response.problem ? presentProblem(response.problem) : null
        data.status = response.problem ? 'problem' : 'ready'
      } catch {
        if (!disposed && id === request) data.status = data.server ? 'stale' : 'problem'
      }
    },
    updateDraft(update) {
      if (disposed || data.draft === null) return
      const next = clone(data.draft)
      update(next)
      data.draft = next
      draftVersion++
      data.problem = null
    },
    save() {
      if (saveTask) return saveTask
      if (!state.canSave || data.server === null || data.draft === null) return Promise.resolve(false)
      data.saving = true
      const expected = clone(data.server)
      const proposed = clone(data.draft)
      const version = draftVersion
      const task = (async () => {
        try {
          const validation = await port.validate(proposed)
          if (disposed || version !== draftVersion) return false
          if (validation.problem) return reject(validation.problem)
          const result = await port.save(expected, clone(validation.processing))
          if (disposed) return false
          if (result.problem || !result.persisted || !result.applied) return reject(result.problem ?? {code: 'internal', message: 'Processing was not applied'})
          data.server = clone(result.processing)
          if (version === draftVersion) data.draft = clone(result.processing)
          revision = Math.max(revision, result.revision)
          data.problem = null
          data.conflict = false
          data.status = 'ready'
          return true
        } catch {
          if (!disposed) data.problem = presentProblem({code: 'internal', message: 'Processing save failed'})
          return false
        }
      })()
      saveTask = task
      void task.finally(() => { if (saveTask === task) saveTask = null; if (!disposed) data.saving = false })
      return task
    },
    discard() { if (data.server) { data.draft = clone(data.server); data.conflict = false; data.problem = null; draftVersion++ } },
    setStream: async (kind, channels, draft) => {
      if (disposed || !port.startPreview || !port.stopPreview || channels.length === 0 || draft && !validProcessing(draft)) return
      const session = sessions[kind]
      const key = JSON.stringify({channels, draft})
      if (session.key === key && session.token) return
      if (session.token && session.key !== key && draft && port.updatePreview && JSON.stringify(channels) === JSON.stringify(JSON.parse(session.key).channels)) {
        const response = await port.updatePreview(session.token, clone(draft))
        if (response.problem) data.problem = presentProblem(response.problem)
        else session.key = key
        return
      }
      const sequence = ++session.sequence
      const oldToken = session.token
      session.token = 0
      session.key = ''
      if (oldToken) await port.stopPreview(oldToken)
      const response = await port.startPreview(channels, draft ? clone(draft) : null)
      if (response.problem) { data.problem = presentProblem(response.problem); return }
      if (disposed || sequence !== session.sequence) { await port.stopPreview(response.token); return }
      session.token = response.token
      session.key = key
    },
    async clearStream(kind) {
      const session = sessions[kind]
      session.sequence++
      const token = session.token
      session.token = 0
      session.key = ''
      if (kind === 'preview') data.previewSample = null
      else data.overviewSample = null
      if (token && port.stopPreview) await port.stopPreview(token)
    },
    dispose() {
      disposed = true; request++
      stopSamples?.(); stopSamples = null
      void module.clearStream('preview')
      void module.clearStream('overview')
    },
  }
  function receiveSample(value: ProcessingSampleWire) {
    if (disposed || !value || !Array.isArray(value.channels)) return
    const kind = value.token === sessions.preview.token ? 'preview' : value.token === sessions.overview.token ? 'overview' : null
    if (!kind) return
    const previous = kind === 'preview' ? data.previewSample : data.overviewSample
    if (previous && (value.generation < previous.generation || value.generation === previous.generation && value.atNs <= previous.atNs)) return
    if (kind === 'preview') { data.previewSample = value; data.previewReceivedAt = Date.now() }
    else { data.overviewSample = value; data.overviewReceivedAt = Date.now() }
  }
  function reject(problem: ProblemWire): false {
    data.problem = presentProblem(problem)
    data.conflict = problem.code === 'conflict'
    return false
  }
  return module
}
