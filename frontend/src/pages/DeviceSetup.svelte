<script lang="ts">
  import {copy, getLocale} from '../copy/index.svelte.js'
  import {Button, Dialog} from '../lib/components/ui/index.js'
  import type {PluginsModule} from '../lib/modules/plugins/types.js'
  import {channelCatalog} from '../lib/patterns/settings/channels.js'

  let {plugins, avatar, osc}: {plugins: PluginsModule; avatar: string; osc: string} = $props()
  const t = (en: string, zh: string) => getLocale() === 'zh-CN' ? zh : en
  const key = 'vrcft-go.setup.seen'
  const devices = [{id:'steamlink', name:'Steam Link'}, {id:'pico-connect', name:'PICO Connect'}]
  let open = $state(false)
  let prompted = false
  let selected = $state('')
  let attempt = $state(0)
  let check = $state<{port:number; process:string; protocol:string} | null>(null)
  let testing = $state(false)
  let failed = $state(false)
  let started = $state(0)
  let now = $state(0)
  const list = $derived(plugins.state.snapshot?.plugins ?? [])
  const device = $derived(list.find(item => item.id === selected && item.pluginSource === 'builtin'))
  const authorized = $derived(device?.nativeAuthorized || device?.restrictedAuthorized)
  const available = $derived(Boolean(device))
  const enabled = $derived(Boolean(device?.enabled))
  const frame = $derived(Date.parse(device?.lastFrameAt ?? ''))
  const receiving = $derived(started > 0 && frame >= started && now - frame < 2000 && device?.state === 'running' && plugins.state.status === 'ready')

  $effect(() => {
    if (prompted || plugins.state.status !== 'ready' || !list.length || !plugins.checkDevice) return
    prompted = true
    try {
      if (localStorage.getItem(key)) return
      localStorage.setItem(key, '1')
      if (list.some(p => p.pluginSource === 'builtin' && devices.some(d => d.id === p.id))
        && !list.some(p => p.enabled || p.lastEnabledAt || p.configRevision || p.nativeAuthorized || p.restrictedAuthorized)) open = true
    } catch { /* The manual entry remains available without storage. */ }
  })

  function choose(id: string) {
    selected = id
    testing = false
    failed = false
    attempt++
  }

  $effect(() => {
    if (!open) { selected = ''; testing = false; return }
    if (!selected || !available || !plugins.checkDevice) return
    const id = selected
    const version = attempt
    let active = true
    check = null
    void plugins.checkDevice(id).catch(() => ({port:0, process:'unknown', protocol:'unknown'})).then(result => {
      if (active && version === attempt) check = result
    })
    return () => { active = false }
  })

  $effect(() => {
    if (!open || !testing || !enabled || !authorized || !plugins.startInputTest) return
    let active = true
    let release: (() => void) | undefined
    let timer: number | undefined
    started = 0
    void plugins.startInputTest(channelCatalog.map(channel => channel.id)).then(stop => {
      if (!active) { stop(); return }
      release = stop
      started = now = Date.now()
      timer = window.setInterval(() => { now = Date.now() }, 500)
    }).catch(() => { if (active) { failed = true; testing = false } })
    return () => { active = false; window.clearInterval(timer); release?.() }
  })
</script>

<Dialog bind:open triggerLabel={t('Device setup','设备设置')} title={t('Device setup','设备设置')}
  closeLabel={testing ? t('Finish test','结束测试') : t('Close','关闭')}
  description={t('Choose a device to check its settings. No VRChat avatar is required.','选择设备，检查连接并测试输入。无需先加载 VRChat Avatar。')}>
  <div class="grid grid-cols-2 gap-2">
    {#each devices as item}
      <Button label={item.name} tone={selected === item.id ? 'primary' : 'secondary'} onclick={() => choose(item.id)} />
    {/each}
  </div>
  {#if selected}
    {#if !device}
      <p class="text-warning">{t('Bundled plugin missing. Check the installation and restart.','找不到内置插件，请检查安装目录后重启。')}</p>
    {:else}
      <section class="grid gap-2 rounded-lg border border-border p-3 text-sm">
        <div class="flex items-center justify-between gap-2">
          <strong>1 · {t('Check connection','连接检查')}</strong>
          <Button tone="secondary" label={t('Check again','重新检测')} onclick={() => { choose(selected); void plugins.refresh() }} />
        </div>
        {#if !check}
          <p>{t('Checking…','正在检测…')}</p>
        {:else}
          <p>{check.port ? t('Local UDP port','本机 UDP 端口') + ' · ' + check.port : t('Could not verify the port. Check plugin settings.','无法确认端口，请检查插件设置。')}</p>
          {#if selected === 'steamlink'}
            <p>{t('In Steam Link or SteamVR, enable eye and face tracking sharing and OSC output. Match the destination port above.','请在 Steam Link 或 SteamVR 中开启眼动和面部追踪共享及 OSC 输出，核对目标端口与上方一致。')}</p>
          {:else}
            <p>{check.process === 'running' ? t('PICO Connect running','PICO Connect 正在运行') : check.process === 'stopped' ? t('Start PICO Connect.','请启动 PICO Connect。') : t('Check that PICO Connect is running.','请手动确认 PICO Connect 正在运行。')}</p>
            {#if check.protocol === 'ready'}
              <p>{t('Transfer protocol 2 confirmed','已确认传输协议 2')}</p>
            {:else}
              <p class="break-words text-warning">{t('Check %APPDATA%\\PICO Connect\\settings.json. Set lab.faceTrackingTransferProtocol to 2 and restart PICO Connect.','请检查 %APPDATA%\\PICO Connect\\settings.json，将 lab.faceTrackingTransferProtocol 设为 2 后重启 PICO Connect。')}</p>
            {/if}
            <p>{t('Enable eye and lip tracking on the headset and in PICO Connect.','在头显和 PICO Connect 中开启眼部和唇部追踪。')}</p>
          {/if}
        {/if}
      </section>
      <section class="grid gap-2">
        <strong>2 · {device.name} · {device.version}</strong>
        {#if device.nativeUnavailable || !device.nativeToken}
          <p class="text-warning">{copy.pluginCard.unavailable}</p>
        {:else if !authorized}
          {@const token = device.nativeToken}
          {#snippet nativeAccess()}
            <p class="my-2 text-sm text-warning">{copy.pluginCard.risk}</p>
            <Button label={copy.pluginCard.allow} tone="secondary" disabled={plugins.state.pendingIds.has(selected)}
              onclick={() => plugins.setNativeAccess(selected, token, true)} />
          {/snippet}
          {#key token}
            {#if device.supportsRestricted}
              <p class="text-sm">{copy.pluginCard.sandbox}</p>
              {#if device.loopbackUDP}
                <p class="font-semibold">{copy.pluginCard.relay} · 127.0.0.1:{device.loopbackUDP}</p>
              {/if}
              {#if selected === 'pico-connect'}
                <p class="text-sm text-text-muted">{t('The host checks PICO Connect and its transfer setting. The driver receives tracking packets only.', '由宿主检查 PICO Connect 进程和传输设置，驱动只接收追踪数据包。')}</p>
              {/if}
              <Button label={copy.pluginCard.allowRestricted} disabled={!plugins.setRestrictedAccess || plugins.state.pendingIds.has(selected)}
                onclick={() => plugins.setRestrictedAccess?.(selected, token)} />
              <details>
                <summary class="focus-ring cursor-pointer text-sm">{copy.pluginCard.compatibility}</summary>
                {@render nativeAccess()}
              </details>
            {:else}
              {@render nativeAccess()}
            {/if}
          {/key}
        {:else if !device.enabled}
          <Button label={copy.pluginCard.enable(device.name)} disabled={plugins.state.pendingIds.has(selected)} onclick={() => plugins.setEnabled(selected, true)} />
        {:else}
          <p class="text-sm text-text-muted">{t('Move your eyes or blink to test tracking.','移动视线或眨眼，检查设备是否在发送追踪数据。')}</p>
          <Button label={testing ? t('Stop input test','停止测试') : t('Test input','测试输入')} onclick={() => { failed = false; testing = !testing }} />
          {#if testing}
            <dl class="grid grid-cols-[auto_1fr] gap-2 rounded-lg bg-surface-raised p-3 text-sm" aria-live="polite">
              <dt>{t('Device input','设备输入')}</dt>
              <dd class={receiving ? 'text-accent' : 'text-warning'}>{receiving ? t('Receiving frames','已收到输入') : t('Waiting for new frames','等待新帧')}</dd>
              {#if receiving}<dt>{copy.pluginCard.frameRate}</dt><dd class="tabular-nums">{device.frameRate.toFixed(1)} FPS</dd>{/if}
              <dt>Avatar</dt><dd class="break-all">{avatar || t('Not detected','未识别')}</dd>
              <dt>OSC</dt><dd>{osc}</dd>
            </dl>
            <p class="text-sm text-text-muted">{t('Closing the test releases the temporary subscription. The plugin stays enabled.','退出测试会释放临时订阅，插件仍保持启用。')}</p>
          {/if}
        {/if}
        {#if failed || plugins.state.problems.has(selected)}<p role="alert">{copy.pluginCard.failed}</p>{/if}
        {#if device.lastError || device.deviceStatus?.message}
          <p class="break-words text-sm text-warning">{device.lastError || device.deviceStatus?.message}</p>
        {/if}
      </section>
    {/if}
  {/if}
</Dialog>
