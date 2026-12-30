<script lang="ts">
  import { Kind } from "../../bindings/umbra-factory/internal/factory/models";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import ExternalLink from "../kitbash/svelte/ExternalLink.svelte";
  import Panel from "../kitbash/svelte/Panel.svelte";
  import {
    ActiveOperations,
    LastPublish,
    openLink,
    PreviewPublish,
    StartPublish,
    StopOperation,
    type PublishPlan,
    type PublishResult,
  } from "../lib/api";
  import { dateAndTime, shortCommit } from "../lib/build";
  import { messageOf } from "../lib/errors";
  import { watchProject } from "../lib/watch";

  interface Props {
    projectId: string;
    onOpenBuild: () => void;
    onSettings: () => void;
  }
  let { projectId, onOpenBuild, onSettings }: Props = $props();

  /** What is active in this project, or empty. */
  let active = $state("");
  let plan = $state.raw<PublishPlan>();
  let last = $state.raw<PublishResult | null>(null);
  /** The plan was replaced while the user could be reading it. */
  let changed = $state(false);
  let pending = $state(false);
  let stopping = $state(false);
  let loadError = $state("");
  let error = $state("");

  const pushing = $derived(active === Kind.Publish);

  const refresh = watchProject(() => projectId, load, (message) => (error = message));

  async function load() {
    try {
      const [snapshot, result] = await Promise.all([ActiveOperations(), LastPublish(projectId)]);
      active = (snapshot.active ?? []).find((o) => o.project === projectId)?.kind ?? "";
      last = result;
      if (!pushing) {
        stopping = false;
        show(await PreviewPublish(projectId));
      }
      loadError = "";
    } catch (e) {
      loadError = messageOf(e);
    }
  }

  function show(next: PublishPlan) {
    if (plan && !plan.problem && JSON.stringify(plan) !== JSON.stringify(next)) changed = true;
    plan = next;
  }

  async function act(work: () => Promise<void>) {
    if (pending) return;
    pending = true;
    error = "";
    try {
      await work();
    } catch (e) {
      error = messageOf(e);
    } finally {
      pending = false;
    }
    void refresh();
  }

  const push = (seen: PublishPlan) =>
    act(async () => {
      await StartPublish(projectId, seen);
      changed = false;
      active = Kind.Publish;
    });

  const stop = () =>
    act(async () => {
      await StopOperation(projectId);
      stopping = true;
    });
</script>

{#snippet result(push: PublishResult)}
  {const what = $derived(`Commit ${shortCommit(push.commit)}, ${dateAndTime(push.time)}`)}
  {#if !push.pushed}
    <Callout
      live={false}
      status="failed"
      title="The last push to {push.pushBranch} failed"
      detail={`${push.error}\n\n${what}`}
      class="whitespace-pre-line"
    />
  {:else if push.url}
    <Callout
      live={false}
      status="done"
      title="Pushed to {push.pushBranch}, with a pull request into {push.mainBranch}"
      detail="{what}. Merge it on GitHub when you are happy with it."
    >
      <ExternalLink href={push.url} onOpen={openLink} />
    </Callout>
  {:else if push.pushBranch === push.mainBranch}
    <Callout live={false} status="done" title="Pushed to {push.pushBranch}" detail={what} />
  {:else}
    <Callout
      live={false}
      status="failed"
      title="Pushed to {push.pushBranch}, but the pull request was not opened"
      detail={`${push.error || "The app ended before that."}\n\n${what}. Push again to retry.`}
      class="whitespace-pre-line"
    />
  {/if}
{/snippet}

<div class="flex flex-col gap-4 p-1">
  {#if loadError}
    <Callout status="failed" title="The Git step cannot be read" detail={loadError} class="whitespace-pre-line">
      <Button size="sm" onclick={refresh}>Try again</Button>
    </Callout>
  {/if}
  {#if error}
    <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
  {/if}

  {#if pushing}
    <div class="flex items-center gap-3">
      <p class="flex-1 text-sm text-ink-2">Pushing to the remote…</p>
      <Button variant="danger" size="sm" pending={pending || stopping} onclick={stop}>Stop</Button>
    </div>
  {:else if plan?.problem}
    <Callout status="blocked" title={plan.problem} detail="Only the commit of a build that passed can be pushed, to the push branch in the project settings.">
      <Button size="sm" onclick={refresh}>Check again</Button>
      <Button size="sm" onclick={onOpenBuild}>Open the build</Button>
      <Button size="sm" onclick={onSettings}>Set the branches…</Button>
    </Callout>
  {:else if plan}
    {const seen = $derived(plan)}
    {#if changed && !error}
      <Callout
        status="blocked"
        title="This changed while you were looking at it"
        detail="Check the commit and the branches again before you push."
      />
    {/if}
    <Panel title="What will be pushed">
      <div class="flex flex-col gap-3">
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt class="text-ink-3">Commit</dt>
          <dd class="num min-w-0 break-words">{seen.commit}</dd>
          <dt class="text-ink-3">Remote</dt>
          <dd class="num min-w-0 break-words">{seen.remote}</dd>
          <dt class="text-ink-3">Push branch</dt>
          <dd class="num min-w-0 break-words">{seen.pushBranch}</dd>
          {#if seen.pullRequest}
            <dt class="text-ink-3">Pull request into</dt>
            <dd class="num min-w-0 break-words">{seen.mainBranch}</dd>
            <dt class="text-ink-3">Title</dt>
            <dd class="min-w-0 break-words">{seen.title}</dd>
          {/if}
        </dl>
        {#if seen.pullRequest}
          <CodeBlock code={seen.description} label="Description" wrap />
        {/if}
        <div class="flex items-center gap-3">
          <p class="flex-1 text-sm text-ink-2">
            {#if active}
              You can push when the current operation ends.
            {:else if seen.pullRequest}
              You merge the pull request yourself on GitHub. One that is already open is used again as it is.
            {:else}
              This goes straight to the main branch, without a pull request.
            {/if}
          </p>
          <Button variant="ghost" size="sm" onclick={onSettings}>Change branches…</Button>
          <Button variant="primary" size="sm" disabled={active !== ""} {pending} onclick={() => push(seen)}>
            {seen.pullRequest ? "Push and open pull request" : `Push to ${seen.pushBranch}`}
          </Button>
        </div>
      </div>
    </Panel>
  {/if}

  {#if last && !pushing}{@render result(last)}{/if}
</div>
