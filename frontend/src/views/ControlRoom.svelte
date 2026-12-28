<script lang="ts">
  import AttentionCard from "../kitbash/svelte/AttentionCard.svelte";
  import Button from "../kitbash/svelte/Button.svelte";
  import FactoryFloor from "../kitbash/svelte/FactoryFloor.svelte";
  import Panel from "../kitbash/svelte/Panel.svelte";
  import type { ProjectStatus } from "../lib/api";
  import { attentionOf, floorOf, placeOf, stepOf } from "../lib/project-state";
  import RunningItem from "./RunningItem.svelte";

  interface Props {
    statuses: ProjectStatus[];
    onOpen: (id: string) => void;
    onError: (message: string) => void;
  }
  let { statuses, onOpen, onError }: Props = $props();

  let stationId = $state<string>();
  const floor = $derived(floorOf(statuses));
  const attention = $derived(attentionOf(statuses));
  const running = $derived(statuses.filter(({ active }) => active));
  const station = $derived(floor.stations.find(({ id }) => id === stationId));
  const here = $derived(station ? statuses.filter((status) => placeOf(status).station === station.label) : []);

  function select(id: string) {
    const status = floor.projects.get(id);
    if (status) onOpen(status.project.id);
    else stationId = id === stationId ? undefined : id;
  }
</script>

<div class="min-h-0 flex-1 overflow-y-auto p-5">
  <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
    <Panel title="Factory floor" level={2}>
      <FactoryFloor
        stations={floor.stations}
        items={floor.items}
        rework={floor.rework}
        selected={stationId}
        onSelect={select}
        unit={20}
        fit
      />
      {#if station}
        <div class="flex flex-wrap items-center gap-2 pt-3 text-sm">
          <span class="text-ink-2">{here.length > 0 ? `At ${station.label}:` : `No project is at ${station.label}.`}</span>
          {#each here as { project } (project.id)}
            <Button size="sm" onclick={() => onOpen(project.id)}>{project.name}</Button>
          {/each}
        </div>
      {/if}
    </Panel>
    <div class="flex min-w-0 flex-col gap-5">
      <Panel title="Waiting for you" level={2}>
        {#if attention.length === 0}
          <p class="text-sm text-ink-2">Nothing is waiting for you.</p>
        {/if}
        <div class="flex flex-col gap-3">
          {#each attention as item, i (item.status.project.id)}
            <AttentionCard
              status={stepOf(item.status).status}
              title={item.title}
              detail={item.detail}
              primary={i === 0}
            >
              {#snippet actions(variant)}
                <Button size="sm" {variant} onclick={() => onOpen(item.status.project.id)}>{item.action}</Button>
              {/snippet}
            </AttentionCard>
          {/each}
        </div>
      </Panel>
      <Panel title="Running now" level={2}>
        {#if running.length === 0}
          <p class="text-sm text-ink-2">Nothing is running.</p>
        {/if}
        <ul>
          {#each running as status (status.project.id)}
            <RunningItem {status} onOpen={() => onOpen(status.project.id)} {onError} />
          {/each}
        </ul>
      </Panel>
    </div>
  </div>
</div>
