<script lang="ts">
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import Disclosure from "../kitbash/svelte/Disclosure.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import { CheckOutput, type CheckResult, type Goal } from "../lib/api";
  import { lastLines, type Look } from "../lib/build";
  import { messageOf } from "../lib/errors";

  interface Props {
    projectId: string;
    buildId: string;
    round: number;
    goal: Goal;
    result: CheckResult | undefined;
    look: Look;
    /** Failed goals open by themselves in the newest round. */
    newest: boolean;
  }
  let { projectId, buildId, round, goal, result, look, newest }: Props = $props();

  let chosen = $state<boolean>();
  const open = $derived(chosen ?? (newest && result !== undefined && !result.passed));
  let output = $state<{ text: string; cut: boolean }>();
  let error = $state("");
  let asked = false;

  $effect(() => {
    if (!open || !result || asked) return;
    asked = true;
    void load();
  });

  async function load() {
    try {
      output = lastLines(await CheckOutput(projectId, buildId, round, goal.id));
    } catch (e) {
      error = messageOf(e);
    }
  }
</script>

<Disclosure {open} onOpenChange={(next) => (chosen = next)}>
  {#snippet summary()}
    <span class="flex items-center gap-3">
      <span class="min-w-0 flex-1 truncate">{goal.title}</span>
      <StatusLamp size="sm" status={look.status} label={look.label} />
    </span>
  {/snippet}
  <div class="flex flex-col gap-2">
    <CodeBlock code={goal.check} label="Check command" wrap />
    {#if error}
      <p class="text-sm text-fail">{error}</p>
    {:else if output}
      {#if output.cut}<p class="text-xs text-ink-3">Only the end of the output is shown.</p>{/if}
      <div class="max-h-80 overflow-y-auto">
        <CodeBlock code={output.text || "(no output)"} label="Output of the check" wrap />
      </div>
    {/if}
  </div>
</Disclosure>
