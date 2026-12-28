import {fireEvent, render, screen, waitFor, within} from '@testing-library/svelte'
import {tick} from 'svelte'
import {describe, expect, it, vi} from 'vitest'
import OverviewPage from './OverviewPage.svelte'
import {createPluginsFixture, createRuntimeFixture} from './page-test-fixtures.svelte.js'
import type {PluginsModuleState, PluginView} from '../lib/modules/plugins/types.js'
import type {RuntimeModuleState, RuntimeView} from '../lib/modules/runtime/types.js'

function plugin(id: string, overrides: Partial<PluginView> = {}): PluginView {
  return {id, name: id, description: '', version: '1', capabilities: ['eye', 'expression', 'lip'], enabled: true, active: true, state: 'running', configRevision: 1, frameRate: 60, consecutiveFailures: 0, restartCount: 0, installedAt: '2026-10-01T00:00:00Z', ...overrides}
}
function runtimeView(overrides: Partial<RuntimeView> = {}): RuntimeView {
  return {phase: 'running', platformSupported: true, avatar: {id: 'avtr_demo', name: 'Demo Avatar'}, plan: {generation: 8, status: 'ready', source: 'avatar_config', configPath: 'C:/Avatar/demo.json', configId: 'avtr_demo', generationExhausted: false, parameters: [{name: 'v2/EyeLeftX', driven: true}, {name: 'v2/MouthSmileRight', driven: false}]}, osc: {state: 'discovered', target: {host: '127.0.0.1', port: 9000}}, pluginFailures: [], ...overrides}
}
function runtimeState(overrides: Partial<RuntimeModuleState> = {}): RuntimeModuleState {
  return {status: 'ready', snapshot: runtimeView(), revision: 8, updatedAt: '2026-10-02T00:00:00Z', problem: null, ...overrides}
}
function pluginsState(items: PluginView[] = [plugin('eye')]): PluginsModuleState {
  return {status: 'ready', snapshot: {plugins: items}, revision: 3, updatedAt: '2026-10-02T00:00:00Z', problem: null, query: {query: '', filter: 'all', page: 1, pageSize: 24}, visiblePlugins: items, pageCount: 1, filteredTotal: items.length, summary: {total: items.length, enabled: items.length, active: items.length, problem: 0}, pendingIds: new Set(), problems: new Map(), commands: {pending: new Set(), problems: new Map()}}
}
function mount(initial = runtimeState(), items = [plugin('eye')]) {
  const runtime = createRuntimeFixture(initial)
  const setEnabled = vi.fn(async (_id: string, _enabled: boolean) => {})
  const plugins = createPluginsFixture(pluginsState(items), {setQuery: () => {}, setFilter: () => {}, setPage: () => {}, setEnabled})
  const onNavigate = vi.fn()
  render(OverviewPage, {props: {runtime: runtime.module, plugins: plugins.module, onNavigate}})
  return {runtime, plugins, setEnabled, onNavigate}
}
describe('OverviewPage', () => {
  it('offers setup once, checks PICO on demand and waits for explicit permission', async () => {
    localStorage.removeItem('vrcft-go.setup.seen')
    const pico = plugin('pico-connect', {pluginSource:'builtin', enabled:false, active:false, configRevision:0, nativeToken:'grant'})
    const {plugins} = mount(runtimeState(), [])
    const allow = vi.fn(async () => {})
    plugins.module.setNativeAccess = allow
    const probe = vi.fn(async () => ({port:29765, process:'stopped', protocol:'change'}))
    plugins.module.checkDevice = probe
    plugins.setState(pluginsState([pico]))
    const dialog = within(await screen.findByRole('dialog'))
    expect(probe).not.toHaveBeenCalled()
    await fireEvent.click(dialog.getByRole('button', {name:'PICO Connect'}))
    await dialog.findByText(/faceTrackingTransferProtocol/)
    expect(probe).toHaveBeenCalledWith('pico-connect')
    expect(allow).not.toHaveBeenCalled()
    await fireEvent.click(dialog.getByRole('button', {name:'允许原生运行并启用'}))
    expect(allow).toHaveBeenCalledWith('pico-connect', 'grant', true)
    await fireEvent.keyDown(screen.getByRole('dialog'), {key:'Escape'})
    plugins.setState(pluginsState([pico]))
    await tick()
    expect(screen.queryByRole('dialog')).toBeNull()
    localStorage.removeItem('vrcft-go.setup.seen')
  })
  it('reviews the actual host relay port before granting restricted access in setup', async () => {
    localStorage.removeItem('vrcft-go.setup.seen')
    const steam = plugin('steamlink', {pluginSource:'builtin', enabled:false, active:false, configRevision:0,
      nativeToken:'review-port', supportsRestricted:true, loopbackUDP:9123})
    const {plugins} = mount(runtimeState(), [])
    plugins.module.checkDevice = vi.fn(async () => ({port:9123, process:'', protocol:''}))
    plugins.module.setRestrictedAccess = vi.fn(async () => {})
    plugins.module.setNativeAccess = vi.fn(async () => {})
    plugins.setState(pluginsState([steam]))
    const dialog = within(await screen.findByRole('dialog'))
    await fireEvent.click(dialog.getByRole('button', {name:'Steam Link'}))
    expect(await dialog.findByText(/127\.0\.0\.1:9123/)).toBeVisible()
    expect(plugins.module.setRestrictedAccess).not.toHaveBeenCalled()
    await fireEvent.click(dialog.getByRole('button', {name:'允许受限运行并启用'}))
    expect(plugins.module.setRestrictedAccess).toHaveBeenCalledWith('steamlink','review-port')
    expect(plugins.module.setNativeAccess).not.toHaveBeenCalled()
    localStorage.removeItem('vrcft-go.setup.seen')
  })
  it('tests only fresh frames from the chosen device and releases input when closed', async () => {
    const steam = plugin('steamlink', {pluginSource:'builtin', nativeAuthorized:true, nativeToken:'steam'})
    const {plugins} = mount(runtimeState({snapshot:runtimeView({avatar:{id:'',name:''}})}), [steam])
    const stop = vi.fn()
    plugins.module.checkDevice = vi.fn(async () => ({port:9111, process:'', protocol:''}))
    plugins.module.startInputTest = vi.fn(async () => stop)
    plugins.setState(pluginsState([steam]))
    await fireEvent.click(screen.getByRole('button', {name:'设备设置'}))
    const dialog = within(await screen.findByRole('dialog'))
    await fireEvent.click(dialog.getByRole('button', {name:'Steam Link'}))
    await dialog.findByText(/9111/)
    await fireEvent.click(dialog.getByRole('button', {name:'测试输入'}))
    await dialog.findByText('等待新帧')
    plugins.setState(pluginsState([steam,plugin('other',{lastFrameAt:new Date().toISOString()})]))
    expect(dialog.getByText('等待新帧')).toBeVisible()
    plugins.setState(pluginsState([{...steam,lastFrameAt:new Date().toISOString()}]))
    await dialog.findByText('已收到输入')
    await fireEvent.keyDown(screen.getByRole('dialog'), {key:'Escape'})
    await waitFor(() => expect(stop).toHaveBeenCalledOnce())
  })
  it('shows ready drive counts and parameter flags', async () => {
    mount()
    expect(screen.getByText('当前驱动 1 / 可驱动 2')).toBeVisible()
    const trigger = screen.getByRole('button', {name: '查看参数列表'})
    trigger.focus()
    await fireEvent.click(trigger)
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText('v2/EyeLeftX')).toBeVisible()
    expect(within(dialog).getByText('当前驱动')).toBeVisible()
    expect(within(dialog).getByText('暂无有效输入')).toBeVisible()
    await fireEvent.keyDown(dialog, {key: 'Escape'})
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await waitFor(() => expect(trigger).toHaveFocus())
  })
  it('replaces avatar content for empty pending and failed plans', async () => {
    const {runtime, onNavigate} = mount(runtimeState({snapshot: runtimeView({plan: {...runtimeView().plan!, parameters: []}})}))
    expect(screen.getByText(/没有请求软件支持的驱动参数/)).toBeVisible()
    runtime.setState(runtimeState({snapshot: runtimeView({avatar: {id: '', name: ''}, plan: undefined})}))
    await tick()
    expect(screen.getByText(/等待 Avatar/)).toBeVisible()
    runtime.setState(runtimeState({snapshot: runtimeView({plan: {...runtimeView().plan!, status: 'pending', parameters: []}})}))
    await tick()
    expect(screen.getByText(/正在准备计划/)).toBeVisible()
    runtime.setState(runtimeState({snapshot: runtimeView({plan: {...runtimeView().plan!, status: 'failed', configPath: '', parameters: []}, planError: 'configuration not found'})}))
    await tick()
    expect(screen.getByText(/未找到当前 Avatar 的配置/)).toBeVisible()
    await fireEvent.click(screen.getAllByRole('button', {name: '前往设置'})[0]!)
    expect(onNavigate).toHaveBeenCalledWith('settings')
  })
  it('shows three capable plugins with quick switches', async () => {
    const items = [plugin('working'), plugin('fault', {state: 'crashed'}), plugin('recovery', {state: 'backoff'}), plugin('other', {state: 'disabled'})]
    const {setEnabled, onNavigate} = mount(runtimeState(), items)
    const rows = screen.getAllByTestId('overview-plugin-row')
    expect(rows.map((row) => row.getAttribute('data-plugin-id'))).toEqual(['fault', 'recovery', 'working'])
    expect(within(rows[2]!).getByLabelText('Eye 输出能力')).toBeVisible()
    expect(within(rows[2]!).getByLabelText('Expression 输出能力')).toBeVisible()
    expect(within(rows[2]!).getByLabelText('Lip 输出能力')).toBeVisible()
    await fireEvent.click(within(rows[2]!).getByRole('button', {name: '停用 working'}))
    expect(setEnabled).toHaveBeenCalledWith('working', false)
    await fireEvent.click(screen.getByRole('button', {name: '查看全部插件'}))
    expect(onNavigate).toHaveBeenCalledWith('plugins')
  })
  it('keeps drive count during OSC failure', () => {
    mount(runtimeState({snapshot: runtimeView({osc: {state: 'error', error: 'OSC offline'}})}))
    expect(screen.getByText('当前驱动 1 / 可驱动 2')).toBeVisible()
    expect(screen.getByText('OSC offline')).toBeVisible()
  })
  it('marks retained drive data as stale', () => {
    mount(runtimeState({status: 'stale'}))
    expect(screen.getByText('最近记录 1 / 可驱动 2')).toBeVisible()
    expect(screen.queryByText('当前驱动 1 / 可驱动 2')).not.toBeInTheDocument()
  })
  it('updates an open parameter dialog and OSC panel when runtime becomes stale', async () => {
    const {runtime} = mount()
    await fireEvent.click(screen.getByRole('button', {name: '查看参数列表'}))
    runtime.setState(runtimeState({status: 'stale'}))
    await tick()
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText('数据可能已过期')).toBeVisible()
    expect(within(dialog).queryByText('当前驱动')).not.toBeInTheDocument()
    expect(within(dialog).getByText('上次记录有输入')).toBeVisible()
    expect(screen.getByRole('region', {name: 'OSC 输出'})).toHaveTextContent('上次记录：已连接')
  })
  it('keeps processing and plugin control failures visible in their panels', () => {
    mount(runtimeState({snapshot: runtimeView({runtimeError: 'processing failed', pluginFailures: [{pluginId: 'eye', operation: 'start', message: 'device unavailable'}]})}))
    expect(screen.getByRole('region', {name: '角色驱动状态'})).toHaveTextContent('processing failed')
    expect(screen.getByRole('region', {name: '插件输入'})).toHaveTextContent('device unavailable')
    expect(screen.getByRole('button', {name: '前往诊断'})).toBeVisible()
  })
  it('shows faulted plugin runtime errors and a mouth-related Lip icon', () => {
    mount(runtimeState(), [plugin('lip', {state: 'crashed', active: false, lastError: 'sensor unplugged'})])
    const row = screen.getByTestId('overview-plugin-row')
    expect(row).toHaveTextContent('sensor unplugged')
    expect(within(row).getByLabelText('Eye 输出能力').querySelector('.lucide-eye')).not.toBeNull()
    expect(within(row).getByLabelText('Expression 输出能力').querySelector('.lucide-scan-face')).not.toBeNull()
    expect(within(row).getByLabelText('Lip 输出能力').querySelector('.lucide-smile')).not.toBeNull()
  })

  it('shows unavailable device status for Pico and Steam Link without a consumer', () => {
	mount(runtimeState(), [
	  plugin('pico-connect', {active: false, deviceStatus: {state: 'error', message: 'Start PICO Connect'}}),
	  plugin('steamlink', {active: false, deviceStatus: {state: 'disconnected'}}),
	])
	const rows = screen.getAllByTestId('overview-plugin-row')
	expect(within(rows[0]!).getByText('Start PICO Connect')).toBeVisible()
	expect(within(rows[1]!).getByText('尚未收到追踪数据')).toBeVisible()
  })

  it('opens the plugin guide from the overview warning', async () => {
	mount(runtimeState(), [plugin('pico-connect', {active: false, deviceStatus: {state: 'error', message: 'Start PICO Connect'},
	  troubleshooting: {'en-US': ['Start PICO Connect'], 'zh-CN': ['启动 Pico 互联']}})])
	const row = screen.getByTestId('overview-plugin-row')
	await fireEvent.click(within(row).getByRole('button', {name: '故障排除：pico-connect'}))
	expect(screen.getByRole('dialog')).toHaveTextContent('启动 Pico 互联')
  })

  it('returns focus to the overview row when the device recovers during help', async () => {
    const guide = {'en-US': ['Start PICO Connect'], 'zh-CN': ['启动 Pico 互联']}
    const {plugins} = mount(runtimeState(), [plugin('pico-connect', {deviceStatus: {state: 'error'}, troubleshooting: guide})])
    const row = screen.getByTestId('overview-plugin-row')
    await fireEvent.click(within(row).getByRole('button', {name: '故障排除：pico-connect'}))
    expect(screen.getByRole('dialog')).toBeVisible()
    plugins.setState(pluginsState([plugin('pico-connect', {deviceStatus: {state: 'connected'}, troubleshooting: guide})]))
    await tick()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await waitFor(() => expect(row).toHaveFocus())
  })
})
