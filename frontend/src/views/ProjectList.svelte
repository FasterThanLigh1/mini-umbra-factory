<script lang="ts">
  import Button from "../kitbash/svelte/Button.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import type { ProjectStatus } from "../lib/api";
  import { placeOf, placeText, waitingCount } from "../lib/project-state";
  import WaitingBadge from "./WaitingBadge.svelte";

  interface Props {
    statuses: ProjectStatus[];
    selectedId: string | undefined;
    adding: boolean;
    /** Without an id, the control room is chosen. */
    onSelect: (id?: string) => void;
    onNew: () => void;
    onAdd: () => void;
  }
  let { statuses, selectedId, adding, onSelect, onNew, onAdd }: Props = $props();

  const row =
    "flex w-full cursor-default gap-2 rounded-sm border border-transparent px-2.5 py-1.5 text-left text-sm outline-none hover:bg-surface focus-visible:focus-ring aria-[current=page]:border-line aria-[current=page]:bg-surface";
</script>

<nav aria-label="Projects" class="flex flex-col gap-3 p-3">
  <button type="button" aria-current={selectedId ? undefined : "page"} class={row} onclick={() => onSelect()}>
    <span class="flex-1">Control room</span>
    <WaitingBadge count={waitingCount(statuses)} />
  </button>
  <div class="flex gap-2">
    <Button size="sm" class="flex-1" onclick={onNew}>New…</Button>
    <Button size="sm" class="flex-1" pending={adding} onclick={onAdd}>Add folder…</Button>
  </div>
  <ul class="flex flex-col gap-0.5">
    {#each statuses as status (status.project.id)}
      <li>
        <button
          type="button"
          title={status.project.path}
          aria-current={status.project.id === selectedId ? "page" : undefined}
          class={row}
          onclick={() => onSelect(status.project.id)}
        >
          <StatusLamp status={placeOf(status).status} hideLabel size="sm" class="mt-1 shrink-0" />
          <span class="min-w-0 flex-1">
            <span class="block truncate">{status.project.name}</span>
            <span class="block text-xs text-ink-2">{placeText(status)}</span>
          </span>
        </button>
      </li>
    {/each}
  </ul>
</nav>
