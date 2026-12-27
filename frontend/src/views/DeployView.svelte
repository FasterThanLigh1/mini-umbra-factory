<script lang="ts">
  import { Kind } from "../../bindings/umbra-factory/internal/factory/models";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import CodeBlock from "../kitbash/svelte/CodeBlock.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Panel from "../kitbash/svelte/Panel.svelte";
  import Select from "../kitbash/svelte/Select.svelte";
  import {
    ActiveOperations,
    DeployLog,
    ListDeploys,
    PreviewDeploy,
    StartDeploy,
    StopOperation,
    type DeployLogEntry,
    type DeployPlan,
    type DeployRecord,
    type Project,
  } from "../lib/api";
  import { dateAndTime, shortCommit } from "../lib/build";
  import { deployLook } from "../lib/deploy";
  import { draftKey, drafts, isDirty } from "../lib/drafts.svelte";
  import { messageOf } from "../lib/errors";
  import { watchProject } from "../lib/watch";
  import DeployDetails from "./DeployDetails.svelte";

  interface Props {
    project: Project;
    onOpenBuild: () => void;
    onEdit: () => void;
  }
  let { project, onOpenBuild, onEdit }: Props = $props();

  let deploys = $state.raw<DeployRecord[]>([]);
  /** What is active in this project, or empty. */
  let active = $state("");
  let plan = $state.raw<DeployPlan>();
  /** The plan was replaced while the user could be reading it. */
  let changed = $state(false);
  let log = $state.raw<{ deploy: string; entries: DeployLogEntry[] }>({ deploy: "", entries: [] });
  /** Empty for the newest deploy. */
  let selected = $state("");
  let pending = $state(false);
  let stopping = $state(false);
  let loadError = $state("");
  let error = $state("");

  const deploying = $derived(active === Kind.Deploy);
  const shown = $derived(deploys.find((deploy) => deploy.id === selected) ?? deploys[0]);
  const unsaved = $derived(isDirty(drafts[draftKey(project.id, "deploy.md")]));

  const refresh = watchProject(() => project.id, load, (message) => (error = message));

  async function load() {
    try {
      const [snapshot, list] = await Promise.all([ActiveOperations(), ListDeploys(project.id)]);
      deploys = list ?? [];
      active = (snapshot.active ?? []).find((o) => o.project === project.id)?.kind ?? "";
      if (!deploying) {
        stopping = false;
        show(await PreviewDeploy(project.id));
      }
      await loadLog();
      loadError = "";
    } catch (e) {
      loadError = messageOf(e);
    }
  }

  function show(next: DeployPlan) {
    if (plan && !plan.problem && (plan.instructions.hash !== next.instructions.hash || plan.commit !== next.commit)) {
      changed = true;
    }
    plan = next;
  }

  async function loadLog() {
    if (!shown) return;
    const id = shown.id;
    const known = log.deploy === id ? log.entries : [];
    const more = (await DeployLog(project.id, id, known.length)) ?? [];
    if (log.deploy !== id || more.length) log = { deploy: id, entries: [...known, ...more] };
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
    refresh();
  }

  const approve = (seen: DeployPlan) =>
    act(async () => {
      await StartDeploy(project.id, seen.instructions.hash, seen.commit);
      selected = "";
      changed = false;
      active = Kind.Deploy;
    });

  const stop = () =>
    act(async () => {
      await StopOperation(project.id);
      stopping = true;
    });
</script>

<div class="flex flex-col gap-4 p-1">
  {#if loadError}
    <Callout status="failed" title="The deploys cannot be read" detail={loadError} class="whitespace-pre-line">
      <Button size="sm" onclick={refresh}>Try again</Button>
    </Callout>
  {/if}
  {#if error}
    <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
  {/if}

  {#if deploying}
    <div class="flex items-center gap-3">
      <p class="flex-1 text-sm text-ink-2">Stopping can leave the deploy partly complete.</p>
      <Button variant="danger" size="sm" pending={pending || stopping} onclick={stop}>Stop</Button>
    </div>
  {:else if plan?.problem}
    <Callout
      status="blocked"
      title={plan.problem}
      detail={plan.changes?.length
        ? `Only the exact commit that passed every goal can be deployed. Delete these files or add them to .git/info/exclude. If you want to keep the changes, commit them and build again.\n\n${plan.changes.join("\n")}`
        : "Only the exact commit that passed every goal can be deployed."}
      class="whitespace-pre-line"
    >
      <Button size="sm" onclick={refresh}>Check again</Button>
      <Button size="sm" onclick={onOpenBuild}>Open the build</Button>
    </Callout>
  {:else if plan}
    {const seen = $derived(plan)}
    {#if changed && !error}
      <Callout
        status="blocked"
        title="This changed while you were looking at it"
        detail="Read the instructions and check the commit again before you approve."
      />
    {/if}
    {#if unsaved}
      <Callout
        status="blocked"
        title="deploy.md has unsaved edits"
        detail="The saved file is shown here, and only that would run."
      />
    {/if}
    <Panel title="What will run">
      <div class="flex flex-col gap-3">
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt class="text-ink-3">Project</dt>
          <dd class="min-w-0 break-words">{project.name} <span class="num text-xs text-ink-3">{project.path}</span></dd>
          <dt class="text-ink-3">Branch</dt>
          <dd class="num min-w-0 break-words">{seen.branch || "none, a commit is checked out"}</dd>
          <dt class="text-ink-3">Commit</dt>
          <dd class="num min-w-0 break-words">{seen.commit}</dd>
        </dl>
        <CodeBlock code={seen.instructions.text} label="Deploy instructions" wrap />
        <div class="flex items-center gap-3">
          <p class="flex-1 text-sm text-ink-2">
            {active
              ? "You can approve when the current operation ends."
              : "The agent follows these instructions once. Unlike a build, it is able to push."}
          </p>
          <Button variant="ghost" size="sm" onclick={onEdit}>Edit deploy.md</Button>
          <Button variant="primary" size="sm" disabled={active !== ""} {pending} onclick={() => approve(seen)}>
            Approve and deploy
          </Button>
        </div>
      </div>
    </Panel>
  {/if}

  {#if shown}
    {#if deploys.length > 1}
      <Field label="Deploy">
        <Select
          value={shown.id}
          onchange={(event) => {
            selected = event.currentTarget.value;
            refresh();
          }}
        >
          {#each deploys as deploy (deploy.id)}
            <option value={deploy.id}>
              {deploy.commit ? `${dateAndTime(deploy.approved)}, ${shortCommit(deploy.commit)}` : deploy.id}: {deployLook(
                deploy,
              ).label}
            </option>
          {/each}
        </Select>
      </Field>
    {/if}
    {#key shown.id}
      <DeployDetails projectId={project.id} deploy={shown} log={log.deploy === shown.id ? log.entries : []} />
    {/key}
  {/if}
</div>
