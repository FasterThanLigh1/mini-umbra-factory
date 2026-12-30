<script lang="ts">
  import { Kind } from "../../bindings/umbra-factory/internal/factory/models";
  import { State as Approval } from "../../bindings/umbra-factory/internal/goals/models";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Select from "../kitbash/svelte/Select.svelte";
  import {
    ActiveOperations,
    BuildLog,
    ListBuilds,
    PreviewBuild,
    ReviewSpec,
    StartBuild,
    StopOperation,
    type BuildRecord,
    type BuildStart,
    type LogEntry,
    type Review,
  } from "../lib/api";
  import { buildLook, dateAndTime, shortCommit } from "../lib/build";
  import { messageOf } from "../lib/errors";
  import { watchProject } from "../lib/watch";
  import BuildDetails from "./BuildDetails.svelte";

  interface Props {
    projectId: string;
    onOpenSpec: () => void;
    onOpenGit: () => void;
  }
  let { projectId, onOpenSpec, onOpenGit }: Props = $props();

  let loaded = $state(false);
  let builds = $state.raw<BuildRecord[]>([]);
  let building = $state(false);
  let start = $state.raw<BuildStart>();
  let review = $state.raw<Review>();
  let log = $state.raw<{ build: string; entries: LogEntry[] }>({ build: "", entries: [] });
  /** Empty for the newest build. */
  let selected = $state("");
  let pending = $state(false);
  let stopping = $state(false);
  let loadError = $state("");
  let error = $state("");

  const shown = $derived(builds.find((build) => build.id === selected) ?? builds[0]);

  const refresh = watchProject(() => projectId, load, (message) => (error = message));

  async function load() {
    try {
      const [snapshot, list] = await Promise.all([ActiveOperations(), ListBuilds(projectId)]);
      builds = list ?? [];
      building = (snapshot.active ?? []).some((o) => o.project === projectId && o.kind === Kind.Build);
      if (!building) {
        stopping = false;
        [start, review] = await Promise.all([PreviewBuild(projectId), ReviewSpec(projectId)]);
      }
      await loadLog();
      loadError = "";
    } catch (e) {
      loadError = messageOf(e);
    }
    loaded = true;
  }

  async function loadLog() {
    if (!shown) return;
    const id = shown.id;
    const known = log.build === id ? log.entries : [];
    const more = (await BuildLog(projectId, id, known.length)) ?? [];
    if (log.build !== id || more.length) log = { build: id, entries: [...known, ...more] };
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

  const begin = () =>
    act(async () => {
      await StartBuild(projectId);
      selected = "";
      building = true;
    });

  const stop = () =>
    act(async () => {
      await StopOperation(projectId);
      stopping = true;
    });
</script>

<!-- The padding keeps the glow of a running lamp inside the scrolling area. -->
<div class="flex flex-col gap-4 p-1">
  {#if loadError}
    <Callout status="failed" title="The builds cannot be read" detail={loadError} class="whitespace-pre-line">
      <Button size="sm" onclick={refresh}>Try again</Button>
    </Callout>
  {/if}
  {#if error}
    <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
  {/if}

  {#if building}
    <div class="flex items-center gap-3">
      <p class="flex-1 text-sm text-ink-2">Do not edit the project while it is being built. Edits would be committed too.</p>
      <Button variant="danger" size="sm" pending={pending || stopping} onclick={stop}>Stop</Button>
    </div>
  {:else if review && review.state !== Approval.Approved}
    <Callout
      status="blocked"
      title={review.state === Approval.Changed
        ? "The spec or goals changed after you approved them"
        : "The spec and goals are not approved yet"}
      detail="A build works towards the goals you approved."
    >
      <Button size="sm" onclick={onOpenSpec}>Open the spec</Button>
    </Callout>
  {:else if start?.problem}
    <Callout
      status="blocked"
      title={start.problem}
      detail={start.changes?.length
        ? `A build commits everything in the project, so these files would end up in its commits. Commit them, delete them or add them to .gitignore first.\n\n${start.changes.join("\n")}`
        : undefined}
      class="whitespace-pre-line"
    >
      <Button size="sm" onclick={refresh}>Check again</Button>
    </Callout>
  {:else if start}
    <div class="flex items-center gap-3">
      <p class="flex-1 text-sm text-ink-2">
        Starts a new branch from <span class="num">{start.branch || "the commit"}</span> at
        <span class="num">{shortCommit(start.commit)}</span>. Do not edit the project while it is being built.
      </p>
      <Button variant="primary" size="sm" {pending} onclick={begin}>Start build</Button>
    </div>
  {/if}

  {#if shown}
    {#if builds.length > 1}
      <Field label="Build">
        <Select
          value={shown.id}
          onchange={(event) => {
            selected = event.currentTarget.value;
            void refresh();
          }}
        >
          {#each builds as build (build.id)}
            <option value={build.id}>
              {build.branch ? dateAndTime(build.started) : build.id}: {buildLook(build).label}
            </option>
          {/each}
        </Select>
      </Field>
    {/if}
    {#key shown.id}
      <BuildDetails
        {projectId}
        build={shown}
        log={log.build === shown.id ? log.entries : []}
        onOpenGit={shown === builds[0] ? onOpenGit : undefined}
      />
    {/key}
  {:else if loaded && !loadError}
    <p class="text-sm text-ink-3">No builds yet.</p>
  {/if}
</div>
