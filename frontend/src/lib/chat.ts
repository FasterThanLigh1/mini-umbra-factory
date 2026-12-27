import { EventKind } from "../../bindings/umbra-factory/internal/agent/models";
import { Kind } from "../../bindings/umbra-factory/internal/spec/models";
import type { ChatItem, ChatNotice } from "../kitbash/core/chat/chat-model";
import type { ChatEntry, Review } from "./api";

const TOOL_KINDS: Record<string, string> = {
  bash: "execute",
  shell: "execute",
  edit: "edit",
  write: "edit",
  patch: "edit",
  read: "read",
  glob: "search",
  grep: "search",
  webfetch: "fetch",
  websearch: "search",
};

/** The transcript as rows. Only the last tool of a reply can still be running, as the CLIs do not report an end. */
export function chatItems(entries: ChatEntry[], replying: boolean): ChatItem[] {
  const items: ChatItem[] = [];
  entries.forEach((entry, i) => {
    const item = chatItem(entry, `e${i}`, replying && i === entries.length - 1);
    if (item) items.push(item);
  });
  return items;
}

function chatItem({ kind, tool = "", text, files }: ChatEntry, id: string, live: boolean): ChatItem | null {
  const notice = (status: ChatNotice["status"], title: string, detail?: string): ChatNotice => ({
    kind: "notice",
    id,
    status,
    title,
    detail,
  });
  // The transcript mixes the kinds of the chat with those of the agent's events.
  switch (kind as string) {
    case Kind.User:
      return { kind: "message", id, from: "user", parts: [{ type: "text", text }] };
    case EventKind.Text:
      return { kind: "message", id, from: "agent", parts: [{ type: "text", text }] };
    case EventKind.Tool: {
      const toolKind = TOOL_KINDS[tool.toLowerCase()] ?? "other";
      const status = live ? "running" : "done";
      return {
        kind: "tool",
        id,
        toolCallId: id,
        title: toolKind === "execute" ? text : `${tool} ${text}`,
        toolKind,
        status,
        reported: status,
        content: [],
        locations: [],
      };
    }
    case EventKind.Denied:
      return notice("idle", `${tool} was not allowed`, text);
    case EventKind.Problem:
      return notice("failed", "The agent reported a problem", text);
    case Kind.New:
      return notice("idle", "New conversation", text);
    case Kind.OtherFiles:
      return notice("blocked", "Files outside .factory/ changed during this reply", (files ?? []).join(", "));
    case Kind.Stopped:
      return notice("idle", "You stopped this reply");
    case Kind.Failed:
      return notice("failed", "The reply ended early", text);
    default:
      return null;
  }
}

/** What the agent is told when its files cannot be approved. */
export function fixMessage(review: Review): string {
  return `The files in .factory/ cannot be approved yet. Please fix this:\n\n${review.problem}`;
}
