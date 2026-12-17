<script lang="ts">
  import {copy} from '../copy/index.svelte.js'
  import {copyText} from '../lib/presentation/clipboard.js'
  import {Button, Dialog, TextField} from '../lib/components/ui/index.js'
  import type {PackagePreviewWire} from '../lib/wails/types.js'
  import {Inline, PageHeader, ResponsiveGrid, Stack} from '../lib/components/layout/index.js'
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
  let busy = $state(false)
  let reuse = $state(false)
  let notice = $state('')
  let failed = $state(false)

  async function selectZip() {
    if (busy || !plugins.previewPackage) return
    busy = true
    notice = ''
    failed = false
    reuse = false
    try {
      preview = await plugins.previewPackage()
      if (preview.issue) {
        const labels = copy.pluginCard
        failed = true
        notice = preview.issue === 'conflict' ? labels.duplicate :
          preview.issue === 'invalid' ? labels.invalidZip : labels.failed
      }
      open = Boolean(preview.token)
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
    open = false
    notice = ''
    try {
      const ok = remove ? await plugins.uninstallPackage?.(remove.id, remove.token)
        : preview.token && await plugins.installPackage?.(preview.token, reuse)
      failed = !ok
      notice = !ok ? copy.pluginCard.failed : remove ? copy.pluginCard.removed : copy.pluginCard.installed
    } catch {
      failed = true
      notice = copy.pluginCard.failed
    } finally {
      busy = false
    }
  }

  function selectFilter(filter: PluginFilter) {
    if (plugins.state.query.filter !== filter) plugins.setFilter(filter)
  }
</script>

<main class="page-grid min-w-0" aria-label={copy.navigation.plugins}>
  <PageHeader title={copy.navigation.plugins} description={copy.text.pluginsDescription}>
    {#snippet actions()}
      {#if plugins.previewPackage}
        <Button label={copy.pluginCard.importZip} loading={busy} disabled={!plugins.state.snapshot} onclick={selectZip} />
      {/if}
    {/snippet}
  </PageHeader>
  {#if notice}<p class={failed ? 'text-warning' : 'text-accent'} role="status">{notice}</p>{/if}
  <Dialog bind:open showTrigger={false} triggerLabel={copy.pluginCard.importZip} title={copy.pluginCard.installTitle} description={preview.supportsRestricted ? copy.pluginCard.sandbox : copy.pluginCard.nativeOnly}>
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
  </Dialog>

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
          <ResponsiveGrid columns={3} class="items-start">
            {#each plugins.state.visiblePlugins as plugin (plugin.id)}
              <PluginCard {...plugin} loading={plugins.state.pendingIds.has(plugin.id)}
                error={plugin.lastError} problem={plugins.state.problems.get(plugin.id)}
                onAccess={(token, allow) => { void plugins.setNativeAccess(plugin.id, token, allow) }}
                onRestricted={(token) => { void plugins.setRestrictedAccess?.(plugin.id, token) }}
                onRemove={(token) => { void changePackage({id: plugin.id, token}) }}
                onCommand={({pluginId, enabled}) => { void plugins.setEnabled(pluginId, enabled) }}
                onCopyDiagnostic={copyText} />
            {/each}
          </ResponsiveGrid>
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
