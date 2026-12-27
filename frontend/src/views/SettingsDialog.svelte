<script lang="ts">
  import { onMount } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Dialog from "../kitbash/svelte/Dialog.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Select from "../kitbash/svelte/Select.svelte";
  import { LoadSettings, SaveSettings, type Settings } from "../lib/api";
  import { messageOf } from "../lib/errors";
  import CliSettings from "./CliSettings.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";

  interface Props {
    onClose: () => void;
  }
  let { onClose }: Props = $props();

  const formId = $props.id();
  let settings = $state<Settings>();
  let bypassBefore = false;
  let confirming = $state(false);
  let saving = $state(false);
  let error = $state("");

  onMount(async () => {
    try {
      const loaded = await LoadSettings();
      bypassBefore = loaded.claude.permission === "bypass";
      settings = loaded;
    } catch (e) {
      error = messageOf(e);
    }
  });

  async function save() {
    if (!settings) return;
    await SaveSettings(settings);
    onClose();
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!settings || saving) return;
    error = "";
    if (settings.claude.permission === "bypass" && !bypassBefore) {
      confirming = true;
      return;
    }
    saving = true;
    try {
      await save();
    } catch (e) {
      error = messageOf(e);
    } finally {
      saving = false;
    }
  }
</script>

<Dialog open side="right" title="Settings" {onClose}>
  <form id={formId} class="flex flex-col gap-5" onsubmit={submit}>
    {#if error}
      <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
    {/if}
    {#if settings}
      <Field label="Default agent" hint="Used by projects that do not choose one.">
        <Select bind:value={settings.cli}>
          <option value="claude">Claude Code</option>
          <option value="opencode">OpenCode</option>
        </Select>
      </Field>
      <CliSettings cli={"claude" as Settings["cli"]} title="Claude Code" bind:config={settings.claude} />
      <CliSettings cli={"opencode" as Settings["cli"]} title="OpenCode" bind:config={settings.opencode} />
      <p class="border-t border-line pt-4 text-ink-3">
        Logins and API keys stay with each CLI. To log in, run the CLI in a terminal.
      </p>
    {/if}
  </form>
  {#snippet footer()}
    <Button onclick={onClose}>Cancel</Button>
    <Button variant="primary" type="submit" form={formId} disabled={!settings} pending={saving}>Save</Button>
  {/snippet}
</Dialog>

{#if confirming}
  <ConfirmDialog
    title="Skip all permission checks?"
    action="Skip all checks"
    variant="danger"
    onClose={() => (confirming = false)}
    onConfirm={save}
  >
    <p>
      Claude Code will be able to run any command on this Mac with your user account, inside and outside the project
      folder, without asking. A mistake or a malicious file in a project could delete or send your data.
    </p>
  </ConfirmDialog>
{/if}
