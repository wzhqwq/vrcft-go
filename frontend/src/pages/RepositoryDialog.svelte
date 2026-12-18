<script lang="ts">
  import {getLocale} from '../copy/index.svelte.js'
  import {Button, Dialog, TextField} from '../lib/components/ui/index.js'
  import type {PluginsModule} from '../lib/modules/plugins/types.js'
  import type {RepositoryListing} from '../lib/wails/types.js'

  let {plugins, download, disabled}: {plugins:PluginsModule; download:(token:string)=>void; disabled:boolean} = $props()
  const t = (en:string, zh:string) => getLocale() === 'zh-CN' ? zh : en
  const key = 'vrcft-go.repository.index'
  function remembered() {
    try { return localStorage.getItem(key) || '' } catch { return '' }
  }
  let open = $state(false)
  let address = $state(remembered())
  let remember = $state(Boolean(remembered()))
  let loading = $state(false)
  let failed = $state(false)
  let results = $state<RepositoryListing['items'] | null>(null)
  let query = $state('')
  const matches = $derived(results?.filter(item => (item.name + ' ' + item.id).toLowerCase().includes(query.trim().toLowerCase())) ?? [])

  async function browse() {
    if (loading || !address.trim() || !plugins.listRepository) return
    results = null
    query = ''
    loading = true
    failed = false
    try {
      const response = await plugins.listRepository(address.trim())
      if (response.issue) { failed = true; return }
      results = response.items
      if (remember) {
        try { localStorage.setItem(key, address.trim()) } catch { remember = false }
      }
    } catch { failed = true }
    finally { loading = false }
  }
</script>

<Button label={t('Plugin repository','插件仓库')} tone="secondary" {disabled} onclick={() => { open = true }} />
<Dialog bind:open showTrigger={false} triggerLabel={t('Plugin repository','插件仓库')} title={t('Plugin repository','插件仓库')}
  description={t('Enter a public HTTPS index from a source you trust. Reading the catalog only fetches metadata.','输入可信来源提供的公开 HTTPS 索引地址。读取目录只获取插件信息，不下载插件。')}>
  <form class="grid gap-2" onsubmit={e => { e.preventDefault(); void browse() }}>
    <TextField label={t('Repository index URL','仓库索引地址')} type="url" placeholder="https://example.org/plugins/index.json" bind:value={address}
      disabled={loading} oninput={() => { results = null; failed = false }} />
    <div class="flex flex-wrap items-center justify-between gap-2">
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={remember} onchange={e => {
          remember = e.currentTarget.checked
          if (!remember) { try { localStorage.removeItem(key) } catch { /* storage unavailable */ } }
        }} />
        {t('Remember this address','记住此地址')}
      </label>
      <Button type="submit" label={t('Load catalog','读取目录')} loading={loading} disabled={!address.trim() || loading} />
    </div>
  </form>
  {#if failed}
    <p role="alert" class="text-warning">{t('Cannot read this index. Check the public HTTPS address, connection and index format. Redirects are unsupported.','无法读取目录，请检查公开 HTTPS 地址、网络和索引格式。不支持重定向。')}</p>
  {:else if results}
    <TextField label={t('Search by name or ID','按名称或 ID 搜索')} bind:value={query} />
    <div class="grid min-w-0 gap-2">
      {#each matches as item (item.id)}
        {@const installed = plugins.state.snapshot?.plugins.find(p => p.id === item.id)}
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface-raised p-3">
          <div class="min-w-0 flex-1 break-all">
            <strong>{item.name} · {item.version}</strong>
            <p class="text-sm text-text-muted">{item.id}</p>
            {#if installed}<p class="text-sm">{t('Installed','已安装')} · {installed.version}</p>{/if}
          </div>
          <Button label={t('Download and inspect','下载并检查')} onclick={() => {
            open = false
            results = null
            download(item.token)
          }} />
        </div>
      {:else}
        <p>{t('No matching packages.','没有匹配的插件包。')}</p>
      {/each}
    </div>
  {/if}
</Dialog>
