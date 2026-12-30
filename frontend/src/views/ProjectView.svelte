<script lang="ts">
  import { untrack } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Segmented from "../kitbash/svelte/Segmented.svelte";
  import Tab from "../kitbash/svelte/Tab.svelte";
  import TabList from "../kitbash/svelte/TabList.svelte";
  import TabPanel from "../kitbash/svelte/TabPanel.svelte";
  import Tabs from "../kitbash/svelte/Tabs.svelte";
  import type { ProjectStatus } from "../lib/api";
  import { draftKey, drafts, isDirty } from "../lib/drafts.svelte";
  import { waitingCount, type StepTab } from "../lib/project-state";
  import BuildView from "./BuildView.svelte";
  import DeployView from "./DeployView.svelte";
  import FileEditor from "./FileEditor.svelte";
  import GitView from "./GitView.svelte";
  import QuestionView from "./QuestionView.svelte";
  import SpecView from "./SpecView.svelte";
  import WaitingBadge from "./WaitingBadge.svelte";

  interface Props {
    status: ProjectStatus;
    /** The tab that is open at first. */
    start: StepTab;
    settingsSaves: number;
    onSettings: () => void;
    onRemove: () => void;
    onRefresh: () => void;
  }
  let { status, start, settingsSaves, onSettings, onRemove, onRefresh }: Props = $props();

  const project = $derived(status.project);

  let tab = $state<string>(untrack(() => start));

  interface StepFile {
    name: string;
    hint: string;
  }
  interface Step {
    id: StepTab;
    label: string;
    /** What the step itself is called next to its files. */
    main?: string;
    files: StepFile[];
  }
  const steps: Step[] = [
    {
      id: "spec",
      label: "Spec",
      main: "Chat and review",
      files: [
        { name: "plan.md", hint: "Instructions for the spec chat." },
        { name: "spec.md", hint: "The idea, technology, technique and output. Written in the spec chat." },
        { name: "goals.json", hint: "The goals and their check commands. Written in the spec chat." },
      ],
    },
    {
      id: "build",
      label: "Build",
      main: "Builds",
      files: [{ name: "build.md", hint: "Instructions for each build attempt." }],
    },
    {
      id: "deploy",
      label: "Deploy",
      main: "Deploys",
      files: [{ name: "deploy.md", hint: "Instructions for the deploy, which runs only after you approve it." }],
    },
    { id: "git", label: "Git", files: [] },
    { id: "chat", label: "Chat", files: [] },
  ];

  /** The file that is open in a step. Not set for the step itself. */
  let openFiles = $state<Partial<Record<StepTab, string>>>({});

  const unsaved = (name: string) => isDirty(drafts[draftKey(project.id, name)]);

  function open(step: StepTab, file?: string) {
    openFiles[step] = file;
    tab = step;
  }
</script>

{#snippet content(step: StepTab)}
  {#if step === "spec"}
    <SpecView projectId={project.id} onOpenBuild={() => open("build")} onChanged={onRefresh} />
  {:else if step === "chat"}
    <QuestionView projectId={project.id} />
  {:else}
    <div class="min-h-0 flex-1 overflow-y-auto">
      {#if step === "build"}
        <BuildView projectId={project.id} onOpenSpec={() => open("spec")} onOpenGit={() => open("git")} />
      {:else if step === "deploy"}
        <DeployView {project} onOpenBuild={() => open("build")} onEdit={() => open("deploy", "deploy.md")} />
      {:else}
        {#key settingsSaves}
          <GitView projectId={project.id} onOpenBuild={() => open("build")} {onSettings} />
        {/key}
      {/if}
    </div>
  {/if}
{/snippet}

<div class="flex min-h-0 min-w-0 flex-col gap-3 p-5">
  <header class="flex items-start gap-3">
    <div class="min-w-0 flex-1">
      <h2 class="truncate text-lg font-semibold">{project.name}</h2>
      <p class="num truncate text-xs text-ink-3" title={project.path}>{project.path}</p>
    </div>
    <Button variant="ghost" size="sm" onclick={onSettings}>Project settings…</Button>
    <Button variant="ghost" size="sm" onclick={onRemove}>Remove…</Button>
  </header>
  {#if project.missing}
    <Callout
      status="blocked"
      title="The project folder is missing"
      detail="It was moved or deleted. Put it back at the path above, or remove the project from the list."
    >
      <Button size="sm" onclick={onRefresh}>Check again</Button>
    </Callout>
  {:else}
    <Tabs bind:selected={tab} class="min-h-0 flex-1">
      <TabList label="Steps">
        {#each steps as { id, label, files } (id)}
          <Tab {id}>
            {label}{#if files.some(({ name }) => unsaved(name))}<span aria-hidden="true" class="ml-1">•</span><span class="sr-only"
                >, unsaved</span
              >{/if}<WaitingBadge count={waitingCount([status], id)} />
          </Tab>
        {/each}
      </TabList>
      {#each steps as { id, label, main, files } (id)}
        {const file = $derived(files.find(({ name }) => name === openFiles[id]))}
        <TabPanel {id} class="flex min-h-0 flex-1 flex-col gap-3">
          {#if main}
            <Segmented
              label="{label} views"
              name="{id}-view"
              size="sm"
              class="shrink-0 self-start"
              options={[
                { value: "", label: main },
                ...files.map(({ name }) => ({ value: name, label: unsaved(name) ? `${name} •` : name })),
              ]}
              bind:value={() => file?.name ?? "", (name) => (openFiles[id] = name)}
            />
          {/if}
          {#if file}
            {#key file.name}
              <FileEditor projectId={project.id} name={file.name} hint={file.hint} onSaved={onRefresh} />
            {/key}
          {:else}
            {@render content(id)}
          {/if}
        </TabPanel>
      {/each}
    </Tabs>
  {/if}
</div>
