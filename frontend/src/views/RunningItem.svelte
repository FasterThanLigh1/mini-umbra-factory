<script lang="ts">
  import Button from "../kitbash/svelte/Button.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import { StopOperation, type ProjectStatus } from "../lib/api";
  import { messageOf } from "../lib/errors";
  import { placeText } from "../lib/project-state";

  interface Props {
    status: ProjectStatus;
    onOpen: () => void;
    onError: (message: string) => void;
  }
  let { status, onOpen, onError }: Props = $props();

  // The item goes away once the operation has ended, so this stays set until then.
  let stopping = $state(false);

  async function stop() {
    stopping = true;
    try {
      await StopOperation(status.project.id);
    } catch (e) {
      stopping = false;
      onError(messageOf(e));
    }
  }
</script>

<li class="flex items-center gap-3 border-b border-line py-2 last:border-b-0">
  <StatusLamp status="running" hideLabel />
  <div class="min-w-0 flex-1">
    <p class="truncate text-sm font-semibold">{status.project.name}</p>
    <p class="text-xs text-ink-2">{placeText(status)}</p>
  </div>
  <Button size="sm" variant="ghost" onclick={onOpen}>Open</Button>
  <Button size="sm" variant="danger" pending={stopping} onclick={stop}>Stop</Button>
</li>
