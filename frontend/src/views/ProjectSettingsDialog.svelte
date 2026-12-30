<script lang="ts">
  import { onMount } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Dialog from "../kitbash/svelte/Dialog.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Input from "../kitbash/svelte/Input.svelte";
  import Select from "../kitbash/svelte/Select.svelte";
  import { LoadProjectSettings, SaveProjectSettings, type Project, type ProjectSettings } from "../lib/api";
  import { messageOf } from "../lib/errors";

  interface Props {
    project: Project;
    onClose: () => void;
    onSaved: () => void;
  }
  let { project, onClose, onSaved }: Props = $props();

  const formId = $props.id();
  let settings = $state<ProjectSettings>();
  let saving = $state(false);
  let error = $state("");

  onMount(async () => {
    try {
      settings = await LoadProjectSettings(project.id);
    } catch (e) {
      error = messageOf(e);
    }
  });

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!settings || saving) return;
    saving = true;
    error = "";
    try {
      // An empty number field is null, which Go would read as "not given".
      const { cli, maxAttempts, timeoutMinutes, mainBranch, pushBranch } = settings;
      await SaveProjectSettings(project.id, {
        cli,
        maxAttempts: maxAttempts ?? 0,
        timeoutMinutes: timeoutMinutes ?? 0,
        mainBranch: mainBranch.trim(),
        pushBranch: pushBranch.trim(),
      });
      onSaved();
      onClose();
    } catch (e) {
      error = messageOf(e);
    } finally {
      saving = false;
    }
  }
</script>

<Dialog open title="Settings for {project.name}" {onClose}>
  <form id={formId} class="flex flex-col gap-4" onsubmit={save}>
    {#if settings}
      <Field label="Agent">
        <Select bind:value={settings.cli}>
          <option value="">Default from Settings</option>
          <option value="claude">Claude Code</option>
          <option value="opencode">OpenCode</option>
        </Select>
      </Field>
      <Field label="Maximum attempts" hint="A build stops after this many attempts, even when goals still fail.">
        <Input type="number" min="1" max="100" step="1" bind:value={settings.maxAttempts} />
      </Field>
      <Field label="Time limit in minutes" hint="For each run of the agent.">
        <Input type="number" min="1" max="1440" step="1" bind:value={settings.timeoutMinutes} />
      </Field>
      <Field label="Main branch" hint="Where finished work ends up on the remote.">
        <Input autocapitalize="off" autocomplete="off" spellcheck="false" bind:value={settings.mainBranch} />
      </Field>
      <Field
        label="Push branch"
        hint="Where the Git step pushes to. The same as the main branch pushes straight to it. Any other name opens a pull request into the main branch."
      >
        <Input autocapitalize="off" autocomplete="off" spellcheck="false" bind:value={settings.pushBranch} />
      </Field>
    {/if}
    {#if error}
      <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
    {/if}
  </form>
  {#snippet footer()}
    <Button onclick={onClose}>Cancel</Button>
    <Button variant="primary" type="submit" form={formId} disabled={!settings} pending={saving}>Save</Button>
  {/snippet}
</Dialog>
