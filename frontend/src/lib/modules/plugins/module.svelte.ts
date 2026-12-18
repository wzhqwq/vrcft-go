import {presentProblem, type ProblemView} from '../../presentation/problem.js'
import type {PluginsPort, ProcessingPort, Stop} from '../../wails/ports.js'
import type {PluginListWire, PluginWire} from '../../wails/types.js'

import {acceptRevision} from '../shared/revision.js'
import {selectPlugins, summarizePlugins} from './selectors.js'
import type {
  PluginFilter,
  PluginsModule,
  PluginsModuleState,
  PluginsView,
  PluginView,
} from './types.js'

interface MutablePluginsState {
  status: PluginsModuleState['status']
  snapshot: PluginsView | null
  revision: number | null
  updatedAt: string | null
  problem: ProblemView | null
  queryText: string
  filter: PluginFilter
  page: number
  pendingIds: string[]
  commandProblems: Array<readonly [string, ProblemView]>
}

export function createPluginsModule(port: PluginsPort, processing?: Pick<ProcessingPort, 'startPreview' | 'stopPreview'>): PluginsModule {
  const tests = new Set<Stop>()
  const data = $state<MutablePluginsState>({
    status: 'loading',
    snapshot: null,
    revision: null,
    updatedAt: null,
    problem: null,
    queryText: '',
    filter: 'all',
    page: 1,
    pendingIds: [],
    commandProblems: [],
  })
  let started = false
  let disposed = false
  let startPromise: Promise<void> | null = null
  let stop: Stop | null = null
  let nextRequest = 0
  const operations = new Map<string, Promise<void>>()

  const selection = () => selectPlugins(data.snapshot?.plugins ?? [], {
    query: data.queryText,
    filter: data.filter,
    page: data.page,
    pageSize: 24,
  })
  const pendingCopy = () => new Set(data.pendingIds)
  const problemsCopy = () => new Map(data.commandProblems)

  const state: PluginsModuleState = {
    get status() { return data.status },
    get snapshot() { return data.snapshot },
    get revision() { return data.revision },
    get updatedAt() { return data.updatedAt },
    get problem() { return data.problem },
    get query() {
      return Object.freeze({query: data.queryText, filter: data.filter, page: selection().page, pageSize: 24 as const})
    },
    get visiblePlugins() { return selection().items },
    get pageCount() { return selection().pageCount },
    get filteredTotal() { return selection().total },
    get summary() { return summarizePlugins(data.snapshot?.plugins ?? []) },
    get pendingIds() { return pendingCopy() },
    get problems() { return problemsCopy() },
    get commands() {
      return Object.freeze({pending: pendingCopy(), problems: problemsCopy()})
    },
  }

  const refresh = async () => {
    if (disposed) return
    const request = ++nextRequest

    try {
      const wire = await port.list()
      if (disposed || request !== nextRequest) return
      if (!acceptRevision(data.revision ?? -1, wire.revision)) {
        markRefreshProblem()
        return
      }

      data.snapshot = mapPluginsWire(wire)
      data.revision = wire.revision
      data.updatedAt = wire.updatedAt
      data.problem = wire.problem == null ? null : freezeProblem(presentProblem(wire.problem))
      data.status = data.problem === null ? 'ready' : 'problem'
      data.page = selection().page
    } catch {
      if (disposed || request !== nextRequest) return
      markRefreshProblem()
    }
  }

  const mutate = (pluginId: string, enabled: boolean, token?: string, restricted = false): Promise<void> => {
    const current = operations.get(pluginId)
    if (current !== undefined) return current

    data.pendingIds = [...data.pendingIds, pluginId]
    data.commandProblems = data.commandProblems.filter(([id]) => id !== pluginId)
    const operation = performMutation(pluginId, enabled, token, restricted)
    operations.set(pluginId, operation)
    return operation
  }

  const module: PluginsModule = {
    state,
    start() {
      if (disposed) return Promise.resolve()
      if (started) return startPromise ?? Promise.resolve()
      started = true
      try {
        stop = port.onChanged(() => { void refresh() })
      } catch {
        markRefreshProblem()
        startPromise = Promise.resolve()
        return startPromise
      }
      startPromise = refresh()
      return startPromise
    },
    refresh,
    dispose() {
      if (disposed) return
      disposed = true
      for (const stopTest of tests) stopTest()
      const currentStop = stop
      stop = null
      currentStop?.()
    },
    setQuery(query) {
      data.queryText = query
      data.page = 1
    },
    setFilter(filter) {
      data.filter = filter
      data.page = 1
    },
    setPage(page) {
      data.page = selectPlugins(data.snapshot?.plugins ?? [], {
        query: data.queryText, filter: data.filter, page, pageSize: 24,
      }).page
    },
    checkDevice: port.checkDevice ? id => port.checkDevice!(id) : undefined,
    checkIntegrity: port.checkIntegrity ? async (id, token) => {
      if (disposed || operations.has(id)) return 'stale'
      const result = await port.checkIntegrity!(id, token)
      await refresh()
      return result
    } : undefined,
    async startInputTest(channels) {
      if (disposed || !processing?.startPreview || !processing.stopPreview) throw new Error('Input preview unavailable')
      const result = await processing.startPreview(channels, null)
      if (result.problem || !result.token) throw new Error('Input preview failed')
      const stopTest = () => {
        if (tests.delete(stopTest)) void processing.stopPreview!(result.token).catch(() => {})
      }
      tests.add(stopTest)
      if (disposed) stopTest()
      return stopTest
    },
    getConfig: port.getConfig ? id => port.getConfig!(id) : undefined,
    updateConfig: port.updateConfig ? async (id, revision, data) => {
      const response = await port.updateConfig!(id, revision, data)
      await refresh()
      return response
    } : undefined,
    listRepository: port.listRepository ? index => port.listRepository!(index) : undefined,
    previewRelease: port.previewRelease ? token => port.previewRelease!(token) : undefined,
    discardPackage: port.discardPackage ? token => port.discardPackage!(token) : undefined,
    previewPackage: port.previewPackage ? () => port.previewPackage!() : undefined,
    async updatePackage(token, mode) {
      if (!port.updatePackage || disposed) return 'unchanged'
      const result = await port.updatePackage(token, mode)
      await refresh()
      return result
    },
    async installPackage(token, reuse) {
      if (!port.installPackage || disposed) return false
      const installed = await port.installPackage(token, reuse)
      if (installed) {
        data.queryText = ''
        data.filter = 'all'
        data.page = 1
      }
      await refresh()
      return installed
    },
    async uninstallPackage(id, token) {
      if (!port.uninstallPackage || disposed || operations.has(id)) return false
      const removed = await port.uninstallPackage(id, token)
      await refresh()
      return removed
    },
    setEnabled: (id, enabled) => mutate(id, enabled),
    setNativeAccess: (id, token, allow) => mutate(id, allow, token),
    setRestrictedAccess: (id, token) => mutate(id, true, token, true),
  }

  return module

  async function performMutation(pluginId: string, enabled: boolean, token: string | undefined, restricted: boolean): Promise<void> {
    try {
      const command = token === undefined ? port.setEnabled(pluginId, enabled)
        : restricted ? port.setRestrictedAccess?.(pluginId, token)
        : port.setNativeAccess?.(pluginId, token, enabled)
      if (!command) throw new Error('Plugin command unavailable')
      const result = await command
      if (disposed) return

      if (result.pluginId !== pluginId || !isSafeRevision(result.revision)) {
        setCommandProblem(pluginId, internalProblem())
        return
      }
      if (result.problem != null) {
        if (token !== undefined) await refresh()
        setCommandProblem(pluginId, freezeProblem(presentProblem(result.problem)))
        return
      }

      if (acceptRevision(data.revision ?? -1, result.revision)) {
        data.revision = result.revision
        data.updatedAt = result.updatedAt
      }
      await refresh()
    } catch {
      if (!disposed) setCommandProblem(pluginId, internalProblem())
    } finally {
      operations.delete(pluginId)
      if (!disposed) data.pendingIds = data.pendingIds.filter((id) => id !== pluginId)
    }
  }

  function markRefreshProblem() {
    data.problem = internalProblem()
    data.status = data.snapshot === null ? 'problem' : 'stale'
  }

  function setCommandProblem(pluginId: string, problem: ProblemView) {
    data.commandProblems = [...data.commandProblems.filter(([id]) => id !== pluginId), [pluginId, problem]]
  }
}

function mapPluginsWire(wire: PluginListWire): PluginsView {
  const plugins = Object.freeze(wire.plugins.map(mapPluginWire))
  return Object.freeze({plugins, safeMode: wire.safeMode})
}

function mapPluginWire(plugin: PluginWire): PluginView {
  return Object.freeze({...plugin, capabilities: Object.freeze([...plugin.capabilities]),
	deviceStatus: plugin.deviceStatus ? Object.freeze({...plugin.deviceStatus}) : undefined,
	troubleshooting: plugin.troubleshooting ? Object.freeze({
	  'en-US': Object.freeze([...plugin.troubleshooting['en-US']]),
	  'zh-CN': Object.freeze([...plugin.troubleshooting['zh-CN']]),
	}) : undefined})
}

function internalProblem(): ProblemView {
  return freezeProblem(presentProblem({code: 'internal', message: ''}))
}

function freezeProblem(problem: ProblemView): ProblemView {
  return Object.freeze(problem)
}

function isSafeRevision(revision: number): boolean {
  return Number.isSafeInteger(revision) && revision >= 0
}
