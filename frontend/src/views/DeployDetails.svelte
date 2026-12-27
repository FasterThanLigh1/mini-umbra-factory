<script lang="ts">
  import { State } from "../../bindings/umbra-factory/internal/deploy/models";
  import { formatDuration } from "../kitbash/core/format";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import Disclosure from "../kitbash/svelte/Disclosure.svelte";
  import LogStream from "../kitbash/svelte/LogStream.svelte";
  import Panel from "../kitbash/svelte/Panel.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import { DeployInstructions, type DeployLogEntry, type DeployRecord } from "../lib/api";
  import { dateAndTime, logLines, secondsBetween, shortCommit } from "../lib/build";
  import { deployLook } from "../lib/deploy";
  import { messageOf } from "../lib/errors";

  interface Props {
    projectId: string;
    deploy: DeployRecord;
    log: DeployLogEntry[];
  }
  let { projectId, deploy, log }: Props = $props();

  const PARTLY = "It may be partly complete. Check the target before you deploy again.";

  const look = $derived(deployLook(deploy));
  const running = $derived(deploy.state === State.Running);
  const lines = $derived(logLines(log));

  let open = $state(false);
  let instructions = $state<string>();
  let error = $state("");

  async function toggle(next: boolean) {
    open = next;
    if (!next || instructions !== undefined) return;
    error = "";
    try {
      instructions = await DeployInstructions(projectId, deploy.id);
    } catch (e) {
      error = messageOf(e);
    }
  }
</script>

<div class="flex flex-col gap-4">
  <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-ink-2">
    <StatusLamp status={look.status} label={look.label} />
    {#if deploy.commit}
      <span class="num text-xs">{deploy.branch || "a commit"} at {shortCommit(deploy.commit)}</span>
      <span>
        Approved {dateAndTime(deploy.approved)}{#if deploy.ended}, took {formatDuration(
            secondsBetween(deploy.approved, deploy.ended),
          )}{/if}
      </span>
    {/if}
    {#if deploy.costUsd > 0}<span class="num">${deploy.costUsd.toFixed(2)}</span>{/if}
  </div>

  {#if deploy.state === State.Finished}
    <Callout
      live={false}
      status="done"
      title="The agent reports that it is finished"
      detail="The app did not verify this deploy. Check the result yourself."
    />
  {:else if deploy.state === State.Stopped}
    <Callout live={false} status="failed" title="You stopped this deploy" detail={PARTLY} />
  {:else if deploy.state === State.Interrupted}
    <Callout live={false} status="failed" title="The app ended during this deploy" detail={PARTLY} />
  {:else if !running}
    <Callout
      live={false}
      status="failed"
      title="The deploy failed"
      detail={[deploy.reason, PARTLY].filter(Boolean).join("\n")}
      class="whitespace-pre-line"
    />
  {/if}

  {#if deploy.summary}
    <Panel title="Last message of the agent">
      <p class="text-sm break-words whitespace-pre-line text-ink-2">{deploy.summary}</p>
    </Panel>
  {/if}

  {#if deploy.commit}
    <Disclosure summary="Approved instructions" {open} onOpenChange={toggle}>
      {#if error}
        <p class="text-sm text-fail">{error}</p>
      {:else if instructions !== undefined}
        <CodeBlock code={instructions} label="Approved instructions" wrap />
      {/if}
    </Disclosure>
  {/if}

  {#if lines.length || running}
    <Panel title="Log" flush>
      {#if lines.length < log.length}
        <p class="px-3 py-2 text-xs text-ink-3">The last {lines.length} of {log.length} entries.</p>
      {/if}
      <LogStream {lines} live={running} class="h-72" />
    </Panel>
  {/if}
</div>
