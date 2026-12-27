<script lang="ts">
  import { Kind } from "../../bindings/umbra-factory/internal/factory/models";
  import { State as Approval } from "../../bindings/umbra-factory/internal/goals/models";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import ChatComposer from "../kitbash/svelte/ChatComposer.svelte";
  import ChatThread from "../kitbash/svelte/ChatThread.svelte";
  import ScrollFollow from "../kitbash/svelte/ScrollFollow.svelte";
  import StatusLamp from "../kitbash/svelte/StatusLamp.svelte";
  import {
    ActiveOperations,
    ApproveSpec,
    ChatTranscript,
    openLink,
    RestoreSpec,
    ReviewSpec,
    SendMessage,
    StartChatOver,
    StopOperation,
    type ChatEntry,
    type Review,
  } from "../lib/api";
  import { chatItems, fixMessage } from "../lib/chat";
  import { messages } from "../lib/drafts.svelte";
  import { messageOf } from "../lib/errors";
  import { watchProject } from "../lib/watch";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import SpecReview from "./SpecReview.svelte";

  interface Props {
    projectId: string;
    onOpenBuild: () => void;
    /** Called when the approval changed, as no event tells about that. */
    onChanged: () => void;
  }
  let { projectId, onOpenBuild, onChanged }: Props = $props();

  const CHANGED = "The files changed while you were looking at them. Read them again before you decide.";

  let entries = $state.raw<ChatEntry[]>([]);
  let review = $state.raw<Review>();
  /** What is active in this project, or empty. */
  let active = $state("");
  let pending = $state(false);
  let confirming = $state<"" | "start over" | "restore">("");
  let loadError = $state("");
  let error = $state("");

  const replying = $derived(active === Kind.Chat);
  const items = $derived(chatItems(entries, replying));
  const canApprove = $derived(
    active === "" && review !== undefined && review.state !== Approval.Approved && review.problem === "",
  );

  const refresh = watchProject(() => projectId, load, (message) => (error = message));

  async function load() {
    try {
      const [snapshot, seen] = await Promise.all([ActiveOperations(), ReviewSpec(projectId)]);
      active = (snapshot.active ?? []).find((o) => o.project === projectId)?.kind ?? "";
      review = seen;
      const more = (await ChatTranscript(projectId, entries.length)) ?? [];
      if (more.length) entries = [...entries, ...more];
      loadError = "";
    } catch (e) {
      loadError = messageOf(e);
    }
  }

  /** Returns whether it worked, which the composer uses to keep a message that was not sent. */
  async function act(work: () => Promise<void>): Promise<boolean> {
    if (pending) return false;
    pending = true;
    error = "";
    try {
      await work();
      return true;
    } catch (e) {
      error = messageOf(e);
      return false;
    } finally {
      pending = false;
      refresh();
    }
  }

  const send = (message: string) =>
    act(async () => {
      await SendMessage(projectId, message);
      active = Kind.Chat;
    });

  const stop = () => act(() => StopOperation(projectId));

  const approve = (seen: Review) =>
    act(async () => {
      const result = await ApproveSpec(projectId, seen.spec.hash, seen.goals.hash);
      review = result.review;
      if (!result.approved) error = CHANGED;
      onChanged();
    });

  async function restore(seen: Review) {
    review = await RestoreSpec(projectId, seen.spec.hash, seen.goals.hash);
    error = review.state === Approval.Approved ? "" : CHANGED;
    confirming = "";
    onChanged();
  }

  async function startOver() {
    await StartChatOver(projectId);
    confirming = "";
    refresh();
  }
</script>

<div class="flex min-h-0 flex-1 flex-col gap-3">
  {#if loadError}
    <Callout status="failed" title="The spec cannot be read" detail={loadError} class="whitespace-pre-line">
      <Button size="sm" onclick={refresh}>Try again</Button>
    </Callout>
  {/if}
  {#if error}
    <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
  {/if}
  <div class="grid min-h-0 flex-1 grid-cols-2 gap-5">
    <section class="flex min-h-0 min-w-0 flex-col gap-3" aria-label="Chat">
      <div class="flex h-8 items-center gap-3 pl-1">
        <div class="flex-1">
          {#if replying}<StatusLamp status="running" label="Replying" size="sm" />{/if}
        </div>
        <Button
          variant="ghost"
          size="sm"
          disabled={active !== "" || entries.length === 0}
          onclick={() => (confirming = "start over")}>Start over…</Button
        >
      </div>
      <ScrollFollow label="Conversation" class="min-h-0 flex-1">
        <ChatThread
          {items}
          turn={replying ? "running" : "idle"}
          empty="Describe what you want to build. The agent asks questions, then writes the spec and the goals."
          onOpen={openLink}
        />
      </ScrollFollow>
      <!-- An approval that waits for the user counts as an open question, so that Approve is the primary button. -->
      <ChatComposer
        bind:value={() => messages[projectId] ?? "", (text) => (messages[projectId] = text)}
        label="Message"
        placeholder="Message"
        turn={replying ? "running" : "idle"}
        questions={canApprove ? 1 : 0}
        disabled={active !== "" && !replying}
        hint={active !== "" && !replying ? "The chat is available again when the current operation ends." : undefined}
        onSubmit={send}
        onStop={stop}
      />
    </section>
    <section class="min-h-0 min-w-0 overflow-y-auto p-1" aria-label="Spec and goals">
      {#if review}
        {const seen = $derived(review)}
        <SpecReview
          review={seen}
          {replying}
          busy={active !== ""}
          {pending}
          onApprove={() => approve(seen)}
          onRestore={() => (confirming = "restore")}
          onFix={() => send(fixMessage(seen))}
          {onOpenBuild}
        />
      {/if}
    </section>
  </div>
</div>

{#if confirming === "start over"}
  <ConfirmDialog title="Start a new conversation?" action="Start over" onClose={() => (confirming = "")} onConfirm={startOver}>
    <p class="text-sm text-ink-2">
      The agent forgets this conversation, but you can still read it here. The spec and the goals stay as they are.
    </p>
  </ConfirmDialog>
{:else if confirming === "restore" && review}
  {const seen = $derived(review)}
  <ConfirmDialog
    title="Restore the approved version?"
    action="Restore"
    variant="danger"
    onClose={() => (confirming = "")}
    onConfirm={() => restore(seen)}
  >
    <p class="text-sm text-ink-2">The changes to spec.md and goals.json since your approval are lost.</p>
  </ConfirmDialog>
{/if}
