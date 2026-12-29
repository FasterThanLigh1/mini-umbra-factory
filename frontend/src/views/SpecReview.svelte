<script lang="ts">
  import { State as Approval } from "../../bindings/umbra-factory/internal/goals/models";
  import { formatDuration } from "../kitbash/core/format";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import Diff from "../kitbash/svelte/Diff.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import type { Review } from "../lib/api";

  interface Props {
    review: Review;
    replying: boolean;
    /** Something is active in this project, so nothing can be decided now. */
    busy: boolean;
    pending: boolean;
    onApprove: () => void;
    onRestore: () => void;
    onFix: () => void;
    onOpenBuild: () => void;
  }
  let { review, replying, busy, pending, onApprove, onRestore, onFix, onOpenBuild }: Props = $props();

  const written = $derived(review.spec.exists || review.goals.exists);
  const goals = $derived(review.list ?? []);
</script>

<div class="flex min-h-0 flex-1 flex-col gap-3">
  <div class="flex min-h-8 shrink-0 items-center gap-3 px-1">
    <div class="flex-1">
      {#if review.state === Approval.Approved}
        <StatusLamp status="done" label="Approved" />
      {:else if review.state === Approval.Changed}
        <StatusLamp status="blocked" label="Changed since you approved" />
      {:else if written && !review.problem}
        <StatusLamp status="blocked" label="Waiting for your approval" />
      {:else}
        <StatusLamp status="idle" label="Not ready to approve" />
      {/if}
    </div>
    {#if review.state === Approval.Approved}
      <Button size="sm" onclick={onOpenBuild}>Open the build</Button>
    {/if}
    {#if review.state === Approval.Changed}
      <Button size="sm" disabled={busy} onclick={onRestore}>Restore…</Button>
    {/if}
    {#if review.state !== Approval.Approved && !review.problem}
      <Button variant="primary" size="sm" disabled={busy} {pending} onclick={onApprove}>Approve</Button>
    {/if}
  </div>

  <!-- The column is a separate element, because a scroller that is a flex column would shrink the code blocks. -->
  <div class="min-h-0 flex-1 overflow-y-auto p-1">
    <div class="flex flex-col gap-4">
      {#if replying}
        <p class="text-sm text-ink-3">The agent may still be changing these files.</p>
      {:else if !written}
        <p class="text-sm text-ink-3">The agent writes spec.md and goals.json when the idea is clear.</p>
      {:else if review.problem}
        <Callout
          status="blocked"
          title="This cannot be approved yet"
          detail={review.problem}
          class="whitespace-pre-line"
        >
          <Button size="sm" disabled={busy} {pending} onclick={onFix}>Ask the agent to fix it</Button>
        </Callout>
      {/if}

      {#if review.state === Approval.Changed}
        {#if review.spec.text !== review.approvedSpec}
          <Diff path="spec.md" oldText={review.approvedSpec} newText={review.spec.text} />
        {/if}
        {#if review.goals.text !== review.approvedGoals}
          <Diff path="goals.json" oldText={review.approvedGoals} newText={review.goals.text} />
        {/if}
      {/if}

      {#if goals.length}
        <div class="flex flex-col gap-3">
          <h3 class="label text-ink-3">Goals</h3>
          <p class="text-sm text-ink-2">
            A build repeats until these commands succeed. They run on this Mac with your user account.
          </p>
          {#each goals as goal (goal.id)}
            <div class="flex flex-col gap-1">
              <CodeBlock code={goal.check} title={goal.title} wrap />
              {#if goal.timeoutSeconds}
                <p class="text-xs text-ink-3">Time limit {formatDuration(goal.timeoutSeconds)}</p>
              {/if}
            </div>
          {/each}
        </div>
      {:else if review.goals.exists}
        <CodeBlock code={review.goals.text} title="goals.json" wrap />
      {/if}
      {#if review.spec.exists}
        <CodeBlock code={review.spec.text} title="spec.md" wrap />
      {/if}
    </div>
  </div>
</div>
