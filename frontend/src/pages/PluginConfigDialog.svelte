<script lang="ts">
  import {onMount} from 'svelte'
  import {copy, getLocale} from '../copy/index.svelte.js'
  import {Button, Dialog} from '../lib/components/ui/index.js'
  import type {PluginField} from '../lib/wails/types.js'
  import type {PluginsModule} from '../lib/modules/plugins/types.js'

  let {plugins, id, name, onClose}: {plugins: PluginsModule; id:string; name:string; onClose:()=>void} = $props()
  const t = (en:string, zh:string) => getLocale() === 'zh-CN' ? zh : en
  let open = $state(true)
  let busy = $state(false)
  let fields = $state<PluginField[]>([])
  let values = $state<Record<string, string | boolean | number | undefined>>({})
  let revision = $state(0)
  let original = $state('')
  let error = $state('')
  let saved = $state(false)
  const plugin = $derived(plugins.state.snapshot?.plugins.find(item => item.id === id))
  const lockPort = $derived(plugin?.restrictedAuthorized && plugin.configurablePort)
  const changed = $derived(JSON.stringify(values) !== original)
  const invalid = $derived(fields.some(field => !valid(field)) || (lockPort && 'listenPort' in values && values.listenPort !== plugin?.loopbackUDP))

  function valid(field: PluginField) {
    const value = values[field.key]
    if (field.type === 'boolean') return typeof value === 'boolean'
    if (field.type === 'choice') return typeof value === 'string' && field.options?.includes(value)
    return field.type === 'integer' && typeof value === 'number' && Number.isInteger(value)
      && value >= field.min! && value <= field.max!
  }

  function defaults() {
    return Object.fromEntries(fields.map(f => [f.key, f.type === 'boolean' ? f.default === 'true'
      : f.type === 'integer' ? Number(f.default) : f.default]))
  }

  async function load() {
    busy = true
    error = ''
    saved = false
    try {
      const result = await plugins.getConfig!(id)
      if (result.problem || !result.form || !Number.isSafeInteger(result.configRevision)) throw new Error()
      const config = JSON.parse(result.data || '{}')
      const declared = result.form.fields
      if (!config || typeof config !== 'object' || Array.isArray(config)
        || Object.keys(config).some(key => !declared.some(f => f.key === key))) throw new Error()
      fields = declared
      revision = result.configRevision
      values = {...defaults(), ...config}
      original = JSON.stringify(values)
    } catch {
      error = t('Could not read compatible settings. Existing data was kept.', '无法读取兼容的配置，已保留原有数据。')
    } finally {
      busy = false
    }
  }

  async function save() {
    if (busy || !changed || invalid || error) return
    busy = true
    saved = false
    try {
      const data = JSON.stringify(values)
      const response = await plugins.updateConfig!(id, revision, data)
      if (response.problem?.code === 'conflict') {
        error = t('Settings changed elsewhere. Reload to discard this draft and review the new values.', '配置已在其他位置更改。重新加载将丢弃当前草稿并显示最新值。')
      } else if (response.problem) throw new Error()
      else {
        revision++
        original = data
        saved = true
      }
    } catch {
      error = t('Save could not be confirmed. Reload to verify the stored values.', '无法确认保存结果，请重新加载核对已保存的值。')
    } finally {
      busy = false
    }
  }

  onMount(() => { void load() })
  $effect(() => { if (!open) onClose() })
</script>

<Dialog bind:open showTrigger={false} triggerLabel={copy.pluginCard.configure}
  title={copy.pluginCard.configure + ' · ' + name}
  description={t('Save to send changes to the plugin. Closing discards unsaved edits.', '保存后将配置发送给插件，关闭会丢弃未保存的修改。')}>
  {#if !fields.length && busy}<p role="status">{copy.state.loading}</p>{/if}
  <fieldset class="grid min-w-0 gap-4" disabled={busy}>
    {#each fields as field (field.key)}
      {@const label = field[getLocale()]}
      <div class="grid min-w-0 gap-2">
        <label class="flex min-w-0 items-center justify-between gap-3">
          <span class="min-w-0 break-all font-semibold">{label}</span>
          {#if field.type === 'boolean'}
            <input type="checkbox" aria-label={label} bind:checked={() => values[field.key] === true, v => values[field.key] = v} />
          {:else if field.type === 'choice'}
            <select class="focus-ring max-w-48 rounded-lg border border-border bg-canvas p-2" aria-label={label} bind:value={values[field.key]}>
              {#each field.options ?? [] as option}<option value={option}>{option}</option>{/each}
            </select>
          {:else}
            <input class="focus-ring w-32 rounded-lg border border-border bg-canvas p-2 tabular-nums"
              type="number" aria-label={label} min={field.min} max={field.max} step="1"
              readonly={field.min === field.max || (lockPort && field.key === 'listenPort')} aria-invalid={!valid(field)} bind:value={values[field.key]} />
          {/if}
        </label>
        {#if lockPort && field.key === 'listenPort'}
          <p class="text-sm text-warning">{t('This port is bound to the current grant. Revoke access, save the new port, then review permissions again.', '端口已绑定当前授权。如需修改，请先撤销授权并停用，保存新端口后重新授权。')}</p>
        {/if}
        {#if field.type === 'integer'}
          {#if field.max! > field.min! && field.max! - field.min! <= 200}
            <input type="range" disabled={lockPort && field.key === 'listenPort'} aria-label={label} min={field.min} max={field.max} step="1" bind:value={values[field.key]} />
          {/if}
          <span class={valid(field) ? 'text-sm text-text-muted' : 'text-sm text-warning'}>
            {field.min === field.max ? t('Fixed','固定值') + ' · ' + field.min : field.min + ' – ' + field.max + ' · ' + t('Default','默认值') + ' ' + field.default}
          </span>
        {/if}
      </div>
    {/each}
  </fieldset>
  {#if error}
    <p role="alert" class="text-warning">{error}</p>
    <Button label={t('Reload','重新加载')} tone="secondary" onclick={load} disabled={busy} />
  {:else if fields.length}
    {#if saved && !changed}<p role="status" class="text-accent">{t('Saved. Check device status to confirm operation.', '已保存，请查看设备状态确认运行情况。')}</p>{/if}
    <div class="flex flex-wrap justify-between gap-2">
      <Button label={t('Restore defaults','恢复默认值')} tone="secondary" disabled={busy} onclick={() => { values = {...defaults(), ...(lockPort ? {listenPort: plugin?.loopbackUDP} : {})} }} />
      <Button label={t('Save settings','保存配置')} disabled={!changed || invalid || busy} onclick={save} />
    </div>
  {/if}
</Dialog>
