<script lang="ts">
  import { untrack } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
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

  const files = [
    { name: "plan.md", hint: "Instructions for the spec chat." },
    { name: "spec.md", hint: "The idea, technology, technique and output. Written in the spec chat." },
    { name: "goals.json", hint: "The goals and their check commands. Written in the spec chat." },
    { name: "build.md", hint: "Instructions for each build attempt." },
    { name: "deploy.md", hint: "Instructions for the deploy, which runs only after you approve it." },
  ];
</script>

{#snippet step(id: StepTab, label: string)}
  <Tab {id}>{label}<WaitingBadge count={waitingCount([status], id)} /></Tab>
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
        {#each files as { name } (name)}
          <Tab id={name}>
            {name}{#if isDirty(drafts[draftKey(project.id, name)])}<span aria-hidden="true"> •</span><span
                class="sr-only">, unsaved</span
              >{/if}
          </Tab>
          {#if name === "plan.md"}{@render step("spec", "Spec")}{/if}
          {#if name === "build.md"}{@render step("build", "Build")}{/if}
          {#if name === "deploy.md"}{@render step("deploy", "Deploy")}{@render step("git", "Git")}{/if}
        {/each}
        <Tab id="chat">Chat</Tab>
      </TabList>
      {#each files as { name, hint } (name)}
        <TabPanel id={name} class="flex min-h-0 flex-1 flex-col">
          <FileEditor projectId={project.id} {name} {hint} onSaved={onRefresh} />
        </TabPanel>
      {/each}
      <TabPanel id="spec" class="flex min-h-0 flex-1 flex-col">
        <SpecView projectId={project.id} onOpenBuild={() => (tab = "build")} onChanged={onRefresh} />
      </TabPanel>
      <TabPanel id="build" class="min-h-0 flex-1 overflow-y-auto">
        <BuildView projectId={project.id} onOpenSpec={() => (tab = "spec")} onOpenGit={() => (tab = "git")} />
      </TabPanel>
      <TabPanel id="deploy" class="min-h-0 flex-1 overflow-y-auto">
        <DeployView {project} onOpenBuild={() => (tab = "build")} onEdit={() => (tab = "deploy.md")} />
      </TabPanel>
      <TabPanel id="git" class="min-h-0 flex-1 overflow-y-auto">
        {#key settingsSaves}
          <GitView projectId={project.id} onOpenBuild={() => (tab = "build")} {onSettings} />
        {/key}
      </TabPanel>
      <TabPanel id="chat" class="flex min-h-0 flex-1 flex-col">
        <QuestionView projectId={project.id} />
      </TabPanel>
    </Tabs>
  {/if}
</div>
