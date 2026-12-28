<script lang="ts">
  import {Activity, Eye, ScanFace, Smile} from 'lucide-svelte'

  let {capability, size = 17}: {capability: string; size?: number} = $props()
  const Icon = $derived(capability === 'eye' ? Eye
    : capability === 'expression' ? ScanFace
    : capability === 'lip' ? Smile : Activity)
</script>

<Icon {size} aria-hidden="true" class="shrink-0" />
