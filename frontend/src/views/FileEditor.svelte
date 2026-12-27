<script lang="ts">
  import { onMount } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import Textarea from "../kitbash/svelte/Textarea.svelte";
  import { ReadFile, SaveFile } from "../lib/api";
  import { draftKey, drafts, isDirty } from "../lib/drafts.svelte";
  import { messageOf } from "../lib/errors";

  interface Props {
    projectId: string;
    name: string;
    hint: string;
    /** Called when the file was saved, as no event tells about that. */
    onSaved: () => void;
  }
  let { projectId, name, hint, onSaved }: Props = $props();

  const key = $derived(draftKey(projectId, name));
  const draft = $derived(drafts[key]);
  const dirty = $derived(isDirty(draft));
  let saving = $state(false);
  let error = $state("");

  onMount(() => {
    if (!dirty) void load();
  });

  async function load() {
    error = "";
    try {
      const file = await ReadFile(projectId, name);
      drafts[key] = { file, text: file.text, conflict: null };
    } catch (e) {
      error = messageOf(e);
    }
  }

  async function save(baseHash: string) {
    if (saving) return;
    saving = true;
    error = "";
    try {
      const result = await SaveFile(projectId, name, draft.text, baseHash);
      if (result.saved) {
        draft.file = result.file;
        draft.conflict = null;
        onSaved();
      } else {
        draft.conflict = result.file;
      }
    } catch (e) {
      error = messageOf(e);
    } finally {
      saving = false;
    }
  }

  function onkeydown(event: KeyboardEvent) {
    if (!event.metaKey || event.key !== "s") return;
    event.preventDefault();
    if (dirty && !draft.conflict) void save(draft.file.hash);
  }
</script>

<div class="flex min-h-0 flex-1 flex-col gap-3">
  <div class="flex items-center gap-3">
    <p class="min-w-0 flex-1 text-sm text-ink-2">{hint}</p>
    {#if dirty}<span class="label text-ink-3">Unsaved</span>{/if}
    <Button
      variant="primary"
      size="sm"
      disabled={!dirty || draft?.conflict !== null}
      pending={saving}
      onclick={() => save(draft.file.hash)}>Save</Button
    >
  </div>
  {#if error}
    <Callout status="failed" title="Something went wrong with {name}" detail={error} class="whitespace-pre-line">
      {#if !draft}<Button size="sm" onclick={load}>Try again</Button>{/if}
    </Callout>
  {/if}
  {#if draft?.conflict}
    {const conflict = $derived(draft.conflict)}
    <Callout
      status="blocked"
      title={conflict.exists ? `${name} was changed outside the app` : `${name} was deleted outside the app`}
      detail="Nothing was saved. Reload to drop your edits here, or overwrite the file with them."
    >
      <Button size="sm" onclick={load}>Reload</Button>
      <Button size="sm" variant="danger" pending={saving} onclick={() => save(conflict.hash)}>Overwrite</Button>
    </Callout>
  {/if}
  {#if draft}
    <Textarea
      bind:value={draft.text}
      {onkeydown}
      aria-label={name}
      placeholder={draft.file.exists ? undefined : "This file does not exist yet."}
      spellcheck="false"
      class="num min-h-0 flex-1 resize-none text-sm leading-6"
    />
  {/if}
</div>
