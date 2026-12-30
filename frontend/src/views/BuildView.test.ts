import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import * as api from "../lib/api";
import type { Attempt, BuildRecord, BuildStart, CheckResult, FactoryEvent, LogEntry, Operation, Review } from "../lib/api";
import BuildView from "./BuildView.svelte";

vi.mock("../lib/api", () => ({
  ActiveOperations: vi.fn(),
  BuildLog: vi.fn(),
  CheckOutput: vi.fn(),
  ListBuilds: vi.fn(),
  onFactoryEvent: vi.fn(),
  PreviewBuild: vi.fn(),
  ReviewSpec: vi.fn(),
  StartBuild: vi.fn(),
  StopOperation: vi.fn(),
}));

type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

let view: ReturnType<typeof mount> | undefined;
let builds: BuildRecord[];
let active: Operation[];
let entries: LogEntry[];
let preview: BuildStart;
let review: Review;
let emit: (event: Partial<FactoryEvent>) => void;
const off = vi.fn();
const openSpec = vi.fn();
const openGit = vi.fn();

const goals = [
  { id: "compiles", title: "It compiles", check: "go build ./..." },
  { id: "greets", title: "It greets", check: "./greet | grep hello" },
];

const result = (goal: string, passed: boolean): CheckResult => ({
  goal,
  passed,
  timedOut: false,
  exitCode: passed ? 0 : 2,
  seconds: 1,
});

function attempt(number: number, checks: CheckResult[], fields: Partial<Attempt> = {}): Attempt {
  return {
    number,
    started: "2026-12-27T10:01:00Z",
    ended: "2026-12-27T10:02:00Z",
    agent: "done" as Attempt["agent"],
    summary: "",
    costUsd: 0,
    checks,
    commit: `${number}cccccccccc`,
    ...fields,
  };
}

function build(state: string, fields: Partial<BuildRecord> = {}): BuildRecord {
  return {
    id: "20261227-100000",
    state: state as BuildRecord["state"],
    reason: "",
    phase: "" as BuildRecord["phase"],
    checking: "",
    started: "2026-12-27T10:00:00Z",
    ended: state === "running" ? null : "2026-12-27T10:05:00Z",
    cli: "claude" as BuildRecord["cli"],
    branch: "factory/20261227-100000",
    base: "main",
    contract: "hash of the contract",
    baseCommit: "abcdef0123456",
    commit: "abcdef0123456",
    maxAttempts: 5,
    goals,
    baseline: [result("compiles", true), result("greets", false)],
    attempts: [],
    ...fields,
  };
}

const entry = (text: string, kind = "text"): LogEntry => ({
  time: "2026-12-27T10:01:00Z",
  attempt: 1,
  kind: kind as LogEntry["kind"],
  text,
});

const file = (name: string, text: string) => ({ name, text, hash: `hash of ${text}`, exists: true });

beforeEach(() => {
  builds = [];
  active = [];
  entries = [];
  preview = { branch: "main", commit: "abcdef0123456", changes: [], problem: "" };
  review = {
    state: "approved" as Review["state"],
    spec: file("spec.md", "the spec"),
    goals: file("goals.json", "the goals"),
    list: goals,
    problem: "",
    approvedSpec: "",
    approvedGoals: "",
  };
  mocked.ActiveOperations.mockImplementation(async () => ({ seq: 1, active }));
  mocked.ListBuilds.mockImplementation(async () => builds);
  mocked.BuildLog.mockImplementation(async (_id: string, _build: string, skip: number) => entries.slice(skip));
  mocked.CheckOutput.mockImplementation(async (_id, _build, round, goal) => `output of ${goal} in round ${round}`);
  mocked.PreviewBuild.mockImplementation(async () => preview);
  mocked.ReviewSpec.mockImplementation(async () => review);
  mocked.StopOperation.mockResolvedValue(undefined);
  mocked.onFactoryEvent.mockImplementation((handler: (event: FactoryEvent) => void) => {
    emit = (event) => handler({ seq: 1, project: "game", kind: "build", type: "changed", ...event } as FactoryEvent);
    return off;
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

const hides = (text: string) =>
  vi.waitFor(() => {
    flushSync();
    expect(pageText()).not.toContain(text);
  });

function start() {
  view = mount(BuildView, { target: document.body, props: { projectId: "game", onOpenSpec: openSpec, onOpenGit: openGit } });
}

function button(text: string): HTMLButtonElement | undefined {
  return [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
}

function press(text: string) {
  const found = button(text);
  if (!found) throw new Error(`no button "${text}" in: ${pageText()}`);
  found.click();
}

const running = () => (active = [{ project: "game", kind: "build" as Operation["kind"], started: "2026-12-27T10:00:00Z" }]);

test("shows the starting point, starts a build and follows it", async () => {
  mocked.StartBuild.mockImplementation(async () => {
    running();
    builds = [build("running", { phase: "checks" as BuildRecord["phase"], checking: "greets", baseline: [result("compiles", true)] })];
  });
  start();
  await shows("Starts a new branch from main at abcdef0.");
  await shows("No builds yet.");
  press("Start build");
  await shows("Before the first attempt: checking goals");
  expect(pageText()).toMatch(/It compiles\s*Passed/);
  expect(pageText()).toMatch(/It greets\s*Checking/);
  expect(button("Start build")).toBeUndefined();

  builds = [build("running", { phase: "agent" as BuildRecord["phase"], attempts: [attempt(1, [], { ended: null, agent: "" as Attempt["agent"] })] })];
  entries = [entry("I will write a file")];
  emit({});
  await shows("Attempt 1 of 5: agent working");
  await shows("I will write a file");
  entries = [...entries, entry("rm -rf /", "denied")];
  emit({ type: "output" as FactoryEvent["type"] });
  await shows("rm -rf /");
  expect(mocked.BuildLog).toHaveBeenLastCalledWith("game", "20261227-100000", 1);
  expect(document.querySelectorAll('[role="log"] > *')).toHaveLength(2);
});

test("ignores events of other projects and stops listening when closed", async () => {
  start();
  await shows("No builds yet.");
  await new Promise((resolve) => setTimeout(resolve, 250));
  const calls = mocked.ListBuilds.mock.calls.length;
  emit({ project: "site" });
  expect(mocked.ListBuilds).toHaveBeenCalledTimes(calls);
  await unmount(view!);
  view = undefined;
  expect(off).toHaveBeenCalled();
});

test("catches up when the window is visible again, without an event", async () => {
  running();
  builds = [build("running")];
  start();
  await shows("Do not edit the project");
  active = [];
  builds = [build("passed", { attempts: [attempt(1, goals.map((goal) => result(goal.id, true)))] })];
  document.dispatchEvent(new Event("visibilitychange"));
  await shows("Every goal passes");
});

test("stops a build", async () => {
  running();
  builds = [build("running")];
  start();
  await shows("Do not edit the project");
  press("Stop");
  await vi.waitFor(() => expect(mocked.StopOperation).toHaveBeenCalledWith("game"));
  active = [];
  builds = [build("stopped")];
  emit({ type: "finished" as FactoryEvent["type"] });
  await shows("You stopped this build");
  expect(button("Stop")).toBeUndefined();
});

test("says why a build cannot start", async () => {
  preview = { ...preview, problem: "There are uncommitted changes", changes: ["main.go", "notes.txt"] };
  start();
  await shows("There are uncommitted changes");
  expect(pageText()).toContain("Commit them, delete them or add them to .gitignore first. main.go notes.txt");
  expect(button("Start build")).toBeUndefined();

  preview = { ...preview, problem: "", changes: [] };
  press("Check again");
  await shows("Starts a new branch");
  mocked.StartBuild.mockRejectedValue(new Error("claude was not found. Set its path in Settings"));
  press("Start build");
  await shows("Claude was not found. Set its path in Settings");
});

test("shows the branch to merge after a pass", async () => {
  builds = [build("passed", { reason: "Every goal already passed, so the agent did not run" })];
  start();
  await shows("the agent did not run. The build pushed and merged nothing.");
  expect(document.body.textContent).toContain("git switch main\ngit merge factory/20261227-100000");
  press("Open the Git tab");
  expect(openGit).toHaveBeenCalled();
});

test("lists the failed goals with their last output", async () => {
  const checks = [result("compiles", true), result("greets", false)];
  builds = [
    build("failed", {
      reason: "1 of 2 goals still fail after the last attempt",
      attempts: [attempt(1, checks), attempt(2, checks, { commit: "", agent: "timed out" as Attempt["agent"] })],
    }),
  ];
  start();
  await shows("1 of 2 goals still fail after the last attempt");
  await shows("output of greets in round 2");
  expect(pageText()).toContain("Failed, exit code 2");
  expect(pageText()).toMatch(/Agent timed out,\s*no changes committed/);
  expect(mocked.CheckOutput).not.toHaveBeenCalledWith("game", "20261227-100000", 2, "compiles");
});

test("shows an earlier build", async () => {
  builds = [build("passed"), build("failed", { id: "20261226-090000", branch: "factory/20261226-090000", reason: "no login" })];
  start();
  await shows("Every goal passes");
  const select = document.querySelector("select")!;
  select.value = "20261226-090000";
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await shows("No login".toLowerCase());
  await hides("Every goal passes");
  await vi.waitFor(() => expect(mocked.BuildLog).toHaveBeenLastCalledWith("game", "20261226-090000", 0));
});

test("leads to the spec while it is not approved", async () => {
  review = { ...review, state: "none" as Review["state"] };
  start();
  await shows("The spec and goals are not approved yet");
  expect(button("Start build")).toBeUndefined();
  press("Open the spec");
  expect(openSpec).toHaveBeenCalled();

  review = { ...review, state: "changed" as Review["state"] };
  emit({});
  await shows("The spec or goals changed after you approved them");
});
