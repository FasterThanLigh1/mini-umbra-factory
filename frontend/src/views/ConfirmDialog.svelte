<script lang="ts">
  import type { Snippet } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Dialog from "../kitbash/svelte/Dialog.svelte";
  import { messageOf } from "../lib/errors";

  interface Props {
    title: string;
    action: string;
    variant?: "primary" | "danger";
    onClose: () => void;
    /** Does the work. An error is shown in the dialog, which stays open. */
    onConfirm: () => Promise<void>;
    children: Snippet;
  }
  let { title, action, variant = "primary", onClose, onConfirm, children }: Props = $props();

  let working = $state(false);
  let error = $state("");

  async function confirm() {
    working = true;
    error = "";
    try {
      await onConfirm();
    } catch (e) {
      error = messageOf(e);
    } finally {
      working = false;
    }
  }
</script>

<Dialog open {title} {onClose}>
  <div class="flex flex-col gap-3">
    {@render children()}
    {#if error}<Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />{/if}
  </div>
  {#snippet footer()}
    <Button onclick={onClose}>Cancel</Button>
    <Button {variant} pending={working} onclick={confirm}>{action}</Button>
  {/snippet}
</Dialog>
