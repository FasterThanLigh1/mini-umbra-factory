<script lang="ts">
  import { onMount } from "svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import Field from "../kitbash/svelte/Field.svelte";
  import Input from "../kitbash/svelte/Input.svelte";
  import Select from "../kitbash/svelte/Select.svelte";
  import Textarea from "../kitbash/svelte/Textarea.svelte";
  import { CLIVersion, FindCLI, type CLI, type CLIConfig } from "../lib/api";
  import { messageOf } from "../lib/errors";

  interface Props {
    cli: CLI;
    title: string;
    config: CLIConfig;
  }
  let { cli, title, config = $bindable() }: Props = $props();

  let version = $state("");
  let error = $state("");
  let checking = $state(false);
  // The text keeps empty lines while the user types; the settings hold only the rules.
  let tools = $state((config.allowedTools ?? []).join("\n"));

  onMount(check);

  async function check() {
    const path = config.path.trim();
    config.path = path;
    version = "";
    error = "";
    if (!path) return;
    checking = true;
    try {
      const found = await CLIVersion(path);
      if (path === config.path) version = found;
    } catch (e) {
      if (path === config.path) error = messageOf(e);
    } finally {
      checking = false;
    }
  }

  async function detect() {
    try {
      const path = await FindCLI(cli);
      if (path) {
        config.path = path;
        await check();
      } else {
        error = `${title} is not on the PATH of your login shell.`;
      }
    } catch (e) {
      error = messageOf(e);
    }
  }

  function setTools(text: string) {
    tools = text;
    config.allowedTools = text
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line !== "");
  }
</script>

<section aria-label={title} class="flex flex-col gap-4 border-t border-line pt-4">
  <h3 class="label text-ink">{title}</h3>
  <div class="flex flex-col gap-2">
    <Field
      label="Path"
      {error}
      hint={version ? `Works: ${version}` : checking ? "Checking…" : "Not set. Detect it, or enter the full path."}
    >
      <Input
        bind:value={config.path}
        class="num"
        invalid={error !== ""}
        spellcheck="false"
        autocomplete="off"
        onchange={check}
      />
    </Field>
    <Button size="sm" class="self-start" onclick={detect}>Detect</Button>
  </div>
  <Field label="Model" hint="Leave empty for the default of {title}.">
    <Input bind:value={config.model} spellcheck="false" autocomplete="off" />
  </Field>
  <Field label="Permissions" hint="Nobody can answer questions during a run, so this decides what the agent may do.">
    <Select bind:value={config.permission}>
      {#if cli === "claude"}
        <option value="auto">Automatic: Claude Code reviews each action</option>
        <option value="allowlist">Allowlist: file edits and the rules below</option>
        <option value="bypass">Bypass: no permission checks</option>
      {:else}
        <option value="auto">Automatic: all but what your rules deny</option>
        <option value="allowlist">Allowlist: only what your rules allow</option>
      {/if}
    </Select>
  </Field>
  {#if cli === "claude" && config.permission === "allowlist"}
    <Field label="Allowed tools" hint="One Claude Code rule per line, such as Bash(npm test *).">
      <Textarea bind:value={() => tools, setTools} rows={4} class="num" spellcheck="false" />
    </Field>
  {/if}
</section>
