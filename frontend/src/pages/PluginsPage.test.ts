import {fireEvent, render, screen} from '@testing-library/svelte'
import {tick} from 'svelte'
import {describe, expect, it, vi} from 'vitest'

import PluginsPage from './PluginsPage.svelte'
import {createPluginsFixture} from './page-test-fixtures.svelte.js'
import type {PluginFilter, PluginsModuleState, PluginView} from '../lib/modules/plugins/types.js'
import type {ProblemView} from '../lib/presentation/problem.js'

const unavailableProblem: ProblemView = {
  code: 'unavailable', title: '当前功能暂不可用', detail: 'Eye Tracker 正在重启。', tone: 'warning', persistent: true,
}

function plugin(id: string, overrides: Partial<PluginView> = {}): PluginView {
  return {
    id, name: id === 'eye' ? 'Eye Tracker' : `Plugin ${id}`, description: `${id} description`, version: '1.0.0',
    capabilities: ['Eye', 'Expression'], enabled: true, active: true, state: 'running', configRevision: 1,
    frameRate: 60, consecutiveFailures: 0, restartCount: 0, installedAt: '2026-10-01T00:00:00Z', ...overrides,
  }
}

function state(overrides: Partial<PluginsModuleState> = {}): PluginsModuleState {
  const items = Array.from({length: 25}, (_, index) => plugin(`plugin-${index + 1}`))
  return {
    status: 'ready', snapshot: {plugins: items}, revision: 1, updatedAt: '2026-09-01T10:00:00Z', problem: null,
    query: {query: '', filter: 'all', page: 1, pageSize: 24}, visiblePlugins: items.slice(0, 24), pageCount: 2,
    filteredTotal: 25, summary: {total: 25, enabled: 25, active: 25, problem: 0}, pendingIds: new Set(), problems: new Map(),
    commands: {pending: new Set(), problems: new Map()}, ...overrides,
  }
}

function fixture(initial = state()) {
  const commands = {
    previewPackage: vi.fn(async () => ({token:'selection', name:'Camera', id:'camera', version:'1.2', digest:'123'})),
    installPackage: vi.fn(async () => true),
    updatePackage: vi.fn(async () => 'updated'),
    uninstallPackage: vi.fn(async () => true),
    setNativeAccess: vi.fn(async () => {}),
    setRestrictedAccess: vi.fn(async () => {}),
    setQuery: vi.fn<(query: string) => void>(),
    setFilter: vi.fn<(filter: PluginFilter) => void>(),
    setPage: vi.fn<(page: number) => void>(),
    setEnabled: vi.fn<(pluginId: string, enabled: boolean) => Promise<void>>(async () => {}),
  }
  return {...createPluginsFixture(initial, commands), commands}
}

describe('PluginsPage', () => {
  it('keeps tracking visible while hiding revocation behind the card disclosure', async () => {
    const item = plugin('eye', {nativeToken: 'reviewed', nativeAuthorized: true, pluginSource: 'builtin'})
    const {module, commands} = fixture(state({visiblePlugins: [item]}))
    render(PluginsPage, {props: {plugins: module}})
    expect(screen.getByText('60.0 FPS')).toBeVisible()
    expect(screen.getByText('眼动').querySelector('.lucide-eye')).not.toBeNull()
    expect(screen.getByText('表情').querySelector('.lucide-scan-face')).not.toBeNull()
    expect(screen.queryByRole('button', {name: '撤销授权并停用'})).toBeNull()
    const manage = screen.getByRole('button', {name: '详情与管理'})
    expect(manage).toHaveAttribute('aria-expanded', 'false')
    await fireEvent.click(manage)
    expect(manage).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByText('已授权原生运行')).toBeVisible()
    expect(commands.setNativeAccess).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button', {name: '撤销授权并停用'}))
    expect(commands.setNativeAccess).toHaveBeenCalledWith('eye', 'reviewed', false)
  })

  it('shows a crash pause and checks the displayed installation without granting access', async () => {
    const item = plugin('driver',{crashPaused:true, nativeToken:'instance', pluginSource:'local',state:'crashed',consecutiveFailures:5})
    const {module,commands} = fixture(state({visiblePlugins:[item]}))
    module.checkIntegrity = vi.fn(async () => 'verified')
    render(PluginsPage,{props:{plugins:module}})
    expect(screen.getByText(/已暂停自动重启/)).toBeVisible()
    expect(screen.queryByRole('button',{name:'检查文件完整性'})).toBeNull()
    await fireEvent.click(screen.getByRole('button',{name:'详情与管理'}))
    await fireEvent.click(screen.getByRole('button',{name:'检查文件完整性'}))
    expect(module.checkIntegrity).toHaveBeenCalledWith('driver','instance')
    await screen.findByText(/文件与安装记录一致/)
    expect(commands.setNativeAccess).not.toHaveBeenCalled()
    expect(commands.setEnabled).not.toHaveBeenCalled()
    expect(screen.getByRole('button',{name:'查看运行权限'})).toBeVisible()
  })
  it('keeps recovery actions available without offering launches in safe mode', async () => {
    const items = [
      plugin('stuck',{cleanupPending:true,nativeUnavailable:true,enabled:false,nativeToken:'retry',pluginSource:'local'}),
      plugin('active',{nativeAuthorized:true,nativeToken:'active',enabled:true}),
      plugin('paused',{nativeToken:'paused',enabled:false}),
    ]
    const {module,commands} = fixture(state({snapshot:{safeMode:true,plugins:items},visiblePlugins:items}))
    render(PluginsPage,{props:{plugins:module}})
    expect(screen.getByText(/安全启动/)).toBeVisible()
    expect(screen.queryByRole('button',{name:'查看运行权限'})).toBeNull()
    expect(screen.queryByRole('button',{name:'从 ZIP 安装'})).toBeNull()
    await fireEvent.click(screen.getByRole('button',{name:'停用 Plugin active'}))
    expect(commands.setEnabled).toHaveBeenCalledWith('active',false)
    await fireEvent.click(screen.getByRole('button',{name:'重试清理'}))
    expect(commands.uninstallPackage).toHaveBeenCalledWith('stuck','retry')
  })
  it('downloads only on request and discards an unconfirmed repository review', async () => {
    const {module,commands} = fixture(state({visiblePlugins:[]}))
    const repository = 'https://example.org/index.json'
    module.listRepository = vi.fn(async () => ({items:[{id:'eye',name:'Eye',version:'1',token:'release'}]}))
    module.previewRelease = vi.fn(async () => ({repository,token:'review',id:'eye',name:'Eye',version:'1'}))
    module.discardPackage = vi.fn(async () => {})
    render(PluginsPage, {props:{plugins:module}})
    await fireEvent.click(screen.getByRole('button',{name:'插件仓库'}))
    expect(module.listRepository).not.toHaveBeenCalled()
    await fireEvent.input(screen.getByLabelText('仓库索引地址'),{target:{value:repository}})
    await fireEvent.click(screen.getByRole('button',{name:'读取目录'}))
    expect(module.listRepository).toHaveBeenCalledWith(repository)
    expect(module.previewRelease).not.toHaveBeenCalled()
    await fireEvent.click(await screen.findByRole('button',{name:'下载并检查'}))
    expect(module.previewRelease).toHaveBeenCalledWith('release')
    await screen.findByText(repository)
    expect(commands.installPackage).not.toHaveBeenCalled()
    await fireEvent.keyDown(screen.getByRole('dialog'),{key:'Escape'})
    await tick()
    expect(module.discardPackage).toHaveBeenCalledWith('review')
  })
  it('protects the reviewed relay port from edits and default resets', async () => {
    const item = plugin('steamlink', {hasConfigForm:true, configurablePort:true, restrictedAuthorized:true, loopbackUDP:9123})
    const {module} = fixture(state({snapshot:{plugins:[item]}, visiblePlugins:[item]}))
    module.getConfig = vi.fn(async () => ({
      pluginId:item.id, revision:9, updatedAt:'', configRevision:3, data:'{"listenPort":9123}',
      form:{fields:[{key:'listenPort',type:'integer',min:1,max:65535,default:'9015','en-US':'Port','zh-CN':'监听端口'}]},
    }))
    module.updateConfig = vi.fn()
    render(PluginsPage, {props:{plugins:module}})
    await fireEvent.click(screen.getByRole('button',{name:'插件设置'}))
    const port = await screen.findByLabelText('监听端口')
    expect(port).toHaveAttribute('readonly')
    await fireEvent.click(screen.getByRole('button',{name:'恢复默认值'}))
    expect(port).toHaveValue(9123)
    expect(screen.getByRole('button',{name:'保存配置'})).toBeDisabled()
  })
  it('edits typed settings with bounds and the loaded revision, retaining drafts on conflict', async () => {
    const item = plugin('steamlink', {hasConfigForm:true})
    const {module} = fixture(state({visiblePlugins:[item]}))
    module.getConfig = vi.fn(async () => ({
      pluginId:item.id, revision:9, updatedAt:'', configRevision:3, data:'{"port":9016}',
      form:{fields:[
        {key:'port',type:'integer',min:1,max:65535,default:'9015','en-US':'Port','zh-CN':'监听端口'},
        {key:'share',type:'boolean',default:'false','en-US':'Share','zh-CN':'共享'},
        {key:'mode',type:'choice',default:'a',options:['a','b'],'en-US':'Mode','zh-CN':'模式'},
      ]},
    }))
    module.updateConfig = vi.fn(async () => ({pluginId:item.id, revision:10, updatedAt:'', problem:{code:'conflict',message:''}}))
    render(PluginsPage, {props:{plugins:module}})
    expect(module.getConfig).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button',{name:'插件设置'}))
    const port = await screen.findByRole('spinbutton',{name:'监听端口'})
    expect(port).toHaveValue(9016)
    await fireEvent.click(screen.getByRole('button',{name:'恢复默认值'}))
    expect(port).toHaveValue(9015)
    await fireEvent.input(port,{target:{value:'65536'}})
    const save = screen.getByRole('button',{name:'保存配置'})
    expect(save).toBeDisabled()
    await fireEvent.input(port,{target:{value:'9020'}})
    await fireEvent.click(screen.getByRole('checkbox',{name:'共享'}))
    await fireEvent.change(screen.getByRole('combobox',{name:'模式'}),{target:{value:'b'}})
    await fireEvent.click(save)
    expect(module.updateConfig).toHaveBeenCalledWith(item.id,3,'{"port":9020,"share":true,"mode":"b"}')
    await screen.findByText(/配置已在其他位置更改/)
    expect(port).toHaveValue(9020)
  })
  it('compares package permissions and requires fresh approval for replacement', async () => {
    const injected = fixture(state({visiblePlugins: []}))
    const candidate = {token:'review', id:'camera', name:'Camera', version:'2.0.0', publisher:'Next', digest:'abc',
      supportsRestricted:true, loopbackUDP:9016, capabilities:['eye'],
      current:{version:'1.0.0', publisher:'First', grant:'restricted', supportsRestricted:true, loopbackUDP:9015, capabilities:['eye'], enabled:true}}
    injected.commands.previewPackage.mockResolvedValue(candidate)
    render(PluginsPage, {props:{plugins:injected.module}})
    await fireEvent.click(screen.getByRole('button',{name:'从 ZIP 安装'}))
    const dialog = await screen.findByRole('dialog')
    for (const text of ['1.0.0','2.0.0','First','Next','9015','9016','发布者已变化']) expect(dialog).toHaveTextContent(text)
    expect(injected.commands.updatePackage).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button',{name:'授权受限试运行并替换'}))
    expect(injected.commands.updatePackage).toHaveBeenCalledWith('review','restricted')
    expect(injected.commands.installPackage).not.toHaveBeenCalled()
  })
  it('reviews the exact loopback port and sends only the restricted approval', async () => {
    const item = plugin('eye', {nativeToken:'review', pluginSource:'local', enabled:false, supportsRestricted:true, loopbackUDP:9015})
    const injected = fixture(state({visiblePlugins:[item]}))
    render(PluginsPage, {props:{plugins:injected.module}})
    await fireEvent.click(screen.getByRole('button',{name:'查看运行权限'}))
    expect(screen.getByRole('dialog')).toHaveTextContent('127.0.0.1:9015')
    await fireEvent.click(screen.getByRole('button',{name:'允许受限运行并启用'}))
    expect(injected.commands.setRestrictedAccess).toHaveBeenCalledWith('eye','review')
    expect(injected.commands.setNativeAccess).not.toHaveBeenCalled()
  })
  it('previews the ZIP and keeps installation separate from native authorization', async () => {
    const injected = fixture(state({visiblePlugins: []}))
    render(PluginsPage, {props: {plugins: injected.module}})
    await fireEvent.click(screen.getByRole('button', {name: '从 ZIP 安装'}))
    expect(await screen.findByRole('dialog')).toHaveTextContent('Camera')
    expect(injected.commands.installPackage).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button', {name: '安装并保持停用'}))
    expect(injected.commands.installPackage).toHaveBeenCalledWith('selection', false)
    expect(injected.commands.setNativeAccess).not.toHaveBeenCalled()
  })

  it('offers confirmed removal only for a local package', async () => {
    const local = plugin('eye', {nativeToken:'instance', pluginSource:'local'})
    const builtin = plugin('builtin', {nativeToken:'other', pluginSource:'builtin'})
    const injected = fixture(state({visiblePlugins:[local,builtin]}))
    render(PluginsPage, {props: {plugins: injected.module}})
    expect(screen.queryByRole('button',{name:'卸载插件'})).toBeNull()
    await fireEvent.click(screen.getAllByRole('button',{name:'详情与管理'})[0])
    await fireEvent.click(screen.getByRole('button', {name:'卸载插件'}))
    expect(injected.commands.uninstallPackage).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button', {name:'确认卸载'}))
    expect(injected.commands.uninstallPackage).toHaveBeenCalledWith('eye','instance')
  })
  it('waits for separate consent before enabling a migrated directory plugin', async () => {
    const eye = plugin('eye', {nativeToken: 'reviewed', pluginSource: 'dev', state: 'disabled', active: false})
    const injected = fixture(state({visiblePlugins: [eye]}))
    render(PluginsPage, {props: {plugins: injected.module}})
    await fireEvent.click(screen.getByRole('button', {name: '查看运行权限'}))
    expect(screen.getByRole('dialog')).toHaveTextContent('开发目录')
    expect(injected.commands.setEnabled).not.toHaveBeenCalled()
    expect(injected.commands.setNativeAccess).not.toHaveBeenCalled()
    await fireEvent.click(screen.getByRole('button', {name: '允许原生运行并启用'}))
    expect(injected.commands.setNativeAccess).toHaveBeenCalledWith('eye', 'reviewed', true)
  })
  it('forwards search, changes only new filters, and honours both pagination ends', async () => {
    const injected = fixture()
    render(PluginsPage, {props: {plugins: injected.module}})

    expect(screen.getByRole('main', {name: '插件'})).toHaveClass('min-w-0')
    expect(screen.getAllByRole('article')).toHaveLength(24)
    expect(screen.getByRole('button', {name: '上一页'})).toBeDisabled()
    expect(screen.getByRole('button', {name: '下一页'})).toBeEnabled()
    await fireEvent.click(screen.getByRole('button', {name: '全部'}))
    await fireEvent.input(screen.getByRole('searchbox', {name: '搜索插件'}), {target: {value: 'eye'}})
    await fireEvent.click(screen.getByRole('button', {name: '只看问题'}))
    await fireEvent.click(screen.getByRole('button', {name: '下一页'}))
    expect(injected.commands.setFilter).toHaveBeenCalledTimes(1)
    expect(injected.commands.setFilter).toHaveBeenCalledWith('problem')
    expect(injected.commands.setQuery).toHaveBeenLastCalledWith('eye')
    expect(injected.commands.setPage).toHaveBeenCalledWith(2)

    injected.setState(state({query: {query: 'eye', filter: 'problem', page: 2, pageSize: 24}, visiblePlugins: [plugin('plugin-25')]}))
    await tick()
    expect(screen.getByRole('button', {name: '上一页'})).toBeEnabled()
    expect(screen.getByRole('button', {name: '下一页'})).toBeDisabled()
    await fireEvent.click(screen.getByRole('button', {name: '上一页'}))
    expect(injected.commands.setPage).toHaveBeenLastCalledWith(1)
  })

  it('prevents repeat intent for the pending ID while another plugin remains actionable', async () => {
    const eye = plugin('eye')
    const lip = plugin('lip', {name: 'Lip Tracker'})
    const injected = fixture(state({
      snapshot: {plugins: [eye, lip]}, visiblePlugins: [eye, lip], pageCount: 1, filteredTotal: 2,
      summary: {total: 2, enabled: 2, active: 2, problem: 0}, pendingIds: new Set(['eye']),
      problems: new Map([['eye', unavailableProblem]]), commands: {pending: new Set(['eye']), problems: new Map([['eye', unavailableProblem]])},
    }))
    render(PluginsPage, {props: {plugins: injected.module}})

    expect(screen.getByRole('switch', {name: '启用 Eye Tracker'})).toBeDisabled()
    expect(screen.getByRole('switch', {name: '启用 Lip Tracker'})).toBeEnabled()
    expect(screen.getByText('Eye Tracker 正在重启。')).toBeVisible()
    await fireEvent.click(screen.getByRole('switch', {name: '启用 Eye Tracker'}))
    await fireEvent.click(screen.getByRole('switch', {name: '启用 Lip Tracker'}))
    expect(injected.commands.setEnabled).toHaveBeenCalledTimes(1)
    expect(injected.commands.setEnabled).toHaveBeenCalledWith('lip', false)
  })

  it('renders local command Problems and bounded last-error fallback per card', () => {
    const eye = plugin('eye')
    const lip = plugin('lip', {name: 'Lip Tracker', lastError: 'Lip tracker lost heartbeat'})
    const injected = fixture(state({
      snapshot: {plugins: [eye, lip]}, visiblePlugins: [eye, lip], pageCount: 1, filteredTotal: 2,
      summary: {total: 2, enabled: 2, active: 2, problem: 1}, problems: new Map([['eye', unavailableProblem]]),
      commands: {pending: new Set(), problems: new Map([['eye', unavailableProblem]])},
    }))
    render(PluginsPage, {props: {plugins: injected.module}})

    expect(screen.getByText('Eye Tracker 正在重启。')).toBeVisible()
    expect(screen.getByText('插件运行提示')).toBeVisible()
    expect(screen.getByText('Lip tracker lost heartbeat')).toBeVisible()
  })

  it('shows device failure even while the plugin process is running', () => {
	const pico = plugin('pico-connect', {deviceStatus: {state: 'error', message: 'Start PICO Connect'}})
	const injected = fixture(state({snapshot: {plugins: [pico]}, visiblePlugins: [pico], pageCount: 1, filteredTotal: 1,
	  summary: {total: 1, enabled: 1, active: 1, problem: 1}}))
	render(PluginsPage, {props: {plugins: injected.module}})
	expect(screen.getByText('Start PICO Connect')).toBeVisible()
	expect(screen.getByText('设备异常')).toBeVisible()
  })

  it('reacts to loading, valid-empty, no-data problem, and stale retained snapshot views', async () => {
    const injected = fixture(state({status: 'loading', snapshot: null, visiblePlugins: [], filteredTotal: 0, summary: {total: 0, enabled: 0, active: 0, problem: 0}}))
    render(PluginsPage, {props: {plugins: injected.module}})
    expect(screen.getByRole('status')).toHaveTextContent('正在读取插件列表')

    injected.setState(state({snapshot: {plugins: []}, visiblePlugins: [], pageCount: 1, filteredTotal: 0, summary: {total: 0, enabled: 0, active: 0, problem: 0}}))
    await tick()
    expect(screen.getByText('没有符合条件的插件')).toBeVisible()

    injected.setState(state({status: 'problem', snapshot: null, visiblePlugins: [], filteredTotal: 0, summary: {total: 0, enabled: 0, active: 0, problem: 0}, problem: unavailableProblem}))
    await tick()
    expect(screen.getByText('当前功能暂不可用')).toBeVisible()
    expect(screen.getByText('暂无可显示的插件')).toBeVisible()

    const retained = plugin('eye')
    injected.setState(state({status: 'stale', snapshot: {plugins: [retained]}, visiblePlugins: [retained], pageCount: 1, filteredTotal: 1, summary: {total: 1, enabled: 1, active: 1, problem: 0}, problem: unavailableProblem}))
    await tick()
    expect(screen.getByText('数据可能已过期')).toBeVisible()
    expect(screen.getByText('Eye Tracker')).toBeVisible()
    expect(screen.getByText(/共 1 个插件/)).toBeVisible()
  })

  it('retains plugin cards and summary for a current Plugins Problem', async () => {
    const retained = plugin('eye')
    const injected = fixture(state({
      snapshot: {plugins: [retained]}, visiblePlugins: [retained], pageCount: 1, filteredTotal: 1,
      summary: {total: 1, enabled: 1, active: 1, problem: 0},
    }))
    render(PluginsPage, {props: {plugins: injected.module}})

    injected.setState(state({
      status: 'problem', snapshot: {plugins: [retained]}, visiblePlugins: [retained], pageCount: 1, filteredTotal: 1,
      summary: {total: 1, enabled: 1, active: 1, problem: 0}, problem: unavailableProblem,
    }))
    await tick()

    expect(screen.getByText('当前功能暂不可用')).toBeVisible()
    expect(screen.getByText('Eye Tracker')).toBeVisible()
    expect(screen.getByText(/共 1 个插件/)).toBeVisible()
  })
})
