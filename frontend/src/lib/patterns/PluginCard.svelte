<script lang="ts">
  import {Switch} from 'bits-ui';
  import {Badge, Button, Dialog, Tooltip} from '../components/ui/index.js';
  import {Inline} from '../components/layout/index.js';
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
	let deviceUnavailable = $derived(enabled && lifecycle === 'running' && (deviceStatus?.state === 'error' || deviceStatus?.state === 'disconnected'));
	let deviceLabel = $derived(deviceStatus ? (copy.state.device[deviceStatus.state as keyof typeof copy.state.device] ?? deviceStatus.state) : '');
	let deviceMessage = $derived(deviceStatus?.message || copy.pluginCard.noTrackingData);
  let details = $derived([
    {label: copy.pluginCard.lifecycle, value: localizedState(copy.state.plugin, lifecycle)},
	...(enabled && lifecycle === 'running' && deviceStatus ? [{label: copy.pluginCard.deviceStatus, value: deviceLabel}] : []),
    ...(active ? [{label: copy.pluginCard.frameRate, value: `${frameRate.toFixed(1)} FPS`}] : []),
    {label: copy.pluginCard.restarts, value: String(restartCount)},
  ]);
</script>

<article id={`${titleId}-card`} class="surface-card flex min-w-0 flex-col gap-4 self-start" aria-labelledby={titleId} tabindex="-1">
  <header class="flex min-w-0 items-start justify-between gap-3">
    <div class="min-w-0">
      <h2 class="min-w-0 break-words font-semibold text-text" id={titleId}>{name}</h2>
      <p class="min-w-0 break-all text-sm text-text-muted">{id}</p>
    </div>
    <div class="flex shrink-0 items-center gap-2">
	  {#if deviceUnavailable}<Badge label={deviceLabel} tone="warning" />{/if}
      <Badge label={active ? copy.state.active : copy.state.inactive} tone={active ? 'success' : 'neutral'} />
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
  {#if description}<p class="min-w-0 break-words text-sm text-text-muted">{description}</p>{/if}
  <div aria-label={copy.pluginCard.capabilities(name)}>
    <Inline gap="sm">{#each capabilities as capability (capability)}<Badge label={capability} />{/each}</Inline>
  </div>
  <DetailList items={details} />
  {#if onConfigure && !cleanupPending}
    <Button label={copy.pluginCard.configure} tone="secondary" disabled={loading} onclick={onConfigure} />
  {/if}
  {#if nativeToken && onAccess}
    {#key nativeToken}
      {@const token = nativeToken}
      {@const source = repository || (pluginSource === 'local' ? copy.pluginCard.local : pluginSource === 'dev' ? copy.pluginCard.dev : copy.pluginCard.builtin)}
      <div class="grid gap-2 border-t border-border pt-3 text-sm">
        <span class="break-all text-text-muted">{source} · {version}</span>
        {#if crashPaused && !cleanupPending}
          <p class="text-warning" role="status">{copy.pluginCard.crashPaused}</p>
          {#if pauseFailed}<p class="text-danger" role="alert">{copy.pluginCard.pauseFailed}</p>{/if}
        {/if}
        {#if onIntegrity && !cleanupPending}
          <Button label={copy.pluginCard.checkIntegrity} tone="secondary" loading={checking} disabled={loading} onclick={() => verify(token)} />
          {#if report && report.token === token}
            {@const labels = copy.pluginCard.integrity}
            <p role="status" class={['verified','authorized','unchanged'].includes(report.code) ? 'text-accent' : 'text-warning'}>
              {labels[report.code as keyof typeof labels] ?? labels.failed}
            </p>
          {/if}
        {/if}
        {#if cleanupPending}
          <p class="text-warning">{copy.pluginCard.cleanupPending}</p>
          <Button label={copy.pluginCard.retryCleanup} disabled={loading} onclick={() => onRemove?.(token)} />
        {:else if nativeAuthorized || restrictedAuthorized}
          <span>{restrictedAuthorized ? copy.pluginCard.restricted : copy.pluginCard.native}</span>
          {#if restrictedAuthorized && loopbackUDP}<span>{copy.pluginCard.relay} · 127.0.0.1:{loopbackUDP}</span>{/if}
          <Button label={copy.pluginCard.revoke} disabled={loading} onclick={() => onAccess?.(token, false)} />
        {:else if nativeUnavailable}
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
        {#if !cleanupPending && pluginSource === 'local' && onRemove}
          <Dialog bind:open={removing} triggerLabel={copy.pluginCard.uninstall} title={copy.pluginCard.uninstall} description={copy.pluginCard.removeNote}>
            <p class="break-all">{name} · {id} · {version}</p>
            <Button label={copy.pluginCard.remove} tone="danger" disabled={loading} onclick={() => { removing = false; onRemove?.(token) }} />
          </Dialog>
        {/if}
      </div>
    {/key}
  {/if}
  {#if problem}
    <ProblemBanner title={problem.title} detail={problem.detail} tone={problem.tone} diagnosticCode={problem.code} {onCopyDiagnostic} />
  {:else if error}
    <ProblemBanner title={copy.pluginCard.error} detail={error} tone="warning" />
  {/if}
	{#if deviceUnavailable}
	  <ProblemBanner title={deviceLabel} detail={deviceMessage} tone="warning">
	    {#snippet action()}
	      {#if troubleshooting}<PluginTroubleshootingDialog {name} {troubleshooting} fallbackFocus={() => document.getElementById(`${titleId}-card`)} />{/if}
	    {/snippet}
	  </ProblemBanner>
	{/if}
</article>
