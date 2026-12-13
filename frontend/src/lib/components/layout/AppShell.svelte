<script lang="ts">
  import type {Snippet} from 'svelte';
  import {copy} from '../../../copy/index.svelte.js';

  import NavigationItems from './NavigationItems.svelte';
  import type {NavigationItem, PageId} from './NavigationItems.svelte';

  type Props = {
    navigation: NavigationItem[];
    activePage: PageId;
    onNavigate: (page: PageId) => void;
    content: Snippet;
    class?: string;
  };

  let {navigation, activePage, onNavigate, content, class: className = ''}: Props = $props();
</script>

<div
  data-testid="app-shell"
  class={`grid h-dvh min-w-0 grid-rows-[auto_minmax(0,1fr)] ${className}`}
>
  <nav class="min-w-0 overflow-x-auto border-b border-border bg-surface" aria-label={copy.text.mainNavigation}>
    <NavigationItems items={navigation} {activePage} {onNavigate} />
  </nav>
  {#key activePage}
    <div class="h-full min-h-0 min-w-0 overflow-y-auto p-3 [scrollbar-gutter:stable]">{@render content()}</div>
  {/key}
</div>
