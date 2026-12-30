<script lang="ts">
  import { State } from "../../bindings/umbra-factory/internal/build/models";
  import { formatDuration } from "../kitbash/core/format";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import Disclosure from "../kitbash/svelte/Disclosure.svelte";
  import LogStream from "../kitbash/svelte/LogStream.svelte";
  import Panel from "../kitbash/svelte/Panel.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import type { BuildRecord, LogEntry } from "../lib/api";
  import { buildLook, dateAndTime, goalLook, logLines, roundsOf, secondsBetween, shortCommit } from "../lib/build";
  import CheckRow from "./CheckRow.svelte";

  interface Props {
    projectId: string;
    build: BuildRecord;
    log: LogEntry[];
    /** Only for the latest build, as no other one can be pushed. */
    onOpenGit?: () => void;
  }
  let { projectId, build, log, onOpenGit }: Props = $props();

  const look = $derived(buildLook(build));
  const running = $derived(build.state === State.Running);
  const goals = $derived(build.goals ?? []);
  const rounds = $derived(roundsOf(build));
  const cost = $derived((build.attempts ?? []).reduce((sum, attempt) => sum + attempt.costUsd, 0));
  const lines = $derived(logLines(log));

  // Follows the newest round until the user opens or closes one.
  let chosen = $state<number | null>();
  const openRound = $derived(chosen === undefined ? rounds[0].number : chosen);

  const merge = $derived(`${build.base ? `git switch ${build.base}\n` : ""}git merge ${build.branch}`);
</script>

<div class="flex flex-col gap-4">
  <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-ink-2">
    <StatusLamp status={look.status} label={look.label} />
    {#if build.branch}
      <span class="num text-xs">
        {build.branch}, from {build.base || "a commit"} at {shortCommit(build.baseCommit)}
      </span>
      <span>
        Started {dateAndTime(build.started)}{#if build.ended}, took {formatDuration(
            secondsBetween(build.started, build.ended),
          )}{/if}
      </span>
    {/if}
    {#if cost > 0}<span class="num">${cost.toFixed(2)}</span>{/if}
  </div>

  {#if build.state === State.Passed}
    <Callout
      live={false}
      status="done"
      title="Every goal passes"
      detail="{build.reason ? `${build.reason}. ` : ''}The build pushed and merged nothing. {onOpenGit ? 'Push the work in the Git tab, or merge the branch yourself:' : 'To take over the work, merge the branch:'}"
    >
      <CodeBlock code={merge} label="Merge command" copy />
      {#if onOpenGit}<Button size="sm" onclick={onOpenGit}>Open the Git tab</Button>{/if}
    </Callout>
  {:else if build.state === State.Stopped}
    <Callout
      live={false}
      status="failed"
      title="You stopped this build"
      detail="The unfinished work is committed on its branch."
    />
  {:else if build.state === State.Interrupted}
    <Callout
      live={false}
      status="failed"
      title="The app ended during this build"
      detail="The project may still be on the branch of the build, with work that is not committed."
    />
  {:else if !running}
    <Callout live={false} status="failed" title="The build failed" detail={build.reason} class="whitespace-pre-line" />
  {/if}

  {#if goals.length}
    <Panel title="Attempts">
      <div class="flex flex-col gap-2">
        {#each rounds as round (round.number)}
          {const newest = $derived(round === rounds[0])}
          {const passed = $derived(round.checks.filter((check) => check.passed).length)}
          <Disclosure
            open={openRound === round.number}
            onOpenChange={(open) => (chosen = open ? round.number : null)}
          >
            {#snippet summary()}
              <span class="flex items-center gap-3">
                <span class="flex-1">{round.number ? `Attempt ${round.number}` : "Before the first attempt"}</span>
                <span class="num text-xs text-ink-2">
                  {round.checks.length ? `${passed} of ${goals.length} goals pass` : "not checked"}
                </span>
              </span>
            {/snippet}
            <div class="flex flex-col gap-2">
              {#if round.attempt}
                <p class="text-sm text-ink-2">
                  {round.attempt.agent ? `Agent ${round.attempt.agent}` : "Agent working"}{#if round.attempt.ended},
                    {#if round.attempt.commit}commit <span class="num">{shortCommit(round.attempt.commit)}</span
                      >{:else}no changes committed{/if}{/if}
                </p>
                {#if round.attempt.summary}
                  <p class="text-sm whitespace-pre-line text-ink-3">{round.attempt.summary}</p>
                {/if}
              {/if}
              {#each goals as goal (goal.id)}
                <CheckRow
                  {projectId}
                  buildId={build.id}
                  round={round.number}
                  {goal}
                  result={round.checks.find((check) => check.goal === goal.id)}
                  look={goalLook(build, goal, round, newest)}
                  {newest}
                />
              {/each}
            </div>
          </Disclosure>
        {/each}
      </div>
    </Panel>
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
