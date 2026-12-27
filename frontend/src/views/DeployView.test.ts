import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import * as api from "../lib/api";
import type { DeployLogEntry, DeployPlan, DeployRecord, FactoryEvent, Operation } from "../lib/api";
import { drafts } from "../lib/drafts.svelte";
import DeployView from "./DeployView.svelte";

vi.mock("../lib/api", () => ({
  ActiveOperations: vi.fn(),
  DeployInstructions: vi.fn(),
  DeployLog: vi.fn(),
  ListDeploys: vi.fn(),
  onFactoryEvent: vi.fn(),
  PreviewDeploy: vi.fn(),
  StartDeploy: vi.fn(),
  StopOperation: vi.fn(),
}));

type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

const COMMIT = "abcdef0123456";
const APPROVE = "Approve and deploy";

let view: ReturnType<typeof mount> | undefined;
let deploys: DeployRecord[];
let active: Operation[];
let entries: DeployLogEntry[];
let plan: DeployPlan;
let emit: (event: Partial<FactoryEvent>) => void;
const openBuild = vi.fn();
const edit = vi.fn();

function instructions(text: string) {
  return { name: "deploy.md", text, hash: `hash of ${text}`, exists: true };
}

function deploy(state: string, fields: Partial<DeployRecord> = {}): DeployRecord {
  return {
    id: "20261227-100000.000",
    state: state as DeployRecord["state"],
    reason: "",
    approved: "2026-12-27T10:00:00Z",
    ended: state === "running" ? null : "2026-12-27T10:01:05Z",
    cli: "claude" as DeployRecord["cli"],
    build: "20261227-090000",
    branch: "factory/20261227-090000",
    commit: COMMIT,
    summary: "",
    costUsd: 0,
    ...fields,
  };
}

const runs = (kind: string) => (active = [{ project: "game", kind: kind as Operation["kind"], started: "2026-12-27T10:00:00Z" }]);

beforeEach(() => {
  deploys = [];
  active = [];
  entries = [];
  plan = {
    branch: "factory/20261227-090000",
    commit: COMMIT,
    build: "20261227-090000",
    instructions: instructions("copy it to the server"),
    changes: [],
    problem: "",
  };
  mocked.ActiveOperations.mockImplementation(async () => ({ seq: 1, active }));
  mocked.ListDeploys.mockImplementation(async () => deploys);
  mocked.DeployLog.mockImplementation(async (_id: string, _deploy: string, skip: number) => entries.slice(skip));
  mocked.DeployInstructions.mockImplementation(async (_id: string, id: string) => `approved for ${id}`);
  mocked.PreviewDeploy.mockImplementation(async () => plan);
  mocked.StopOperation.mockResolvedValue(undefined);
  mocked.onFactoryEvent.mockImplementation((handler: (event: FactoryEvent) => void) => {
    emit = (event) => handler({ seq: 1, project: "game", kind: "deploy", type: "changed", ...event } as FactoryEvent);
    return () => {};
  });
});

afterEach(async () => {
  if (view) await unmount(view);
  view = undefined;
  for (const key of Object.keys(drafts)) delete drafts[key];
  vi.resetAllMocks();
});

const pageText = () => document.body.textContent?.replace(/\s+/g, " ") ?? "";

const shows = (text: string) =>
  vi.waitFor(() => {
    flushSync();
    expect(pageText()).toContain(text);
  });

function start() {
  const project = { id: "game", name: "The game", path: "/work/game", missing: false };
  view = mount(DeployView, { target: document.body, props: { project, onOpenBuild: openBuild, onEdit: edit } });
}

function button(text: string): HTMLButtonElement | undefined {
  return [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
}

function press(text: string) {
  const found = button(text);
  if (!found) throw new Error(`no button "${text}" in: ${pageText()}`);
  found.click();
}

test("shows what will run, and runs it once after Approve", async () => {
  mocked.StartDeploy.mockImplementation(async () => {
    runs("deploy");
    deploys = [deploy("running")];
  });
  start();
  await shows("copy it to the server");
  for (const text of ["The game", "/work/game", "factory/20261227-090000", COMMIT]) expect(pageText()).toContain(text);
  expect(mocked.StartDeploy).not.toHaveBeenCalled();
  press(APPROVE);
  await shows("Deploying");
  expect(mocked.StartDeploy.mock.calls).toEqual([["game", "hash of copy it to the server", COMMIT]]);
  expect(button(APPROVE)).toBeUndefined();

  entries = [{ time: "2026-12-27T10:00:01Z", kind: "tool" as DeployLogEntry["kind"], tool: "Bash", text: "cp -R . /srv" }];
  emit({ type: "output" as FactoryEvent["type"] });
  await shows("cp -R . /srv");

  active = [];
  deploys = [deploy("finished", { summary: "Copied two files" })];
  emit({ type: "finished" as FactoryEvent["type"] });
  await shows("The agent reports that it is finished");
  expect(pageText()).toContain("The app did not verify this deploy.");
  expect(pageText()).toContain("Copied two files");
  // Another run needs another approval.
  expect(button(APPROVE)).toBeDefined();
  expect(mocked.StartDeploy).toHaveBeenCalledTimes(1);
});

test("says why nothing can be deployed", async () => {
  plan = { ...plan, problem: "There are uncommitted changes on top of abcdef0, the commit that passed", changes: ["new.txt"] };
  start();
  await shows("There are uncommitted changes on top of abcdef0");
  expect(pageText()).toContain("new.txt");
  expect(button(APPROVE)).toBeUndefined();
  press("Open the build");
  expect(openBuild).toHaveBeenCalled();
  plan = { ...plan, problem: "", changes: [] };
  press("Check again");
  await shows("copy it to the server");
  expect(pageText()).not.toContain("This changed while you were looking at it");
});

test("shows the new instructions when they changed before Approve", async () => {
  mocked.StartDeploy.mockRejectedValue(new Error("deploy.md changed after it was shown, so nothing ran"));
  start();
  await shows("copy it to the server");
  plan = { ...plan, instructions: instructions("delete the server") };
  press(APPROVE);
  await shows("so nothing ran");
  await shows("delete the server");
  expect(pageText()).not.toContain("copy it to the server");
});

test("points out instructions or a commit that changed on screen", async () => {
  start();
  await shows("copy it to the server");
  emit({});
  await new Promise((resolve) => setTimeout(resolve, 250));
  flushSync();
  expect(pageText()).not.toContain("This changed while you were looking at it");
  plan = { ...plan, instructions: instructions("delete the server") };
  emit({});
  await shows("This changed while you were looking at it");
  expect(pageText()).toContain("delete the server");
});

test("says that unsaved edits would not run", async () => {
  drafts["game/deploy.md"] = { file: instructions("copy it to the server"), text: "an edit", conflict: null };
  start();
  await shows("deploy.md has unsaved edits");
  press("Edit deploy.md");
  expect(edit).toHaveBeenCalled();
});

test("waits for a chat reply to end", async () => {
  runs("chat");
  start();
  await shows("You can approve when the current operation ends.");
  expect(button(APPROVE)?.disabled).toBe(true);
});

test("stops a deploy and warns that it may be partly complete", async () => {
  runs("deploy");
  deploys = [deploy("running")];
  start();
  await shows("Stopping can leave the deploy partly complete.");
  press("Stop");
  await vi.waitFor(() => expect(mocked.StopOperation).toHaveBeenCalledWith("game"));
  active = [];
  deploys = [deploy("stopped")];
  emit({ type: "finished" as FactoryEvent["type"] });
  await shows("You stopped this deploy");
  expect(pageText()).toContain("It may be partly complete.");
});

test("shows a failed deploy with its reason, output and approved instructions", async () => {
  deploys = [deploy("failed", { reason: "The server is down" }), deploy("finished", { id: "20261226-100000.000" })];
  entries = [{ time: "2026-12-27T10:00:01Z", kind: "text" as DeployLogEntry["kind"], text: "no route to host" }];
  start();
  await shows("The deploy failed");
  await shows("no route to host");
  expect(pageText()).toContain("The server is down It may be partly complete.");
  expect(mocked.StartDeploy).not.toHaveBeenCalled();
  document.querySelector("summary")!.click();
  await shows("approved for 20261227-100000.000");

  const select = document.querySelector("select")!;
  select.value = "20261226-100000.000";
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await shows("The agent reports that it is finished");
});
