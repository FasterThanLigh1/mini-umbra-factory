import { expect, test } from "vitest";
import { End, State } from "../../bindings/umbra-factory/internal/overview/models";
import type { ProjectStatus } from "./api";
import { attentionOf, floorOf, placeOf, placeText, waitingCount } from "./project-state";

const status = (state: State, fields: Partial<ProjectStatus> = {}, name = "game", path = `/work/${name}`): ProjectStatus => ({
  project: { id: path, name, path, missing: state === State.Missing },
  state,
  active: false,
  answering: false,
  pushing: false,
  attempt: 0,
  maxAttempts: 5,
  end: End.$zero,
  reason: "",
  ...fields,
});

test.each([
  [status(State.Drafting), "Spec", "idle", "spec"],
  [status(State.Replying), "Spec", "running", "spec"],
  [status(State.Reviewing), "Spec", "blocked", "spec"],
  [status(State.Ready), "Build", "queued", "build"],
  [status(State.Working, { attempt: 1 }), "Build", "running", "build"],
  [status(State.Checking, { attempt: 1 }), "Build", "running", "build"],
  [status(State.BuildFailed, { end: End.Failed }), "Build", "failed", "build"],
  [status(State.BuildFailed, { end: End.Stopped }), "Build", "failed", "build"],
  [status(State.BuildFailed, { end: End.Interrupted }), "Build", "failed", "build"],
  [status(State.Passed), "Approval", "blocked", "deploy"],
  [status(State.Deploying), "Deploy", "running", "deploy"],
  [status(State.DeployFailed, { end: End.Failed }), "Deploy", "failed", "deploy"],
  [status(State.DeployFailed, { end: End.Stopped }), "Deploy", "failed", "deploy"],
  [status(State.DeployFailed, { end: End.Interrupted }), "Deploy", "failed", "deploy"],
  [status(State.Deployed), "Deploy", "done", "deploy"],
])("$state $end is at $1 as $2", (given, station, lamp, tab) => {
  expect(placeOf(given)).toMatchObject({ station, status: lamp, tab });
});

test("says how something ended", () => {
  expect(placeText(status(State.BuildFailed, { end: End.Interrupted }))).toBe("Build · Build interrupted");
  expect(placeText(status(State.DeployFailed, { end: End.Stopped }))).toBe("Deploy · Deploy stopped");
  expect(placeText(status(State.Checking))).toBe("Build · Before the first attempt: checking goals");
});

test("shows an answer where the project is, and keeps what waits at its own tab", () => {
  const answering = status(State.Passed, { active: true, answering: true });
  expect(placeOf(answering)).toMatchObject({ station: "Approval", status: "running", tab: "chat" });
  expect(waitingCount([answering], "deploy")).toBe(1);
  expect(waitingCount([answering], "chat")).toBe(0);
  expect(floorOf([answering]).stations[2]).toMatchObject({ label: "Approval", status: "running", agents: 1 });
});

test("shows a push where the project is, without an agent", () => {
  const pushing = status(State.Deployed, { active: true, pushing: true });
  expect(placeOf(pushing)).toMatchObject({ station: "Deploy", status: "running", tab: "git" });
  expect(placeText(pushing)).toBe("Deploy · Pushing to the remote");
  expect(floorOf([pushing]).stations[3]).toMatchObject({ label: "Deploy", status: "running", agents: 0 });
});

test("keeps projects that are not available off the floor", () => {
  const floor = floorOf([status(State.Missing), status(State.Unreadable, {}, "site")]);
  expect(floor.items).toEqual([]);
  expect(placeText(status(State.Missing))).toBe("Folder missing");
});

test("shows nothing as running without an operation", () => {
  const idle = [State.Drafting, State.Reviewing, State.Ready, State.BuildFailed, State.Passed, State.DeployFailed, State.Deployed];
  const floor = floorOf(idle.map((state) => status(state, { attempt: 2 }, state)));
  expect([...floor.stations, ...floor.items].filter((part) => part.status === "running")).toEqual([]);
});

test("a station shows the strongest status of its projects", () => {
  const { stations } = floorOf([
    status(State.Drafting, {}, "a"),
    status(State.Reviewing, {}, "b"),
    status(State.Replying, {}, "c"),
  ]);
  expect(stations[0]).toMatchObject({ label: "Spec", status: "running", agents: 1 });
});

test("tells projects with the same name apart, and from the stations", () => {
  const { items, stations, projects } = floorOf([
    status(State.Drafting, {}, "Build", "/a/Build"),
    status(State.Drafting, {}, "Build", "/b/Build"),
    status(State.Drafting, {}, "Deploy"),
  ]);
  const ids = [...items, ...stations].map(({ id }) => id);
  expect(new Set(ids).size).toBe(ids.length);
  expect(projects.get("Build (/b/Build)")?.project.path).toBe("/b/Build");
});

test("asks for the user where something waits, but not for what the user stopped", () => {
  const items = attentionOf([
    status(State.Reviewing, {}, "a"),
    status(State.Passed, {}, "b"),
    status(State.BuildFailed, { end: End.Failed, reason: "2 goals fail" }, "c"),
    status(State.BuildFailed, { end: End.Interrupted }, "d"),
    status(State.DeployFailed, { end: End.Interrupted }, "e"),
    status(State.BuildFailed, { end: End.Stopped }, "f"),
    status(State.DeployFailed, { end: End.Stopped }, "g"),
    status(State.Working, { active: true }, "h"),
    status(State.Drafting, {}, "i"),
    status(State.Deployed, {}, "j"),
  ]);
  expect(items.map(({ title }) => title)).toEqual([
    "a: spec to approve",
    "b: deploy to approve",
    "c: build failed",
    "d: build interrupted",
    "e: deploy interrupted",
  ]);
  expect(items[2]!.detail).toBe("2 goals fail");
});

test("counts what waits, in all and per tab", () => {
  const all = [
    status(State.Reviewing, {}, "a"),
    status(State.Passed, {}, "b"),
    status(State.DeployFailed, { end: End.Failed }, "c"),
    status(State.BuildFailed, { end: End.Stopped }, "d"),
  ];
  expect(waitingCount(all)).toBe(3);
  expect([waitingCount(all, "spec"), waitingCount(all, "build"), waitingCount(all, "deploy")]).toEqual([1, 0, 2]);
});
