<script lang="ts">
  import Button from "../kitbash/svelte/Button.svelte";
  import ChatComposer from "../kitbash/svelte/ChatComposer.svelte";
  import ChatThread from "../kitbash/svelte/ChatThread.svelte";
  import ScrollFollow from "../kitbash/svelte/ScrollFollow.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import { openLink, type ChatEntry } from "../lib/api";
  import { chatItems } from "../lib/chat";
  import { messages } from "../lib/drafts.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";

  interface Props {
    entries: ChatEntry[];
    /** Whether the agent works on a reply in this chat. */
    replying: boolean;
    /** Whether anything is active in the project. */
    busy: boolean;
    /** The key of the message that is not sent yet. */
    draft: string;
    empty: string;
    startOverNote: string;
    /** How many decisions wait for the user, which makes Send a secondary button. */
    questions?: number;
    /** Returns whether it was sent. Otherwise the message stays in the box. */
    onSend: (message: string) => Promise<boolean>;
    onStop: () => void;
    onStartOver: () => Promise<void>;
  }
  let {
    entries,
    replying,
    busy,
    draft,
    empty,
    startOverNote,
    questions = 0,
    onSend,
    onStop,
    onStartOver,
  }: Props = $props();

  let confirming = $state(false);
  const items = $derived(chatItems(entries, replying));
  const waiting = $derived(busy && !replying);

  async function startOver() {
    await onStartOver();
    confirming = false;
  }
</script>

<section class="flex min-h-0 min-w-0 flex-1 flex-col gap-3" aria-label="Chat">
  <div class="flex h-8 items-center gap-3 pl-1">
    <div class="flex-1">
      {#if replying}<StatusLamp status="running" label="Replying" size="sm" />{/if}
    </div>
    <Button variant="ghost" size="sm" disabled={busy || entries.length === 0} onclick={() => (confirming = true)}
      >Start over…</Button
    >
  </div>
  <ScrollFollow label="Conversation" class="min-h-0 flex-1">
    <ChatThread {items} turn={replying ? "running" : "idle"} {empty} onOpen={openLink} />
  </ScrollFollow>
  <ChatComposer
    bind:value={() => messages[draft] ?? "", (text) => (messages[draft] = text)}
    label="Message"
    placeholder="Message"
    turn={replying ? "running" : "idle"}
    {questions}
    disabled={waiting}
    hint={waiting ? "The chat is available again when the current operation ends." : undefined}
    onSubmit={onSend}
    {onStop}
  />
</section>

{#if confirming}
  <ConfirmDialog
    title="Start a new conversation?"
    action="Start over"
    onClose={() => (confirming = false)}
    onConfirm={startOver}
  >
    <p class="text-sm text-ink-2">{startOverNote}</p>
  </ConfirmDialog>
{/if}
