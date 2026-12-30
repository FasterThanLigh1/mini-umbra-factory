import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import * as api from "../lib/api";
import type { FactoryEvent, Operation, PublishPlan, PublishResult } from "../lib/api";
import GitView from "./GitView.svelte";

vi.mock("../lib/api", () => ({
  ActiveOperations: vi.fn(),
  LastPublish: vi.fn(),
  onFactoryEvent: vi.fn(),
  openLink: vi.fn(),
  PreviewPublish: vi.fn(),
  StartPublish: vi.fn(),
  StopOperation: vi.fn(),
}));

type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

const COMMIT = "abcdef0123456";
const REQUEST = "Push and open pull request";
const URL = "https://github.com/me/game/pull/7";

let view: ReturnType<typeof mount> | undefined;
let active: Operation[];
let plan: PublishPlan;
let last: PublishResult | null;
let emit: (event: Partial<FactoryEvent>) => void;
const openBuild = vi.fn();
const settings = vi.fn();

const result = (fields: Partial<PublishResult>): PublishResult => ({
  time: "2026-12-30T10:00:00Z",
  commit: COMMIT,
  pushBranch: "f/1",
  mainBranch: "main",
  pushed: true,
  url: "",
  error: "",
  ...fields,
});

const runs = (kind: string) => (active = [{ project: "game", kind: kind as Operation["kind"], started: "2026-12-30T10:00:00Z" }]);

beforeEach(() => {
  active = [];
  last = null;
  plan = {
    commit: COMMIT,
    remote: "git@github.com:me/game.git",
    pushBranch: "f/1",
    mainBranch: "main",
    pullRequest: true,
    title: "Robot game",
    description: "Goals that passed:\n\n- Shows a score\n",
    problem: "",
  };
  mocked.ActiveOperations.mockImplementation(async () => ({ seq: 1, active }));
  mocked.LastPublish.mockImplementation(async () => last);
  mocked.PreviewPublish.mockImplementation(async () => plan);
  mocked.StopOperation.mockResolvedValue(undefined);
  mocked.openLink.mockResolvedValue(undefined);
  mocked.onFactoryEvent.mockImplementation((handler: (event: FactoryEvent) => void) => {
    emit = (event) => handler({ seq: 1, project: "game", kind: "push", type: "changed", ...event } as FactoryEvent);
    return () => {};
  });
});

afterEach(async () => {
  if (view) await unmount(view);
  view = undefined;
  vi.resetAllMocks();
});

const pageText = () => document.body.textContent?.replace(/\s+/g, " ") ?? "";

const shows = (text: string) =>
  vi.waitFor(() => {
    flushSync();
    expect(pageText()).toContain(text);
  });

function start() {
  view = mount(GitView, {
    target: document.body,
    props: { projectId: "game", onOpenBuild: openBuild, onSettings: settings },
  });
}

function button(text: string): HTMLButtonElement | undefined {
  return [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
}

function press(text: string) {
  const found = button(text);
  if (!found) throw new Error(`no button "${text}" in: ${pageText()}`);
  found.click();
}

test("shows the target, pushes what was shown, and links the pull request", async () => {
  mocked.StartPublish.mockImplementation(async () => {
    runs("push");
  });
  start();
  await shows("Robot game");
  for (const text of [COMMIT, plan.remote, "f/1", "main", "Shows a score"]) expect(pageText()).toContain(text);
  expect(mocked.StartPublish).not.toHaveBeenCalled();
  press(REQUEST);
  await shows("Pushing to the remote");
  expect(mocked.StartPublish.mock.calls).toEqual([["game", plan]]);
  expect(button(REQUEST)).toBeUndefined();

  active = [];
  last = result({ url: URL });
  emit({ type: "finished" as FactoryEvent["type"] });
  await shows("Pushed to f/1, with a pull request into main");
  const link = document.querySelector<HTMLAnchorElement>(`a[href="${URL}"]`);
  link?.click();
  expect(mocked.openLink).toHaveBeenCalledWith(URL);
});

test("pushes to the main branch without a pull request", async () => {
  plan = { ...plan, pushBranch: "main", pullRequest: false, title: "", description: "" };
  last = result({ pushBranch: "main" });
  start();
  await shows("without a pull request");
  expect(button("Push to main")).toBeDefined();
  expect(pageText()).toContain("Pushed to main");
  expect(pageText()).not.toContain("Title");
});

test("says why nothing can be pushed, and leads to the settings", async () => {
  plan = { ...plan, pushBranch: "", problem: "No push branch is set for this project" };
  start();
  await shows("No push branch is set");
  expect(button(REQUEST)).toBeUndefined();
  press("Set the branches…");
  expect(settings).toHaveBeenCalled();
  press("Open the build");
  expect(openBuild).toHaveBeenCalled();
});

test("shows the new target when it changed before the push", async () => {
  mocked.StartPublish.mockRejectedValue(new Error("the target changed, so nothing was pushed"));
  start();
  await shows("f/1");
  plan = { ...plan, pushBranch: "f/2" };
  press(REQUEST);
  await shows("so nothing was pushed");
  await shows("f/2");
});

test("points out a target that changed on screen", async () => {
  start();
  await shows("f/1");
  plan = { ...plan, commit: "fedcba9" };
  emit({});
  await shows("This changed while you were looking at it");
});

test.each([
  ["failed push", { pushed: false, error: "main has newer commits" }, "The last push to f/1 failed", "main has newer commits"],
  ["failed pull request", { error: "no such base" }, "but the pull request was not opened", "no such base"],
  ["app that ended", {}, "but the pull request was not opened", "The app ended before that"],
])("shows the result of a %s", async (_name, fields, title, detail) => {
  last = result(fields);
  start();
  await shows(title);
  expect(pageText()).toContain(detail);
});

test("can be stopped", async () => {
  runs("push");
  start();
  await shows("Pushing to the remote");
  press("Stop");
  await vi.waitFor(() => expect(mocked.StopOperation).toHaveBeenCalledWith("game"));
});

test("waits for another operation to end", async () => {
  runs("question");
  start();
  await shows("when the current operation ends");
  expect(button(REQUEST)?.disabled).toBe(true);
});
