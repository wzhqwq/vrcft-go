<script lang="ts">
  import {Switch} from 'bits-ui';
  import {Badge, Button, Dialog, Tooltip} from '../components/ui/index.js';
  import {ChevronDown, Activity, PlugZap, Unplug, Settings2} from 'lucide-svelte';
  import PluginCapabilityIcon from './PluginCapabilityIcon.svelte';
  import DetailList from './DetailList.svelte';
  import ProblemBanner from './ProblemBanner.svelte';
  import PluginTroubleshootingDialog from './PluginTroubleshootingDialog.svelte';
  import type {ProblemView} from '../presentation/problem.js';
  import {copy} from '../../copy/index.svelte.js';
  import {localizedState} from '../presentation/status.js';

  export interface PluginCardCommand {pluginId: string; enabled: boolean}
  type Props = {
    id: string; name: string; description?: string; enabled: boolean; active?: boolean;
    state?: string; capabilities?: readonly string[]; frameRate?: number; restartCount?: number;
    deviceStatus?: {state: string; message?: string};
    troubleshooting?: {readonly 'en-US': readonly string[]; readonly 'zh-CN': readonly string[]};
    nativeToken?: string; nativeAuthorized?: boolean; nativeUnavailable?: boolean; pluginSource?: string; version?: string;
    supportsRestricted?: boolean; restrictedAuthorized?: boolean; loopbackUDP?: number;
    onRestricted?: (token: string) => void;
    onAccess?: (token: string, allow: boolean) => void;
    repository?: string; safeMode?: boolean; cleanupPending?: boolean;
    onRemove?: (token: string) => void;
    onConfigure?: () => void;
    crashPaused?: boolean; pauseFailed?: boolean;
    onIntegrity?: (token: string) => Promise<string>;
    loading?: boolean; error?: string; problem?: ProblemView;
    onCommand?: (command: PluginCardCommand) => void;
    onCopyDiagnostic?: (text: string) => void;
  };
  let {crashPaused, pauseFailed, onIntegrity, safeMode, cleanupPending, supportsRestricted, restrictedAuthorized, loopbackUDP, onRestricted, onConfigure,
    nativeToken, nativeAuthorized, nativeUnavailable, pluginSource, version, onAccess, onRemove, repository,
    id, name, description, enabled, active = false, state: lifecycle = '', capabilities = [], frameRate = 0,
    deviceStatus, troubleshooting, restartCount = 0, loading = false, error, problem, onCommand, onCopyDiagnostic}: Props = $props();
  let removing = $state(false)
  let checking = $state(false)
  let report = $state<{token?: string; code: string} | null>(null)

  async function verify(token: string) {
    if (checking || !onIntegrity) return
    checking = true
    report = null
    try {
      const code = await onIntegrity(token)
      report = {token: nativeToken, code: code === 'verified' && pluginSource !== 'local' ? 'authorized' : code}
    } catch {
      report = {token, code:'failed'}
    } finally {
      checking = false
    }
  }
  const titleId = $props.id();
  const pendingId = `${titleId}-pending`;
  let running = $derived(enabled && lifecycle === 'running')
  let deviceUnavailable = $derived(running && (deviceStatus?.state === 'error' || deviceStatus?.state === 'disconnected'));
  let deviceLabel = $derived(deviceStatus ? (copy.state.device[deviceStatus.state as keyof typeof copy.state.device] ?? deviceStatus.state) : '');
  let deviceMessage = $derived(deviceStatus?.message || copy.pluginCard.noTrackingData);
  let expanded = $state(false)
  let source = $derived(repository || (pluginSource === 'local' ? copy.pluginCard.local : pluginSource === 'dev' ? copy.pluginCard.dev : copy.pluginCard.builtin))
  let showStatus = $derived(!deviceUnavailable && !cleanupPending && !crashPaused && !nativeUnavailable && (!nativeToken || nativeAuthorized || restrictedAuthorized))
  let showLifecycle = $derived(showStatus && !active && !(running && deviceLabel))
  let details = $derived([
    {label: 'ID', value: id},
    ...(pluginSource || repository || version ? [{label: copy.pluginCard.origin, value: [pluginSource || repository ? source : '', version].filter(Boolean).join(' · ')}] : []),
    ...(!showLifecycle ? [{label: copy.pluginCard.lifecycle, value: localizedState(copy.state.plugin, lifecycle)}] : []),
    {label: copy.pluginCard.restarts, value: String(restartCount)},
  ])
</script>

<article id={`${titleId}-card`} class="surface-card flex min-w-0 flex-col gap-3 [overflow-wrap:anywhere]" aria-labelledby={titleId} tabindex="-1">
  <header class="flex min-w-0 items-start justify-between gap-3">
    <div class="min-w-0">
      <h2 class="text-lg font-bold text-text" id={titleId}>{name}</h2>
      <div class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-text-muted" aria-label={copy.pluginCard.capabilities(name)}>
        {#each capabilities as capability (capability)}
          {@const key = capability.toLowerCase()}
          <span class="inline-flex min-w-0 items-center gap-1">
            <PluginCapabilityIcon capability={key} size={15} />
            {Object.hasOwn(copy.pluginCard.tracking, key) ? copy.pluginCard.tracking[key as keyof typeof copy.pluginCard.tracking] : capability}
          </span>
        {/each}
      </div>
    </div>
    <div class="flex items-center gap-2">
      {#if safeMode && enabled && onCommand}
        <Button tone="secondary" label={copy.text.disablePlugin(name)} disabled={loading} onclick={() => onCommand?.({pluginId:id, enabled:false})} />
      {:else if safeMode || cleanupPending || (nativeToken && !nativeAuthorized && !restrictedAuthorized && !enabled)}
        <Badge label={copy.state.disabled} />
      {:else if onCommand}
        <Tooltip content={copy.pluginCard.enable(name)}>
          {#snippet trigger(props)}
            <Switch.Root
              {...props}
              bind:checked={() => enabled, (value) => onCommand?.({pluginId: id, enabled: value})}
              disabled={loading}
              aria-label={copy.pluginCard.enable(name)}
              aria-describedby={loading ? pendingId : undefined}
              class="focus-ring inline-flex h-6 w-11 shrink-0 items-center rounded-full border border-border bg-surface-raised p-0.5 transition-colors data-[state=checked]:border-accent data-[state=checked]:bg-accent disabled:cursor-not-allowed disabled:opacity-60"
            >
              <Switch.Thumb class="size-5 rounded-full bg-text transition-transform data-[state=checked]:translate-x-5" />
            </Switch.Root>
          {/snippet}
        </Tooltip>
        {#if loading}<span class="sr-only" id={pendingId}>{copy.pluginCard.pending}</span>{/if}
      {:else}
        <Badge label={enabled ? copy.state.enabled : copy.state.disabled} />
      {/if}
    </div>
  </header>
  {#if problem}
    <ProblemBanner title={problem.title} detail={problem.detail} tone={problem.tone} diagnosticCode={problem.code} {onCopyDiagnostic} />
  {:else if error}
    <ProblemBanner title={copy.pluginCard.error} detail={error} tone="warning" />
  {/if}
  {#if deviceUnavailable}
    <div class="flex items-center gap-3 rounded-lg bg-warning/10 px-3 py-2 text-warning">
      <Unplug size={18} class="shrink-0" aria-hidden="true" />
      <div class="min-w-0 flex-1 text-sm">
        <p class="font-semibold">{deviceLabel}</p>
        {#if deviceMessage !== deviceLabel}<p class="text-text-muted">{deviceMessage}</p>{/if}
      </div>
      {#if troubleshooting}<PluginTroubleshootingDialog {name} {troubleshooting} fallbackFocus={() => document.getElementById(`${titleId}-card`)} />{/if}
    </div>
  {:else if showStatus}
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg px-3 py-2 text-sm {lifecycle === 'crashed' ? 'bg-danger/10 text-danger' : 'bg-surface-raised'}">
      <span class="inline-flex items-center gap-2">
        {#if active}<Activity size={17} class="text-accent" aria-hidden="true" />
        {:else}<PlugZap size={17} class="text-text-muted" aria-hidden="true" />{/if}
        {running && deviceLabel ? deviceLabel : active ? copy.state.active : localizedState(copy.state.plugin, lifecycle)}
      </span>
      {#if active}<span class="font-semibold tabular-nums text-accent">{frameRate.toFixed(1)} FPS</span>
      {:else if running && deviceLabel}<span class="text-text-muted">{copy.state.inactive}</span>{/if}
    </div>
  {/if}
  {#if nativeToken && onAccess && (cleanupPending || crashPaused || (!nativeAuthorized && !restrictedAuthorized && (nativeUnavailable || !safeMode)))}
    {#key nativeToken}
      {@const token = nativeToken}
      <div class="flex flex-col gap-2 text-sm">
        {#if crashPaused && !cleanupPending}
          <p class="text-warning" role="status">{copy.pluginCard.crashPaused}</p>
          {#if pauseFailed}<p class="text-danger" role="alert">{copy.pluginCard.pauseFailed}</p>{/if}
        {/if}
        {#if cleanupPending}
          <p class="text-warning">{copy.pluginCard.cleanupPending}</p>
          <Button label={copy.pluginCard.retryCleanup} disabled={loading} onclick={() => onRemove?.(token)} />
        {:else if !nativeAuthorized && !restrictedAuthorized}
          {#if nativeUnavailable}
            <p class="text-warning">{pluginSource === 'local' ? copy.pluginCard.damaged : copy.pluginCard.unavailable}</p>
          {:else if !safeMode}
            {#if enabled && !crashPaused}<p class="text-warning">{copy.pluginCard.waiting}</p>{/if}
            <Dialog triggerLabel={copy.pluginCard.review} title={name} description={supportsRestricted ? copy.pluginCard.sandbox : copy.pluginCard.risk}>
              <p class="break-all text-sm">{source} · {id} · {version}</p>
              {#if supportsRestricted}
                {#if loopbackUDP}<p class="font-semibold">{copy.pluginCard.relay} · 127.0.0.1:{loopbackUDP}</p>{/if}
                <Button label={copy.pluginCard.allowRestricted} disabled={loading || !onRestricted} onclick={() => onRestricted?.(token)} />
                <details class="border-t border-border pt-3">
                  <summary class="focus-ring cursor-pointer text-sm">{copy.pluginCard.compatibility}</summary>
                  <p class="my-3 text-sm text-warning">{copy.pluginCard.risk}</p>
                  <Button label={copy.pluginCard.allow} tone="secondary" disabled={loading} onclick={() => onAccess?.(token, true)} />
                </details>
              {:else}
                <Button label={copy.pluginCard.allow} disabled={loading} onclick={() => onAccess?.(token, true)} />
              {/if}
            </Dialog>
          {/if}
        {/if}
      </div>
    {/key}
  {/if}
  <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-2 text-sm">
    <button type="button" class="focus-ring inline-flex min-h-8 items-center gap-1 rounded-md text-text-muted hover:text-text"
      aria-expanded={expanded} onclick={() => expanded = !expanded}>
      <ChevronDown size={16} aria-hidden="true" class={expanded ? 'rotate-180' : ''} />
      {copy.pluginCard.manage}
    </button>
    {#if onConfigure && !cleanupPending}
      <button type="button" class="focus-ring inline-flex min-h-8 items-center gap-1 rounded-md font-semibold text-accent hover:underline disabled:opacity-60" disabled={loading} onclick={onConfigure}>
        <Settings2 size={16} aria-hidden="true" />{copy.pluginCard.configure}
      </button>
    {/if}
  </div>
  {#if expanded}
    <div class="flex min-w-0 flex-col gap-3 text-sm">
      {#if description}<p class="text-text-muted">{description}</p>{/if}
      <DetailList items={details} />
      {#if nativeToken && onAccess && !cleanupPending}
        {#key nativeToken}
          {@const token = nativeToken}
          {#if nativeAuthorized || restrictedAuthorized}
            <span>{restrictedAuthorized ? copy.pluginCard.restricted : copy.pluginCard.native}</span>
            {#if restrictedAuthorized && loopbackUDP}<span>{copy.pluginCard.relay} · 127.0.0.1:{loopbackUDP}</span>{/if}
          {/if}
          {#if onIntegrity}
            <Button label={copy.pluginCard.checkIntegrity} tone="secondary" loading={checking} disabled={loading} onclick={() => verify(token)} />
            {#if report && report.token === token}
              {@const labels = copy.pluginCard.integrity}
              <p role="status" class={['verified','authorized','unchanged'].includes(report.code) ? 'text-accent' : 'text-warning'}>
                {labels[report.code as keyof typeof labels] ?? labels.failed}
              </p>
            {/if}
          {/if}
          <div class="flex flex-wrap gap-2 empty:hidden">
            {#if nativeAuthorized || restrictedAuthorized}
              <Button label={copy.pluginCard.revoke} tone="secondary" class="text-danger" disabled={loading} onclick={() => onAccess?.(token, false)} />
            {/if}
            {#if pluginSource === 'local' && onRemove}
              <Dialog bind:open={removing} triggerLabel={copy.pluginCard.uninstall} title={copy.pluginCard.uninstall} description={copy.pluginCard.removeNote}>
                <p class="break-all">{name} · {id} · {version}</p>
                <Button label={copy.pluginCard.remove} tone="danger" disabled={loading} onclick={() => { removing = false; onRemove?.(token) }} />
              </Dialog>
            {/if}
          </div>
        {/key}
      {/if}
    </div>
  {/if}
</article>
