<script lang="ts">
  import { onMount } from "svelte";
  import { EventType } from "../bindings/umbra-factory/internal/factory/models";
  import AppFrame from "./kitbash/svelte/AppFrame.svelte";
  import Button from "./kitbash/svelte/Button.svelte";
  import Callout from "./kitbash/svelte/Callout.svelte";
  import EmptyState from "./kitbash/svelte/EmptyState.svelte";
  import {
    AddProject,
    PickFolder,
    ProjectStatuses,
    RemoveProject,
    SetUnsaved,
    StartupWarnings,
    type AddResult,
    type Project,
    type ProjectStatus,
  } from "./lib/api";
  import { anyUnsaved, forgetDrafts, hasUnsaved } from "./lib/drafts.svelte";
  import { messageOf } from "./lib/errors";
  import { placeOf, type StepTab } from "./lib/project-state";
  import { watchFactory } from "./lib/watch";
  import ConfirmDialog from "./views/ConfirmDialog.svelte";
  import ControlRoom from "./views/ControlRoom.svelte";
  import NewProjectDialog from "./views/NewProjectDialog.svelte";
  import ProjectList from "./views/ProjectList.svelte";
  import ProjectSettingsDialog from "./views/ProjectSettingsDialog.svelte";
  import ProjectView from "./views/ProjectView.svelte";
  import SettingsDialog from "./views/SettingsDialog.svelte";

  type OpenDialog =
    | { kind: "new" }
    | { kind: "confirm-add"; path: string; need: AddResult["need"] }
    | { kind: "remove"; project: Project }
    | { kind: "settings" }
    | { kind: "project-settings"; project: Project };

  let statuses = $state<ProjectStatus[]>([]);
  let loaded = $state(false);
  /** The control room is on screen when no project is open. */
  let opened = $state<{ id: string; tab: StepTab }>();
  let dialog = $state<OpenDialog>();
  /** Counts saves of project settings, so that what depends on them loads again. */
  let settingsSaves = $state(0);
  let adding = $state(false);
  let error = $state("");
  let warnings = $state<string[]>([]);
  const unsaved = $derived(anyUnsaved());
  const selected = $derived(statuses.find(({ project }) => project.id === opened?.id));

  onMount(async () => {
    try {
      warnings = (await StartupWarnings()) ?? [];
    } catch (e) {
      error = messageOf(e);
    }
  });

  // The app asks before it quits with unsaved edits, and only the page knows about them.
  $effect(() => {
    SetUnsaved(unsaved).catch((e: unknown) => (error = messageOf(e)));
  });

  async function read() {
    try {
      statuses = (await ProjectStatuses()) ?? [];
      loaded = true;
    } catch (e) {
      error = messageOf(e);
    }
  }

  // One read at a time, so that an older answer never replaces a newer one.
  let reading = Promise.resolve();
  const refresh = () => (reading = reading.then(read));

  watchFactory(refresh, (event) => {
    // The view of an open project shows its own errors.
    if (event.type === EventType.Finished && event.error && event.project !== opened?.id) {
      const name = statuses.find(({ project }) => project.id === event.project)?.project.name ?? "A project";
      error = `${name}: ${event.error}`;
    }
    return event.type !== EventType.Output;
  });

  function show(id?: string) {
    const status = statuses.find(({ project }) => project.id === id);
    opened = status && { id: status.project.id, tab: placeOf(status).tab };
    void refresh();
  }

  async function open(project: Project) {
    dialog = undefined;
    error = "";
    await refresh();
    show(project.id);
  }

  async function addFolder() {
    if (adding) return;
    adding = true;
    error = "";
    try {
      const path = await PickFolder("Choose a project folder");
      if (!path) return;
      const result = await AddProject(path, false);
      if (result.project) await open(result.project);
      else dialog = { kind: "confirm-add", path, need: result.need };
    } catch (e) {
      error = messageOf(e);
    } finally {
      adding = false;
    }
  }

  async function confirmAdd(path: string) {
    const { project } = await AddProject(path, true);
    if (project) await open(project);
  }

  async function remove(project: Project) {
    await RemoveProject(project.id);
    forgetDrafts(project.id);
    dialog = undefined;
    if (opened?.id === project.id) opened = undefined;
    await refresh();
  }
</script>

<AppFrame scroll={false}>
  {#snippet bar()}
    <h1 class="label">Umbra Factory</h1>
    <Button variant="ghost" size="sm" class="ml-auto" onclick={() => (dialog = { kind: "settings" })}>Settings…</Button>
  {/snippet}
  {#snippet aside()}
    <ProjectList
      {statuses}
      selectedId={opened?.id}
      {adding}
      onSelect={(id) => {
        if (!id || id !== opened?.id) show(id);
      }}
      onNew={() => (dialog = { kind: "new" })}
      onAdd={addFolder}
    />
  {/snippet}
  <div class="flex min-h-0 flex-col">
    {#if warnings.length > 0}
      <Callout
        status="blocked"
        title="The factory started with a warning"
        detail={warnings.join("\n")}
        class="mx-5 mt-5 whitespace-pre-line"
      >
        <Button size="sm" onclick={() => (warnings = [])}>Dismiss</Button>
      </Callout>
    {/if}
    {#if error}
      <Callout status="failed" title="That did not work" detail={error} class="mx-5 mt-5 whitespace-pre-line">
        <Button size="sm" onclick={() => (error = "")}>Dismiss</Button>
      </Callout>
    {/if}
    {#if selected && opened}
      {const { project } = $derived(selected)}
      {#key project.id}
        <div class="grid min-h-0 flex-1">
          <ProjectView
            status={selected}
            start={opened.tab}
            {settingsSaves}
            onSettings={() => (dialog = { kind: "project-settings", project })}
            onRemove={() => (dialog = { kind: "remove", project })}
            onRefresh={refresh}
          />
        </div>
      {/key}
    {:else if loaded && statuses.length === 0}
      <EmptyState
        class="m-5 flex-1"
        title="No projects yet"
        detail="Create a new folder, or add one that you already have."
      >
        <Button variant="primary" onclick={() => (dialog = { kind: "new" })}>New project</Button>
        <Button pending={adding} onclick={addFolder}>Add folder</Button>
      </EmptyState>
    {:else if loaded}
      <ControlRoom {statuses} onOpen={show} onError={(message) => (error = message)} />
    {/if}
  </div>
</AppFrame>

{#if dialog?.kind === "new"}
  <NewProjectDialog onClose={() => (dialog = undefined)} onCreated={open} />
{:else if dialog?.kind === "confirm-add"}
  {const { path, need } = $derived(dialog)}
  <ConfirmDialog
    title="Commit the current files?"
    action={need === "repository" ? "Create repository and commit" : "Commit files"}
    onClose={() => (dialog = undefined)}
    onConfirm={() => confirmAdd(path)}
  >
    <p class="num break-all">{path}</p>
    <p>
      {need === "repository"
        ? "This folder has no Git repository. The factory needs one, with a first commit of the files that are there now."
        : "This Git repository has no commits. The factory needs a first commit of the files that are there now."}
    </p>
    <p>
      Every file that <code class="num">.gitignore</code> does not list is committed. Cancel first if the folder holds passwords,
      keys or large files that should stay out of Git.
    </p>
  </ConfirmDialog>
{:else if dialog?.kind === "settings"}
  <SettingsDialog onClose={() => (dialog = undefined)} />
{:else if dialog?.kind === "project-settings"}
  <ProjectSettingsDialog
    project={dialog.project}
    onClose={() => (dialog = undefined)}
    onSaved={() => (settingsSaves += 1)}
  />
{:else if dialog?.kind === "remove"}
  {const { project } = $derived(dialog)}
  <ConfirmDialog
    title="Remove {project.name}?"
    action="Remove from list"
    variant="danger"
    onClose={() => (dialog = undefined)}
    onConfirm={() => remove(project)}
  >
    <p>The project leaves this list. Its folder, branches and step files stay as they are.</p>
    {#if hasUnsaved(project.id)}<p>Your unsaved edits in this project will be lost.</p>{/if}
  </ConfirmDialog>
{/if}
