import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import * as api from "../lib/api";
import type { ChatEntry, Operation } from "../lib/api";
import { messages, questionDraft } from "../lib/drafts.svelte";
import QuestionView from "./QuestionView.svelte";

vi.mock("../lib/api", () => ({
  ActiveOperations: vi.fn(),
  onFactoryEvent: vi.fn(),
  openLink: vi.fn(),
  QuestionTranscript: vi.fn(),
  SendQuestion: vi.fn(),
  StartQuestionsOver: vi.fn(),
  StopOperation: vi.fn(),
}));

type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

let view: ReturnType<typeof mount>;
let entries: ChatEntry[];
let active: Operation[];

const entry = (kind: string, text: string) => ({ time: "2026-12-27T10:00:00Z", kind, text }) as ChatEntry;
const operation = (kind: string) => ({ project: "game", kind, started: "2026-12-27T10:00:00Z" }) as Operation;

beforeEach(() => {
  entries = [];
  active = [];
  mocked.ActiveOperations.mockImplementation(async () => ({ seq: 1, active }));
  mocked.QuestionTranscript.mockImplementation(async (_id: string, skip: number) => entries.slice(skip));
  mocked.onFactoryEvent.mockImplementation(() => () => {});
});

afterEach(async () => {
  await unmount(view);
  delete messages[questionDraft("game")];
  vi.resetAllMocks();
});

const pageText = () => document.body.textContent?.replace(/\s+/g, " ") ?? "";
const shows = (text: string) =>
  vi.waitFor(() => {
    flushSync();
    expect(pageText()).toContain(text);
  });

function start() {
  view = mount(QuestionView, { target: document.body, props: { projectId: "game" } });
}

function press(text: string) {
  const found = [...document.querySelectorAll("button")].filter((b) => b.textContent?.trim() === text).at(-1);
  if (!found) throw new Error(`no button "${text}" in: ${pageText()}`);
  found.click();
}

const box = () => document.querySelector("textarea")!;

test("asks a question and shows the answer", async () => {
  mocked.SendQuestion.mockImplementation(async (_id: string, message: string) => {
    entries = [entry("user", message), entry("text", "Two tests failed")];
    active = [operation("question")];
  });
  start();
  await shows("Ask anything about this project");
  box().value = "which tests pass?";
  box().dispatchEvent(new Event("input", { bubbles: true }));
  flushSync();
  press("Send");
  await shows("Replying");
  await shows("Two tests failed");
  expect(mocked.SendQuestion).toHaveBeenCalledWith("game", "which tests pass?");
});

test("stops an answer", async () => {
  active = [operation("question")];
  mocked.StopOperation.mockResolvedValue(undefined);
  start();
  await shows("Replying");
  press("Stop");
  await vi.waitFor(() => expect(mocked.StopOperation).toHaveBeenCalledWith("game"));
});

test("waits for another operation to end", async () => {
  active = [operation("build")];
  start();
  await shows("The chat is available again when the current operation ends");
  expect(box().disabled).toBe(true);
  expect(pageText()).not.toContain("Replying");
});
