<script lang="ts">
  import { Kind } from "../../bindings/umbra-factory/internal/factory/models";
  import Button from "../kitbash/svelte/Button.svelte";
  import Callout from "../kitbash/svelte/Callout.svelte";
  import {
    ActiveOperations,
    QuestionTranscript,
    SendQuestion,
    StartQuestionsOver,
    StopOperation,
    type ChatEntry,
  } from "../lib/api";
  import { questionDraft } from "../lib/drafts.svelte";
  import { messageOf } from "../lib/errors";
  import { watchProject } from "../lib/watch";
  import ChatPane from "./ChatPane.svelte";

  let { projectId }: { projectId: string } = $props();

  let entries = $state.raw<ChatEntry[]>([]);
  /** What is active in this project, or empty. */
  let active = $state("");
  let pending = $state(false);
  let loadError = $state("");
  let error = $state("");

  const refresh = watchProject(() => projectId, load, (message) => (error = message));

  async function load() {
    try {
      const snapshot = await ActiveOperations();
      active = (snapshot.active ?? []).find((o) => o.project === projectId)?.kind ?? "";
      const more = (await QuestionTranscript(projectId, entries.length)) ?? [];
      if (more.length) entries = [...entries, ...more];
      loadError = "";
    } catch (e) {
      loadError = messageOf(e);
    }
  }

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
      await SendQuestion(projectId, message);
      active = Kind.Question;
    });

  const stop = () => act(() => StopOperation(projectId));

  async function startOver() {
    await StartQuestionsOver(projectId);
    refresh();
  }
</script>

<div class="flex min-h-0 flex-1 flex-col gap-3">
  {#if loadError}
    <Callout status="failed" title="The chat cannot be read" detail={loadError} class="whitespace-pre-line">
      <Button size="sm" onclick={refresh}>Try again</Button>
    </Callout>
  {/if}
  {#if error}
    <Callout status="failed" title="That did not work" detail={error} class="whitespace-pre-line" />
  {/if}
  <ChatPane
    {entries}
    replying={active === Kind.Question}
    busy={active !== ""}
    draft={questionDraft(projectId)}
    empty="Ask anything about this project, such as which tests pass and why one failed. The agent knows the results of the builds. It does not change the project."
    startOverNote="The agent forgets this conversation, but you can still read it here."
    onSend={send}
    onStop={stop}
    onStartOver={startOver}
  />
</div>
