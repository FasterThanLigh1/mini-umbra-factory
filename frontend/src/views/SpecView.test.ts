import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import * as api from "../lib/api";
import type { ChatEntry, FactoryEvent, Operation, Review } from "../lib/api";
import { messages } from "../lib/drafts.svelte";
import SpecView from "./SpecView.svelte";

vi.mock("../lib/api", () => ({
  ActiveOperations: vi.fn(),
  ApproveSpec: vi.fn(),
  ChatTranscript: vi.fn(),
  onFactoryEvent: vi.fn(),
  openLink: vi.fn(),
  RestoreSpec: vi.fn(),
  ReviewSpec: vi.fn(),
  SendMessage: vi.fn(),
  StartChatOver: vi.fn(),
  StopOperation: vi.fn(),
}));

type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

let view: ReturnType<typeof mount> | undefined;
let entries: ChatEntry[];
let active: Operation[];
let review: Review;
let emit: (event?: Partial<FactoryEvent>) => void;
const openBuild = vi.fn();
const changed = vi.fn();

const entry = (kind: string, text = "", fields: Partial<ChatEntry> = {}): ChatEntry => ({
  time: "2026-12-27T10:00:00Z",
  kind: kind as ChatEntry["kind"],
  text,
  ...fields,
});

const file = (name: string, text: string, exists = true) => ({ name, text, hash: `hash of ${text}`, exists });

const operation = (kind: string): Operation => ({
  project: "game",
  kind: kind as Operation["kind"],
  started: "2026-12-27T10:00:00Z",
});

const state = (value: string) => value as Review["state"];

const written = (): Review => ({
  state: state("none"),
  spec: file("spec.md", "the spec"),
  goals: file("goals.json", "the goals"),
  list: [
    { id: "compiles", title: "It compiles", check: "go build ./..." },
    { id: "greets", title: "It greets", check: "./greet | grep hello", timeoutSeconds: 90 },
  ],
  problem: "",
  approvedSpec: "",
  approvedGoals: "",
});

beforeEach(() => {
  entries = [];
  active = [];
  review = {
    ...written(),
    spec: file("spec.md", "", false),
    goals: file("goals.json", "", false),
    list: [],
    problem: "spec.md is missing",
  };
  mocked.ActiveOperations.mockImplementation(async () => ({ seq: 1, active }));
  mocked.ChatTranscript.mockImplementation(async (_id: string, skip: number) => entries.slice(skip));
  mocked.ReviewSpec.mockImplementation(async () => review);
  mocked.StopOperation.mockResolvedValue(undefined);
  mocked.onFactoryEvent.mockImplementation((handler: (event: FactoryEvent) => void) => {
    emit = (event) => handler({ seq: 1, project: "game", kind: "chat", type: "output", ...event } as FactoryEvent);
    return () => {};
  });
});

afterEach(async () => {
  if (view) await unmount(view);
  view = undefined;
  delete messages.game;
  vi.resetAllMocks();
});

const pageText = () => document.body.textContent?.replace(/\s+/g, " ") ?? "";

const eventually = (check: () => void) =>
  vi.waitFor(() => {
    flushSync();
    check();
  });
const shows = (text: string) => eventually(() => expect(pageText()).toContain(text));

function start() {
  view = mount(SpecView, { target: document.body, props: { projectId: "game", onOpenBuild: openBuild, onChanged: changed } });
}

function buttons(text: string): HTMLButtonElement[] {
  return [...document.querySelectorAll("button")].filter((b) => b.textContent?.trim() === text);
}

/** Presses the last button with this text, as a dialog comes after the page. */
function press(text: string) {
  const found = buttons(text).at(-1);
  if (!found) throw new Error(`no button "${text}" in: ${pageText()}`);
  found.click();
}

const box = () => document.querySelector("textarea")!;

function write(text: string) {
  box().value = text;
  box().dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
}

test("sends a message and shows the reply while it arrives", async () => {
  mocked.SendMessage.mockImplementation(async (_id: string, message: string) => {
    entries = [entry("user", message)];
    active = [operation("chat")];
  });
  start();
  await shows("Describe what you want to build");
  await shows("The agent writes spec.md and goals.json when the idea is clear");
  write("a greeter");
  press("Send");
  await shows("Replying");
  await shows("a greeter");
  expect(mocked.SendMessage).toHaveBeenCalledWith("game", "a greeter");
  expect(box().value).toBe("");

  entries = [...entries, entry("text", "Which **language**?"), entry("tool", "/game/.factory/spec.md", { tool: "Write" })];
  emit();
  await shows("Which language?");
  expect(mocked.ChatTranscript).toHaveBeenLastCalledWith("game", 1);
  await shows("Write /game/.factory/spec.md");

  active = [];
  review = written();
  emit({ type: "finished" as FactoryEvent["type"] });
  await shows("Waiting for your approval");
  expect(pageText()).toContain("the spec");
  expect(pageText()).toContain("go build ./...");
  expect(pageText()).toContain("./greet | grep hello");
  expect(pageText()).toContain("Time limit 1m 30s");
  expect(pageText()).not.toContain("Replying");
});

test("keeps a message that could not be sent", async () => {
  mocked.SendMessage.mockRejectedValue(new Error("claude was not found"));
  start();
  await shows("Describe what you want to build");
  write("a greeter");
  press("Send");
  await eventually(() => expect(pageText().toLowerCase()).toContain("claude was not found"));
  await eventually(() => expect(box().value).toBe("a greeter"));
});

test("keeps an unsent message when the view closes", async () => {
  start();
  await shows("Describe what you want to build");
  write("half a thought");
  await unmount(view!);
  start();
  await eventually(() => expect(box().value).toBe("half a thought"));
});

test("shows what happened besides the text", async () => {
  entries = [
    entry("user", "hi"),
    entry("denied", "Permission denied: edit", { tool: "edit" }),
    entry("raw", "noise of the CLI"),
    entry("files", "", { files: ["main.go", "notes.txt"] }),
    entry("failed", "Not logged in"),
    entry("new", "This project now uses OpenCode"),
  ];
  start();
  await shows("edit was not allowed");
  expect(pageText()).toContain("main.go, notes.txt");
  expect(pageText()).toContain("Not logged in");
  expect(pageText()).toContain("This project now uses OpenCode");
  expect(pageText()).not.toContain("noise of the CLI");
});

test("stops a reply", async () => {
  entries = [entry("user", "hi")];
  active = [operation("chat")];
  start();
  await shows("Replying");
  press("Stop");
  await vi.waitFor(() => expect(mocked.StopOperation).toHaveBeenCalledWith("game"));
});

test("starts over after a confirmation", async () => {
  mocked.StartChatOver.mockImplementation(async () => {
    entries = [...entries, entry("new", "The agent does not know the messages above.")];
  });
  entries = [entry("user", "build a greeter")];
  start();
  await shows("build a greeter");
  press("Start over…");
  await shows("Start a new conversation?");
  expect(mocked.StartChatOver).not.toHaveBeenCalled();
  press("Start over");
  await shows("The agent does not know the messages above.");
  expect(mocked.StartChatOver).toHaveBeenCalledWith("game");
});

test("asks the agent to fix invalid goals", async () => {
  review = { ...written(), list: [], problem: 'goal "greets" has no check' };
  mocked.SendMessage.mockResolvedValue(undefined);
  start();
  await shows('goal "greets" has no check');
  expect(buttons("Approve")).toHaveLength(0);
  expect(pageText()).toContain("the goals");
  press("Ask the agent to fix it");
  await vi.waitFor(() => expect(mocked.SendMessage).toHaveBeenCalled());
  expect(mocked.SendMessage.mock.calls[0][1]).toContain('goal "greets" has no check');
});

test("approves exactly the files that are on screen", async () => {
  review = written();
  start();
  await shows("Waiting for your approval");
  mocked.ApproveSpec.mockImplementation(async () => {
    review = { ...review, spec: file("spec.md", "another spec") };
    return { approved: false, review };
  });
  press("Approve");
  await shows("The files changed while you were looking at them");
  expect(mocked.ApproveSpec).toHaveBeenCalledWith("game", "hash of the spec", "hash of the goals");
  await shows("another spec");

  mocked.ApproveSpec.mockImplementation(async () => {
    review = { ...review, state: state("approved") };
    return { approved: true, review };
  });
  press("Approve");
  await shows("Approved");
  expect(mocked.ApproveSpec).toHaveBeenLastCalledWith("game", "hash of another spec", "hash of the goals");
  await eventually(() => expect(buttons("Approve")).toHaveLength(0));
  press("Open the build");
  expect(openBuild).toHaveBeenCalled();
});

test("shows the difference to the approved version and restores it", async () => {
  review = { ...written(), state: state("changed"), approvedSpec: "the old spec", approvedGoals: "the goals" };
  mocked.RestoreSpec.mockImplementation(async () => {
    review = { ...written(), state: state("approved"), spec: file("spec.md", "the old spec") };
    return review;
  });
  start();
  await shows("Changed since you approved");
  expect(document.querySelector('[aria-label="Changes to spec.md"]')?.textContent).toContain("the old spec");
  expect(document.querySelector('[aria-label="Changes to goals.json"]')).toBeNull();
  press("Restore…");
  await shows("Restore the approved version?");
  expect(mocked.RestoreSpec).not.toHaveBeenCalled();
  press("Restore");
  await eventually(() => expect(buttons("Open the build")).toHaveLength(1));
  expect(mocked.RestoreSpec).toHaveBeenCalledWith("game", "hash of the spec", "hash of the goals");
});

test("decides nothing while a build is active", async () => {
  review = written();
  active = [operation("build")];
  start();
  await shows("The chat is available again when the current operation ends");
  expect(buttons("Approve")[0].disabled).toBe(true);
  expect(box().disabled).toBe(true);
});
