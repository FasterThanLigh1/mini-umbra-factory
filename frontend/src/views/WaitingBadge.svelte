<script lang="ts">
  import Badge from "../kitbash/svelte/Badge.svelte";

  let { count }: { count: number } = $props();
</script>

{#if count > 0}
  <Badge tone="warn" variant="solid" class="ml-1.5 shrink-0">{count}<span class="sr-only">{" waiting for you"}</span></Badge>
{/if}
