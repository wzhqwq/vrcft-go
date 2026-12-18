<script lang="ts">
  import {onMount} from 'svelte'

  import {copy} from './copy/index.svelte.js'
  import {AppShell, type NavigationItem, type PageId} from './lib/components/layout/index.js'
  import {Button, Dialog} from './lib/components/ui/index.js'
  import {createPluginsModule} from './lib/modules/plugins/index.js'
  import {createRuntimeModule} from './lib/modules/runtime/index.js'
  import {createSettingsModule} from './lib/modules/settings/index.js'
  import {createProcessingModule} from './lib/modules/processing/module.svelte.js'
  import type {SettingsModule} from './lib/modules/settings/types.js'
  import {productionPorts} from './lib/wails/production.js'
  import type {WailsPorts} from './lib/wails/ports.js'
  import OverviewPage from './pages/OverviewPage.svelte'
  import PluginsPage from './pages/PluginsPage.svelte'
  import SettingsPage from './pages/SettingsPage.svelte'
  import ProcessingPage from './pages/ProcessingPage.svelte'
  import DiagnosticsPage from './pages/DiagnosticsPage.svelte'

  type Props = {ports?: WailsPorts}
  type SettingsPageHandle = {canLeave(): boolean}

  let {ports = productionPorts()}: Props = $props()
  const appPorts: WailsPorts = (() => ports)()
  const runtime = createRuntimeModule(appPorts.runtime)
  const plugins = createPluginsModule(appPorts.plugins, appPorts.processing)
  const settings: SettingsModule = createSettingsModule(appPorts.settings)
  const processing = appPorts.processing ? createProcessingModule(appPorts.processing) : null
  let navigation = $derived<NavigationItem[]>([
    {id: 'overview', label: copy.navigation.overview},
    {id: 'plugins', label: copy.navigation.plugins},
    {id: 'processing', label: copy.navigation.processing},
    {id: 'settings', label: copy.navigation.settings},
    {id: 'diagnostics', label: copy.navigation.diagnostics},
  ])

  let activePage = $state<PageId>('overview')
  let pendingPage = $state<PageId | null>(null)
  let confirmationOpen = $state(false)
  let processingLeaveOpen = $state(false)
  let settingsPage = $state<SettingsPageHandle | null>(null)

  onMount(() => {
    void Promise.all([startIndependently(runtime), startIndependently(plugins), startIndependently(settings), ...(processing ? [startIndependently(processing)] : [])])
    return () => {
      runtime.dispose()
      plugins.dispose()
      settings.dispose()
      processing?.dispose()
    }
  })

  $effect(() => {
    if (!settings.state.dirty && !processing?.state.dirty) return
    const protect = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', protect)
    return () => window.removeEventListener('beforeunload', protect)
  })

  function navigate(page: PageId) {
    if (page === activePage) return
    if (activePage === 'settings' && settingsPage !== null && !settingsPage.canLeave()) {
      pendingPage = page
      confirmationOpen = true
      return
    }
    if (activePage === 'processing' && processing?.state.dirty) {
      pendingPage = page
      processingLeaveOpen = true
      return
    }
    activePage = page
  }

  function confirmNavigation() {
    const page = pendingPage
    pendingPage = null
    confirmationOpen = false
    if (page !== null) activePage = page
  }

  function discardProcessingAndLeave() {
    processing?.discard()
    processingLeaveOpen = false
    confirmNavigation()
  }

  async function saveProcessingAndLeave() {
    if (!processing || !await processing.save()) return
    if (processing.state.dirty) return
    processingLeaveOpen = false
    confirmNavigation()
  }

  function startIndependently(module: {start(): Promise<void>}) {
    try {
      return Promise.resolve(module.start()).catch(() => undefined)
    } catch {
      return Promise.resolve()
    }
  }
</script>

{#snippet content()}
  {#if activePage === 'overview'}
    <OverviewPage {runtime} {plugins} onNavigate={navigate} />
  {:else if activePage === 'plugins'}
    <PluginsPage {plugins} />
  {:else if activePage === 'processing'}
    {#if processing}<ProcessingPage {processing} />{:else}<main aria-label={copy.navigation.processing}><p role="alert">{copy.text.settingsUnavailable}</p></main>{/if}
  {:else if activePage === 'settings'}
    <SettingsPage {settings} bind:this={settingsPage} />
  {:else}
    <DiagnosticsPage {runtime} {plugins} {settings} />
  {/if}
{/snippet}

<AppShell {navigation} {activePage} onNavigate={navigate} {content} />

<Dialog
  triggerLabel={copy.text.leaveTrigger}
  title={copy.text.leaveTitle}
  description={copy.text.leaveDescription}
  closeLabel={copy.actions.cancel}
  bind:open={confirmationOpen}
  showTrigger={false}
>
  <Button label={copy.text.discard} tone="danger" onclick={confirmNavigation} />
</Dialog>

<Dialog
  triggerLabel={copy.processingWorkbench.leaveTitle}
  title={copy.processingWorkbench.leaveTitle}
  description={copy.processingWorkbench.unsavedPreview}
  closeLabel={copy.processingWorkbench.stay}
  bind:open={processingLeaveOpen}
  showTrigger={false}
>
  <div class="flex flex-wrap justify-end gap-2">
    <Button label={copy.processingWorkbench.saveLeave} disabled={!processing?.state.canSave} onclick={() => void saveProcessingAndLeave()} />
    <Button label={copy.processingWorkbench.discardLeave} tone="danger" onclick={discardProcessingAndLeave} />
  </div>
</Dialog>
