<script lang="ts">
  import PluginConfigDialog from './PluginConfigDialog.svelte'
  import {onDestroy} from 'svelte'
  import RepositoryDialog from './RepositoryDialog.svelte'
  import {copy, getLocale} from '../copy/index.svelte.js'
  import {copyText} from '../lib/presentation/clipboard.js'
  import {Button, Dialog, TextField} from '../lib/components/ui/index.js'
  import type {PackagePreviewWire} from '../lib/wails/types.js'
  import {Inline, PageHeader, Stack} from '../lib/components/layout/index.js'
  import {PluginCard, EmptyState, ProblemBanner, StatusCard} from '../lib/patterns/index.js'
  import type {PluginFilter, PluginsModule} from '../lib/modules/plugins/types.js'

  type Props = {plugins: PluginsModule}

  let filters = $derived<Array<{value: PluginFilter; label: string}>>([
    {value: 'all', label: copy.text.filterAll},
    {value: 'enabled', label: copy.state.enabled},
    {value: 'disabled', label: copy.state.disabled},
    {value: 'problem', label: copy.text.filterProblems},
  ])

  let {plugins}: Props = $props()
  let preview = $state<PackagePreviewWire>({})
  let open = $state(false)
  let configuring = $state<{id:string; name:string} | null>(null)
  const safeMode = $derived(plugins.state.snapshot?.safeMode)
  let busy = $state(false)
  let reuse = $state(false)
  let notice = $state('')
  let failed = $state(false)

  const t = (en:string, zh:string) => getLocale() === 'zh-CN' ? zh : en
  let disposed = false
  let pending = $state('')

  function discard(token: string) {
    if (token) void plugins.discardPackage?.(token).catch(() => {})
  }
  $effect(() => {
    if (!open && pending) { discard(pending); pending = '' }
  })
  onDestroy(() => { disposed = true; discard(pending) })

  async function selectZip(release?: string) {
    if (busy) return
    busy = true
    notice = release ? t('Downloading and checking package…','正在下载并校验插件包…') : ''
    failed = false
    reuse = false
    try {
      const result = release ? await plugins.previewRelease!(release) : await plugins.previewPackage!()
      if (disposed) { discard(result.token ?? ''); return }
      preview = result
      notice = ''
      if (preview.issue) {
        const labels = copy.pluginCard
        failed = preview.issue !== 'identical'
        notice = preview.issue === 'identical' ? labels.identical : preview.issue === 'conflict' ? labels.duplicate :
          preview.issue === 'download' ? t('Download or verification failed. Reload the catalog and check the source.', '下载或校验失败，请核对来源并重新读取目录。') :
          preview.issue === 'invalid' ? labels.invalidZip : labels.failed
      }
      open = Boolean(preview.token)
      pending = preview.token ?? ''
    } catch {
      failed = true
      notice = copy.pluginCard.failed
    } finally {
      busy = false
    }
  }

  async function changePackage(remove?: {id: string; token: string}) {
    if (busy) return
    busy = true
    pending = ''
    open = false
    notice = ''
    try {
      const ok = remove ? await plugins.uninstallPackage?.(remove.id, remove.token)
        : preview.token && await plugins.installPackage?.(preview.token, reuse)
      failed = !ok
      const cleanup = remove && plugins.state.snapshot?.plugins.some(p => p.id === remove.id && p.cleanupPending)
      notice = cleanup ? copy.pluginCard.cleanupPending : !ok ? copy.pluginCard.failed : remove ? copy.pluginCard.removed : copy.pluginCard.installed
    } catch {
      failed = true
      notice = copy.pluginCard.failed
    } finally {
      busy = false
    }
  }

  async function replacePackage(mode: 'restricted' | 'native') {
    if (busy || !preview.current || !preview.token || !plugins.updatePackage) return
    busy = true
    pending = ''
    open = false
    failed = false
    notice = copy.pluginCard.updating
    try {
      const result = await plugins.updatePackage(preview.token, mode)
      failed = result !== 'updated'
      notice = result === 'updated' ? copy.pluginCard.updated : result === 'sync_failed' ? copy.pluginCard.syncFailed
        : result === 'unchanged' ? copy.pluginCard.unchanged : copy.pluginCard.unknown
    } catch {
      failed = true
      notice = copy.pluginCard.unknown
    } finally {
      busy = false
    }
  }

  function selectFilter(filter: PluginFilter) {
    if (plugins.state.query.filter !== filter) plugins.setFilter(filter)
  }
</script>

<main class="page-grid min-w-0" aria-label={copy.navigation.plugins}>
  <PageHeader title={copy.navigation.plugins} description={safeMode ? copy.pluginCard.safeMode : copy.text.pluginsDescription}>
    {#snippet actions()}
      {#if !safeMode && plugins.listRepository && plugins.previewRelease}
        <RepositoryDialog {plugins} download={selectZip} disabled={busy || !plugins.state.snapshot} />
      {/if}
      {#if !safeMode && plugins.previewPackage}
        <Button label={copy.pluginCard.importZip} disabled={busy || !plugins.state.snapshot} onclick={() => selectZip()} />
      {/if}
    {/snippet}
  </PageHeader>
  {#if notice}<p class={failed ? 'text-warning' : 'text-accent'} role="status">{notice}</p>{/if}
  <Dialog bind:open showTrigger={false} triggerLabel={copy.pluginCard.importZip}
    title={preview.current ? copy.pluginCard.reviewUpdate : copy.pluginCard.installTitle}
    description={preview.current ? copy.pluginCard.trial : preview.supportsRestricted ? copy.pluginCard.sandbox : copy.pluginCard.nativeOnly}>
    {#if preview.repository}
      <div class="grid min-w-0 gap-1 text-sm">
        <strong>{t('Repository index','仓库来源')}</strong>
        <span class="break-all">{preview.repository}</span>
        <p class="text-text-muted">{t('The checksum matches the index. It does not verify the publisher.', '校验和与索引相符，发布者身份仍需自行核实。')}</p>
      </div>
    {/if}
    {#if preview.current}
      {@const previous = preview.current}
      {@const labels = copy.pluginCard}
      <strong class="break-all">{preview.name} · {preview.id}</strong>
      {#if previous.repository !== preview.repository}
        <p class="break-all text-warning">{t('Source changed','来源已变化')} · {previous.repository || labels.local} → {preview.repository || labels.local}</p>
      {/if}
      {#if previous.publisher !== preview.publisher}
        <p class="text-warning">{labels.publisherChanged}</p>
      {/if}
      <div class="grid grid-cols-2 gap-2 text-sm">
        {#each [previous, preview] as item, index}
          <div class="grid min-w-0 content-start gap-1 break-words rounded-lg border border-border bg-surface-raised p-3">
            <span class="text-text-muted">{index ? labels.candidate : labels.currentPackage}</span>
            <strong class="text-lg">{item.version}</strong>
            <span>{labels.publisher} · {item.publisher || '—'}</span>
            <span>{item.capabilities?.join(' / ') || '—'}</span>
            <span>{item.supportsRestricted ? labels.restrictedMode : labels.nativeMode}</span>
            {#if item.loopbackUDP}<span>{labels.relay} · 127.0.0.1:{item.loopbackUDP}</span>{/if}
          </div>
        {/each}
      </div>
      <p class="text-sm">{labels.currentPackage} · {previous.enabled ? copy.state.enabled : copy.state.disabled} ·
        {previous.grant === 'native' ? labels.native : previous.grant === 'restricted' ? labels.restricted : labels.noGrant}</p>
      <code class="break-all text-xs text-text-muted">SHA-256 · {preview.digest}</code>
      {#snippet nativeTrial()}
        <p class="my-2 text-sm text-warning">{labels.risk} {labels.externalWrites}</p>
        <Button label={labels.replaceNative} disabled={busy} onclick={() => replacePackage('native')} />
      {/snippet}
      {#if preview.supportsRestricted}
        <Button label={labels.replaceRestricted} disabled={busy} onclick={() => replacePackage('restricted')} />
        <details>
          <summary class="cursor-pointer text-sm">{labels.compatibility}</summary>
          {@render nativeTrial()}
        </details>
      {:else}
        {@render nativeTrial()}
      {/if}
    {:else}
      {#if preview.loopbackUDP}<p>{copy.pluginCard.relay} · 127.0.0.1:{preview.loopbackUDP}</p>{/if}
      <div class="grid min-w-0 gap-2 break-all rounded-lg border border-border bg-surface-raised p-3">
        <strong>{preview.name} · {preview.version}</strong>
        <span>{preview.id} · {preview.capabilities?.join(' / ')}</span>
        <span class="text-sm">{copy.pluginCard.publisher} · {preview.publisher || '—'}</span>
        <code class="text-xs text-text-muted">SHA-256 · {preview.digest}</code>
      </div>
      <div class="grid gap-1">
        <label class="flex items-center gap-2"><input type="checkbox" bind:checked={reuse} />{copy.pluginCard.reuse}</label>
        <p class="text-sm text-text-muted">{copy.pluginCard.resetNote}</p>
      </div>
      <Button label={copy.pluginCard.install} disabled={busy || !preview.token} onclick={() => changePackage()} />
    {/if}
  </Dialog>

  {#if configuring}
    <PluginConfigDialog {plugins} {...configuring} onClose={() => { configuring = null }} />
  {/if}
  {#if plugins.state.status === 'loading'}
    <StatusCard title={copy.text.pluginList} label={copy.state.loading} tone="neutral" loading loadingLabel={copy.text.readPluginList} />
  {:else}
    <Stack gap="lg">
      {#if plugins.state.status === 'stale' && plugins.state.problem}
        <ProblemBanner
          title={copy.state.stale}
          detail={plugins.state.problem.detail}
          tone="warning"
          diagnosticCode={plugins.state.problem.code} onCopyDiagnostic={copyText}
        />
      {:else if plugins.state.status === 'problem' && plugins.state.problem}
        <ProblemBanner
          title={plugins.state.problem.title}
          detail={plugins.state.problem.detail}
          tone={plugins.state.problem.tone}
          diagnosticCode={plugins.state.problem.code} onCopyDiagnostic={copyText}
        />
      {/if}

      {#if plugins.state.snapshot === null}
        <EmptyState title={copy.text.noPluginData} description={copy.text.pluginReconnect} />
      {:else}
        <section class="surface-card grid min-w-0 gap-4" aria-label={copy.text.pluginFilters}>
          <TextField
            label={copy.text.pluginSearch}
            role="searchbox"
            value={plugins.state.query.query}
            placeholder={copy.text.pluginSearchPlaceholder}
            oninput={(event) => plugins.setQuery(event.currentTarget.value)}
          />
          <div aria-label={copy.text.pluginStateFilter}>
            <Inline gap="sm">
              {#each filters as filter (filter.value)}
                <Button
                  label={filter.label}
                  tone={plugins.state.query.filter === filter.value ? 'primary' : 'secondary'}
                  aria-pressed={plugins.state.query.filter === filter.value}
                  onclick={() => selectFilter(filter.value)}
                />
              {/each}
            </Inline>
          </div>
          <p class="text-sm text-text-muted">{copy.format.pluginCounts(plugins.state.filteredTotal, plugins.state.summary.enabled, plugins.state.summary.active, plugins.state.summary.problem)}</p>
        </section>

        {#if plugins.state.visiblePlugins.length === 0}
          <EmptyState title={copy.text.noMatchingPlugins} description={copy.text.adjustFilters} />
        {:else}
          <div class="plugin-list">
            {#each plugins.state.visiblePlugins as plugin (plugin.id)}
              <PluginCard {...plugin} {safeMode} loading={busy || plugins.state.pendingIds.has(plugin.id)}
                onConfigure={plugin.hasConfigForm && plugins.getConfig && plugins.updateConfig ? () => { configuring = {id:plugin.id, name:plugin.name} } : undefined}
                error={plugin.lastError} problem={plugins.state.problems.get(plugin.id)}
                onIntegrity={plugins.checkIntegrity ? token => plugins.checkIntegrity!(plugin.id, token) : undefined}
                onAccess={(token, allow) => { void plugins.setNativeAccess(plugin.id, token, allow) }}
                onRestricted={(token) => { void plugins.setRestrictedAccess?.(plugin.id, token) }}
                onRemove={(token) => { void changePackage({id: plugin.id, token}) }}
                onCommand={({pluginId, enabled}) => { void plugins.setEnabled(pluginId, enabled) }}
                onCopyDiagnostic={copyText} />
            {/each}
          </div>
        {/if}

        {#if plugins.state.pageCount > 1}
          <nav class="flex min-w-0 flex-wrap items-center justify-between gap-3" aria-label={copy.text.pagination}>
            <Button
              label={copy.text.previousPage}
              tone="secondary"
              disabled={plugins.state.query.page <= 1}
              onclick={() => plugins.setPage(plugins.state.query.page - 1)}
            />
            <p class="text-sm text-text-muted">{copy.format.page(plugins.state.query.page, plugins.state.pageCount)}</p>
            <Button
              label={copy.text.nextPage}
              tone="secondary"
              disabled={plugins.state.query.page >= plugins.state.pageCount}
              onclick={() => plugins.setPage(plugins.state.query.page + 1)}
            />
          </nav>
        {/if}
      {/if}
    </Stack>
  {/if}
</main>

<style>
  .plugin-list {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 0.875rem;
    min-width: 0;
  }
  .plugin-list > :global(article) {
    flex: 1 1 21rem;
    max-width: 28rem;
  }
  @media (max-width: 48rem) {
    .plugin-list {
      flex-flow: column nowrap;
      align-items: stretch;
    }
    .plugin-list > :global(article) {
      flex: none;
      max-width: none;
    }
  }
</style>
