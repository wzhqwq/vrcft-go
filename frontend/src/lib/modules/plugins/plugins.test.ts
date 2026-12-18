import {describe, expect, it, vi} from 'vitest'

import {selectPlugins, selectOverviewPlugins} from './selectors.js'
import {createPluginsModule} from './index.js'
import type {PluginsPort, Stop} from '../../wails/ports.js'
import type {PluginListWire, PluginMutationWire, PluginWire, ProblemWire} from '../../wails/types.js'

class PluginsMock implements PluginsPort {
  readonly listeners = new Set<(value: unknown) => void>()
  readonly listPending: Array<Deferred<PluginListWire>> = []
  readonly mutationPending: Array<Deferred<PluginMutationWire>> = []
  readonly setEnabledCalls: Array<{pluginId: string; enabled: boolean}> = []
  listCalls = 0
  subscriptionCalls = 0
  stopCalls = 0

  list(): Promise<PluginListWire> {
    this.listCalls += 1
    return deferredInto(this.listPending)
  }

  setEnabled(pluginId: string, enabled: boolean): Promise<PluginMutationWire> {
    this.setEnabledCalls.push({pluginId, enabled})
    return deferredInto(this.mutationPending)
  }

  onChanged(listener: (value: unknown) => void): Stop {
    this.subscriptionCalls += 1
    this.listeners.add(listener)
    let stopped = false

    return () => {
      if (stopped) return
      stopped = true
      this.stopCalls += 1
      this.listeners.delete(listener)
    }
  }

  emit(value: unknown) {
    for (const listener of this.listeners) listener(value)
  }
}

interface Deferred<T> {
  resolve(value: T): void
  reject(reason: unknown): void
}

function deferredInto<T>(pending: Array<Deferred<T>>): Promise<T> {
  return new Promise((resolve, reject) => pending.push({resolve, reject}))
}

function plugin(id: string, overrides: Partial<PluginWire> = {}): PluginWire {
  return {
    id,
    name: id,
    description: `${id} description`,
    version: '1.0.0',
    capabilities: ['Eye'],
    enabled: true,
    active: true,
    state: 'running',
    configRevision: 1,
    frameRate: 60,
    consecutiveFailures: 0,
    restartCount: 0,
    installedAt: '2026-10-01T00:00:00Z',
    ...overrides,
  }
}

it('selects three overview plugins by status and effective time', () => {
  const items = [
    plugin('working', {state: 'running'}),
    plugin('fault-old', {state: 'crashed', installedAt: '2026-09-01T00:00:00Z'}),
    plugin('fault-new', {state: 'crashed', lastEnabledAt: '2026-10-02T00:00:00Z'}),
    plugin('recovery', {state: 'backoff'}),
  ]
  expect(selectOverviewPlugins(items).map((item) => item.id)).toEqual(['fault-new', 'fault-old', 'recovery'])
  expect(items[0]?.id).toBe('working')
  const ties = [plugin('beta', {name: 'Same'}), plugin('alpha', {name: 'Same'}), plugin('zulu', {name: 'Zulu'})]
  expect(selectOverviewPlugins(ties).map((item) => item.id)).toEqual(['alpha', 'beta', 'zulu'])
})

function listWire(revision: number, plugins: PluginWire[], problem?: ProblemWire): PluginListWire {
  return {
    revision,
    updatedAt: `2026-08-31T00:00:${String(revision).padStart(2, '0')}Z`,
    plugins,
    problem,
  }
}

function mutationWire(revision: number, pluginId: string, problem?: ProblemWire): PluginMutationWire {
  return {
    revision,
    updatedAt: `2026-08-31T00:01:${String(revision).padStart(2, '0')}Z`,
    pluginId,
    problem,
  }
}

async function startWith(mock: PluginsMock, wire: PluginListWire) {
  const module = createPluginsModule(mock)
  const started = module.start()
  mock.listPending[0]?.resolve(wire)
  await started
  return module
}

describe('plugin selection', () => {
  const fixtures = [
    plugin('healthy', {name: 'Zulu'}),
    plugin('backoff', {name: 'Alpha', state: 'backoff', consecutiveFailures: 1}),
    plugin('crashed', {name: 'Beta', state: 'crashed', lastError: 'process exited'}),
  ]

  it('sorts problem and recovery states first, then stably by name and ID', () => {
    const duplicateName = plugin('healthy-2', {name: 'Zulu'})
    const result = selectPlugins([...fixtures, duplicateName], {
      query: '', filter: 'all', page: 1, pageSize: 24,
    })

    expect(result.items.map((item) => item.id)).toEqual(['crashed', 'backoff', 'healthy', 'healthy-2'])
  })

  it('classifies every public terminal diagnostic state as failed without relying on lastError', () => {
    const states = [
      plugin('running', {name: 'A healthy', state: 'running', lastError: undefined}),
      plugin('backoff', {name: 'A recovery', state: 'backoff', lastError: undefined}),
      plugin('unresponsive', {name: 'Zulu failed', state: 'unresponsive', lastError: undefined}),
      plugin('incompatible', {name: 'Alpha failed', state: 'incompatible', lastError: undefined}),
      plugin('crashed', {name: 'Beta failed', state: 'crashed', lastError: undefined}),
    ]

    expect(selectPlugins(states, {query: '', filter: 'all', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['incompatible', 'crashed', 'unresponsive', 'backoff', 'running'])
    expect(selectPlugins(states, {query: '', filter: 'problem', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['incompatible', 'crashed', 'unresponsive', 'backoff'])
  })

  it('prioritizes enabled running plugins whose device reports unavailable', () => {
	const items = [
	  plugin('healthy', {deviceStatus: {state: 'ready'}}),
	  plugin('steamlink', {deviceStatus: {state: 'disconnected'}}),
	  plugin('pico-connect', {deviceStatus: {state: 'error', message: 'Start PICO Connect'}}),
	  plugin('disabled', {enabled: false, deviceStatus: {state: 'error', message: 'stale'}}),
	]
	expect(selectPlugins(items, {query: '', filter: 'problem', page: 1, pageSize: 24}).items.map((item) => item.id))
	  .toEqual(['pico-connect', 'steamlink'])
	expect(selectOverviewPlugins(items).map((item) => item.id).slice(0, 2))
	  .toEqual(['pico-connect', 'steamlink'])
  })

  it('searches names and IDs case-insensitively and applies every filter', () => {
    expect(selectPlugins(fixtures, {query: 'ALP', filter: 'all', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['backoff'])
    expect(selectPlugins(fixtures, {query: 'CRASH', filter: 'all', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['crashed'])
    expect(selectPlugins([...fixtures, plugin('off', {enabled: false})], {query: '', filter: 'disabled', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['off'])
    expect(selectPlugins([...fixtures, plugin('off', {enabled: false})], {query: '', filter: 'enabled', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['crashed', 'backoff', 'healthy'])
    expect(selectPlugins(fixtures, {query: '', filter: 'problem', page: 1, pageSize: 24}).items.map((x) => x.id))
      .toEqual(['crashed', 'backoff'])
  })

  it('uses stable 24-item pagination and clamps invalid pages', () => {
    const fixtures = Array.from({length: 50}, (_, index) => plugin(`plugin-${String(index).padStart(2, '0')}`))

    expect(selectPlugins(fixtures, {query: '', filter: 'all', page: 2, pageSize: 24})).toMatchObject({
      page: 2, pageCount: 3, total: 50,
    })
    expect(selectPlugins(fixtures, {query: '', filter: 'all', page: 2, pageSize: 24}).items).toHaveLength(24)
    expect(selectPlugins(fixtures, {query: '', filter: 'all', page: 99, pageSize: 24})).toMatchObject({page: 3})
    expect(selectPlugins([], {query: '', filter: 'all', page: -4, pageSize: 24})).toMatchObject({page: 1, pageCount: 1})
  })
})

describe('Plugins module', () => {
  it('releases a late device test subscription exactly once after disposal', async () => {
    const pending: Deferred<{token: number}>[] = []
    const stopPreview = vi.fn(async (token: number) => ({token}))
    const module = createPluginsModule(new PluginsMock(), {startPreview: () => deferredInto(pending), stopPreview})
    const starting = module.startInputTest!(['eye.left_gaze_x'])
    module.dispose()
    pending[0]!.resolve({token: 42})
    const release = await starting
    release()
    expect(stopPreview).toHaveBeenCalledOnce()
    expect(stopPreview).toHaveBeenCalledWith(42)
  })

	 it('updates problem counts when device status changes without a consumer', async () => {
	   const mock = new PluginsMock()
	   const module = await startWith(mock, listWire(1, [plugin('steamlink', {active: false, deviceStatus: {state: 'disconnected'}})]))
	   expect(module.state.summary.problem).toBe(1)
	   mock.emit({revision: 2})
	   mock.listPending[1]?.resolve(listWire(2, [plugin('steamlink', {active: false, deviceStatus: {state: 'ready'}})]))
	   await vi.waitFor(() => expect(module.state.summary.problem).toBe(0))
	   expect(module.state.snapshot?.plugins[0]?.deviceStatus?.state).toBe('ready')
	   module.dispose()
	 })
  it('treats events as invalidation hints and owns exactly one idempotent subscription', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(1, [plugin('initial')]))

    await module.start()
    mock.emit(listWire(99, [plugin('event-payload')]))

    expect(mock.subscriptionCalls).toBe(1)
    expect(mock.listCalls).toBe(2)
    mock.listPending[1]?.resolve(listWire(2, [plugin('queried')]))
    await vi.waitFor(() => expect(module.state.snapshot?.plugins[0]?.id).toBe('queried'))

    module.dispose()
    module.dispose()
    mock.emit({revision: 3})
    expect(mock.stopCalls).toBe(1)
    expect(mock.listCalls).toBe(2)
  })

  it('lets only the latest-issued list request affect state, including failures and invalid revisions', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(3, [plugin('initial')]))
    const old = module.refresh()
    const latest = module.refresh()

    mock.listPending[2]?.resolve(listWire(4, [plugin('latest')]))
    await latest
    mock.listPending[1]?.resolve(listWire(5, [plugin('late-old')]))
    await old
    expect(module.state.snapshot?.plugins[0]?.id).toBe('latest')

    const superseded = module.refresh()
    const current = module.refresh()
    mock.listPending[3]?.reject(new Error('superseded failure'))
    await superseded
    expect(module.state.status).toBe('ready')
    mock.listPending[4]?.resolve(listWire(Number.MAX_SAFE_INTEGER + 1, [plugin('unsafe')]))
    await current
    expect(module.state).toMatchObject({status: 'stale', revision: 4})
    expect(module.state.snapshot?.plugins[0]?.id).toBe('latest')
  })

  it('retains a valid list on refresh failure and reports initial failure without data', async () => {
    const firstMock = new PluginsMock()
    const initialFailure = createPluginsModule(firstMock)
    const starting = initialFailure.start()
    firstMock.listPending[0]?.reject(new Error('offline'))
    await starting
    expect(initialFailure.state).toMatchObject({status: 'problem', snapshot: null, revision: null})

    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(7, [plugin('kept')]))
    const refreshing = module.refresh()
    mock.listPending[1]?.reject(new Error('offline'))
    await refreshing
    expect(module.state).toMatchObject({status: 'stale', revision: 7})
    expect(module.state.snapshot?.plugins[0]?.id).toBe('kept')
  })

  it('owns a synchronous subscription failure as an idempotent no-data problem', async () => {
    const mock = new PluginsMock()
    vi.spyOn(mock, 'onChanged').mockImplementation(() => {
      mock.subscriptionCalls += 1
      throw new Error('subscription unavailable')
    })
    const module = createPluginsModule(mock)

    await expect(module.start()).resolves.toBeUndefined()
    await module.start()
    module.dispose()
    module.dispose()

    expect(mock.subscriptionCalls).toBe(1)
    expect(mock.listCalls).toBe(0)
    expect(mock.stopCalls).toBe(0)
    expect(module.state).toMatchObject({status: 'problem', snapshot: null, problem: {code: 'internal'}})
  })

  it('resets page one on query/filter changes and exposes a derived summary', async () => {
    const mock = new PluginsMock()
    const entries = [
      plugin('active'),
      plugin('inactive', {active: false}),
      plugin('off', {enabled: false, active: false}),
      plugin('bad', {active: false, state: 'crashed', lastError: 'boom'}),
    ]
    const module = await startWith(mock, listWire(1, entries))

    module.setPage(3)
    module.setQuery('active')
    expect(module.state.query.page).toBe(1)
    module.setPage(2)
    module.setFilter('problem')
    expect(module.state.query.page).toBe(1)
    expect(module.state.summary).toEqual({total: 4, enabled: 3, active: 1, problem: 1})
    module.setQuery('')
    expect(module.state.visiblePlugins.map((item) => item.id)).toEqual(['bad'])
  })

  it('isolates pending and failures per ID while allowing different IDs concurrently', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(1, [plugin('eye'), plugin('lip')]))
    const eye = module.setEnabled('eye', false)
    const lip = module.setEnabled('lip', false)

    expect([...module.state.pendingIds]).toEqual(['eye', 'lip'])
    mock.mutationPending[0]?.resolve(mutationWire(2, 'eye', {code: 'unavailable', message: 'eye busy'}))
    await eye
    expect(module.state.pendingIds.has('eye')).toBe(false)
    expect(module.state.pendingIds.has('lip')).toBe(true)
    expect(module.state.problems.get('eye')).toMatchObject({code: 'unavailable', detail: 'eye busy'})
    expect(module.state.snapshot?.plugins.map((item) => item.id)).toEqual(['eye', 'lip'])

    mock.mutationPending[1]?.reject(new Error('transport'))
    await lip
    expect(module.state.problems.get('lip')).toMatchObject({code: 'internal'})
  })

  it('coalesces same-ID commands until the first operation settles', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(1, [plugin('eye')]))

    const first = module.setEnabled('eye', false)
    const second = module.setEnabled('eye', true)
    expect(second).toBe(first)
    expect(mock.setEnabledCalls).toEqual([{pluginId: 'eye', enabled: false}])

    mock.mutationPending[0]?.resolve(mutationWire(2, 'eye', {code: 'conflict', message: 'busy'}))
    await first
  })

  it('accepts mutation revision and performs exactly one list refresh on success', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(1, [plugin('eye')]))
    const command = module.setEnabled('eye', false)

    mock.mutationPending[0]?.resolve(mutationWire(2, 'eye'))
    await vi.waitFor(() => expect(mock.listCalls).toBe(2))
    expect(module.state.revision).toBe(2)
    mock.listPending[1]?.resolve(listWire(3, [plugin('eye', {enabled: false, active: false})]))
    await command

    expect(mock.listCalls).toBe(2)
    expect(module.state.revision).toBe(3)
    expect(module.state.snapshot?.plugins[0]?.enabled).toBe(false)
    expect(module.state.pendingIds.has('eye')).toBe(false)
  })

  it('refreshes once for each different-ID success that resolves newer-first and older-later', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(1, [plugin('eye'), plugin('lip')]))
    const eye = module.setEnabled('eye', false)
    const lip = module.setEnabled('lip', false)

    mock.mutationPending[1]?.resolve(mutationWire(3, 'lip'))
    await vi.waitFor(() => expect(mock.listCalls).toBe(2))
    mock.listPending[1]?.resolve(listWire(3, [plugin('eye'), plugin('lip', {enabled: false})]))
    await lip

    mock.mutationPending[0]?.resolve(mutationWire(2, 'eye'))
    await vi.waitFor(() => expect(mock.listCalls).toBe(3))
    mock.listPending[2]?.resolve(listWire(4, [plugin('eye', {enabled: false}), plugin('lip', {enabled: false})]))
    await eye

    expect(mock.listCalls).toBe(3)
    expect(module.state.revision).toBe(4)
    expect([...module.state.pendingIds]).toEqual([])
    expect([...module.state.problems]).toEqual([])
  })

  it('refreshes once when a valid mutation response is older than an accepted list revision', async () => {
    const mock = new PluginsMock()
    const module = await startWith(mock, listWire(5, [plugin('eye')]))
    const command = module.setEnabled('eye', false)
    const newerList = module.refresh()

    mock.listPending[1]?.resolve(listWire(7, [plugin('eye')]))
    await newerList
    mock.mutationPending[0]?.resolve(mutationWire(6, 'eye'))
    await vi.waitFor(() => expect(mock.listCalls).toBe(3))
    expect(module.state.revision).toBe(7)
    mock.listPending[2]?.resolve(listWire(8, [plugin('eye', {enabled: false})]))
    await command

    expect(mock.listCalls).toBe(3)
    expect(module.state.revision).toBe(8)
    expect(module.state.problems.has('eye')).toBe(false)
    expect(module.state.pendingIds.has('eye')).toBe(false)
  })

  it.each([
    ['mismatched identity', mutationWire(4, 'other')],
    ['unsafe revision', mutationWire(Number.NaN, 'eye')],
  ])('rejects a %s mutation response without refreshing', async (_name, response) => {
      const mock = new PluginsMock()
      const module = await startWith(mock, listWire(3, [plugin('eye')]))
      const command = module.setEnabled('eye', false)
      mock.mutationPending[0]?.resolve(response)
      await command

      expect(mock.listCalls).toBe(1)
      expect(module.state.problems.get('eye')).toMatchObject({code: 'internal'})
      expect(module.state.revision).toBe(3)
    })

  it('does not expose mutable internal arrays, sets, or maps', async () => {
    const mock = new PluginsMock()
    const source = plugin('eye', {capabilities: ['Eye', 'Lip']})
    const module = await startWith(mock, listWire(1, [source]))

    source.name = 'mutated upstream'
    source.capabilities.push('Expression')
    const exposedPlugins = module.state.snapshot?.plugins as Array<PluginWire>
    expect(() => exposedPlugins.push(plugin('injected'))).toThrow()
    const pendingCopy = module.state.pendingIds as Set<string>
    pendingCopy.add('injected')
    const problemCopy = module.state.problems as Map<string, unknown>
    problemCopy.set('injected', {})

    expect(module.state.snapshot?.plugins[0]).toMatchObject({name: 'eye', capabilities: ['Eye', 'Lip']})
    expect(module.state.pendingIds.has('injected')).toBe(false)
    expect(module.state.problems.has('injected')).toBe(false)
  })

  it.each(['success', 'failure'] as const)('does not commit a late %s after disposal', async (outcome) => {
    const mock = new PluginsMock()
    const module = createPluginsModule(mock)
    const unhandled = vi.fn((event: PromiseRejectionEvent) => event.preventDefault())
    window.addEventListener('unhandledrejection', unhandled)
    try {
      const starting = module.start()
      const before = {
        status: module.state.status, snapshot: module.state.snapshot, revision: module.state.revision,
        updatedAt: module.state.updatedAt, problem: module.state.problem,
      }
      module.dispose()

      if (outcome === 'success') mock.listPending[0]?.resolve(listWire(1, [plugin('late')]))
      else mock.listPending[0]?.reject(new Error('late Plugins failure'))
      await starting
      await Promise.resolve()

      expect({
        status: module.state.status, snapshot: module.state.snapshot, revision: module.state.revision,
        updatedAt: module.state.updatedAt, problem: module.state.problem,
      }).toEqual(before)
      expect(mock.stopCalls).toBe(1)
      expect(unhandled).not.toHaveBeenCalled()
    } finally {
      window.removeEventListener('unhandledrejection', unhandled)
    }
  })
})
