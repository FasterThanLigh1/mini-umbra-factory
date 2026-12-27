<script lang="ts">
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Dialog from "../kitbash/svelte/Dialog.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Input from "../kitbash/svelte/Input.svelte";
  import { CreateProject, PickFolder, type Project } from "../lib/api";
  import { messageOf } from "../lib/errors";

  interface Props {
    onClose: () => void;
    onCreated: (project: Project) => void;
  }
  let { onClose, onCreated }: Props = $props();

  const formId = $props.id();
  let name = $state("");
  let parent = $state("");
  let creating = $state(false);
  let error = $state("");

  async function choose() {
    try {
      parent = (await PickFolder("Choose where to create the project")) || parent;
    } catch (e) {
      error = messageOf(e);
    }
  }

  async function create(event: SubmitEvent) {
    event.preventDefault();
    if (creating) return;
    creating = true;
    error = "";
    try {
      onCreated(await CreateProject(parent, name));
    } catch (e) {
      error = messageOf(e);
    } finally {
      creating = false;
    }
  }
</script>

<Dialog open title="New project" {onClose}>
  <form id={formId} class="flex flex-col gap-4" onsubmit={create}>
    <Field label="Name" hint="Also the name of the new folder.">
      <Input bind:value={name} autofocus autocomplete="off" spellcheck="false" />
    </Field>
    <div class="flex items-end gap-2">
      <Field label="Create in" class="min-w-0 flex-1">
        <Input value={parent} readonly placeholder="No folder chosen" />
      </Field>
      <Button onclick={choose}>Choose…</Button>
    </div>
    {#if error}
      <Callout status="failed" title="The project was not created" detail={error} class="whitespace-pre-line" />
    {/if}
  </form>
  {#snippet footer()}
    <Button onclick={onClose}>Cancel</Button>
    <Button variant="primary" type="submit" form={formId} disabled={!name.trim() || !parent} pending={creating}>
      Create
    </Button>
  {/snippet}
</Dialog>
