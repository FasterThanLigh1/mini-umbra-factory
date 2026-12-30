import { State } from "../bindings/umbra-factory/internal/overview/models";
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import App from "./App.svelte";
import * as api from "./lib/api";
import type { AddResult, FactoryEvent, Project, ProjectSettings, ProjectStatus, Review, Settings, StepFile } from "./lib/api";
import { drafts } from "./lib/drafts.svelte";

vi.mock("./lib/api", () => ({
  PickFolder: vi.fn(),
  ProjectStatuses: vi.fn(),
  ActiveOperations: vi.fn(),
  ChatTranscript: vi.fn(),
  QuestionTranscript: vi.fn(),
  ReviewSpec: vi.fn(),
  ApproveSpec: vi.fn(),
  StopOperation: vi.fn(),
  ListBuilds: vi.fn(),
  PreviewBuild: vi.fn(),
  ListDeploys: vi.fn(),
  PreviewDeploy: vi.fn(),
  CreateProject: vi.fn(),
  AddProject: vi.fn(),
  RemoveProject: vi.fn(),
  ReadFile: vi.fn(),
  SaveFile: vi.fn(),
  StartupWarnings: vi.fn(),
  SetUnsaved: vi.fn(),
  LoadSettings: vi.fn(),
  SaveSettings: vi.fn(),
  FindCLI: vi.fn(),
  CLIVersion: vi.fn(),
  LoadProjectSettings: vi.fn(),
  SaveProjectSettings: vi.fn(),
  onFactoryEvent: vi.fn(),
}));

// The bindings return Wails' cancellable promises. The app only awaits them, so plain ones do here.
type WithPlainPromise<F> = F extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : F;
const mocked = api as unknown as {
  [K in keyof typeof api]: Mock<Extract<WithPlainPromise<(typeof api)[K]>, (...args: never[]) => unknown>>;
};

let app: ReturnType<typeof mount> | undefined;
let projects: Project[];
/** What differs from a new project, by project id. */
let states: Record<string, Partial<ProjectStatus>>;
let handlers: ((event: FactoryEvent) => void)[];
let disk: Record<string, string>;

function stepFile(name: string): StepFile {
  const text = disk[name];
  return text === undefined
    ? { name, text: "", hash: "", exists: false }
    : { name, text, hash: `hash of ${text}`, exists: true };
}

function project(id: string, missing = false): Project {
  return { id, name: id, path: `/work/${id}`, missing };
}

function statusOf(project: Project): ProjectStatus {
  return {
    project,
    state: project.missing ? State.Missing : State.Drafting,
    active: false,
    answering: false,
    pushing: false,
    attempt: 0,
    maxAttempts: 5,
    end: "" as ProjectStatus["end"],
    reason: "",
    ...states[project.id],
  };
}

beforeEach(() => {
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  projects = [project("game"), project("site")];
  disk = { "plan.md": "the plan", "build.md": "the build", "deploy.md": "the deploy" };
  states = {};
  handlers = [];
  mocked.ProjectStatuses.mockImplementation(async () => projects.map(statusOf));
  mocked.onFactoryEvent.mockImplementation((handler) => {
    handlers.push(handler);
    return () => (handlers = handlers.filter((h) => h !== handler));
  });
  mocked.ActiveOperations.mockResolvedValue({ seq: 1, active: [] });
  mocked.ChatTranscript.mockResolvedValue([]);
  mocked.QuestionTranscript.mockResolvedValue([]);
  mocked.ReviewSpec.mockImplementation(
    async () =>
      ({
        state: "none",
        spec: { name: "spec.md", text: "the spec", hash: "s", exists: true },
        goals: { name: "goals.json", text: "the goals", hash: "g", exists: true },
        list: [{ id: "runs", title: "It runs", check: "./run" }],
        problem: "",
        approvedSpec: "",
        approvedGoals: "",
      }) as Review,
  );
  mocked.StopOperation.mockResolvedValue(undefined);
  mocked.ListBuilds.mockResolvedValue([]);
  mocked.PreviewBuild.mockResolvedValue({ branch: "main", commit: "abc", changes: [], problem: "" });
  mocked.ListDeploys.mockResolvedValue([]);
  mocked.PreviewDeploy.mockResolvedValue({
    branch: "factory/1",
    commit: "abc",
    build: "1",
    instructions: { name: "deploy.md", text: "copy it", hash: "d", exists: true },
    changes: [],
    problem: "",
  });
  mocked.ReadFile.mockImplementation(async (_id: string, name: string) => stepFile(name));
  mocked.SaveFile.mockImplementation(async (_id: string, name: string, text: string, baseHash: string) => {
    const saved = stepFile(name).hash === baseHash;
    if (saved) disk[name] = text;
    return { saved, file: stepFile(name) };
  });
  mocked.StartupWarnings.mockResolvedValue([]);
  mocked.SetUnsaved.mockResolvedValue(undefined);
  mocked.LoadSettings.mockImplementation(async () => {
    const config = { path: "", model: "", permission: "auto", allowedTools: null };
    return { cli: "claude", claude: { ...config, path: "/bin/claude" }, opencode: config } as Settings;
  });
  mocked.SaveSettings.mockResolvedValue(undefined);
  mocked.CLIVersion.mockImplementation(async (path: string) => {
    if (path.startsWith("/bin/")) return `${path} 1.0`;
    throw new Error("no such file");
  });
  mocked.LoadProjectSettings.mockImplementation(
    async () => ({ cli: "", maxAttempts: 5, timeoutMinutes: 30, mainBranch: "main", pushBranch: "" }) as ProjectSettings,
  );
  mocked.SaveProjectSettings.mockResolvedValue(undefined);
});

afterEach(async () => {
  if (app) await unmount(app);
  app = undefined;
  for (const key of Object.keys(drafts)) delete drafts[key];
  vi.resetAllMocks();
});

async function settle() {
  await new Promise((resolve) => setTimeout(resolve));
  flushSync();
}

async function start() {
  app = mount(App, { target: document.body });
  await settle();
}

function find(selector: string, text: string): HTMLElement {
  const match = [...document.querySelectorAll<HTMLElement>(selector)].find((e) => e.textContent?.includes(text));
  if (!match) throw new Error(`no ${selector} with "${text}" in: ${document.body.textContent}`);
  return match;
}

async function click(text: string, within = "") {
  find(`${within} button`, text).click();
  await settle();
}

/** Opens a file of a project, which itself opens at its current step. */
async function openFile(id: string, name = "plan.md") {
  await click(id, "nav");
  await showFile(name);
}

const STEP_OF: Record<string, string> = { "build.md": "Build", "deploy.md": "Deploy" };

/** Opens a file of the project that is shown, inside the step that uses it. */
async function showFile(name: string) {
  await click(STEP_OF[name] ?? "Spec", '[role="tablist"]');
  find('[role="tabpanel"] fieldset label', name).querySelector("input")!.click();
  await settle();
}

function editor(): HTMLTextAreaElement {
  const element = document.querySelector("textarea");
  if (!element) throw new Error("no editor");
  return element;
}

async function type(element: HTMLInputElement | HTMLTextAreaElement, text: string) {
  element.value = text;
  element.dispatchEvent(new Event("input", { bubbles: true }));
  await settle();
}

const pageText = () => document.body.textContent ?? "";

test("offers to create or add when there are no projects", async () => {
  projects = [];
  await start();
  expect(pageText()).toContain("No projects yet");
  find("main button", "New project");
  find("main button", "Add folder");
});

test("shows why the list cannot be read", async () => {
  mocked.ProjectStatuses.mockRejectedValue(new Error("read projects.json: broken"));
  await start();
  expect(find('[role="alert"]', "broken").textContent).toContain("Read projects.json: broken");
  expect(pageText()).not.toContain("No projects yet");
});

test("creates a project and opens it", async () => {
  mocked.PickFolder.mockResolvedValue("/work");
  mocked.CreateProject.mockImplementation(async (_parent: string, name: string) => {
    projects = [...projects, project(name)];
    return project(name);
  });
  await start();
  await click("New…");
  await click("Choose…", "dialog");
  await type(document.querySelector<HTMLInputElement>("dialog input")!, "robot");
  document.querySelector("dialog form")!.dispatchEvent(new SubmitEvent("submit", { cancelable: true }));
  await settle();
  expect(mocked.CreateProject).toHaveBeenCalledWith("/work", "robot");
  expect(document.querySelector("dialog")).toBeNull();
  find("h2", "robot");
});

test("keeps the dialog open and shows git's message when creating fails", async () => {
  mocked.PickFolder.mockResolvedValue("/work");
  mocked.CreateProject.mockRejectedValue(new Error("Author identity unknown"));
  await start();
  await click("New…");
  document.querySelector("dialog form")!.dispatchEvent(new SubmitEvent("submit", { cancelable: true }));
  await settle();
  find('dialog [role="alert"]', "Author identity unknown");
});

test("adds a folder without a repository only after confirmation", async () => {
  mocked.PickFolder.mockResolvedValue("/work/old");
  mocked.AddProject.mockImplementation(async (_path: string, confirmed: boolean) => {
    if (!confirmed) return { project: null, need: "repository", alreadyListed: false } as AddResult;
    projects = [...projects, project("old")];
    return { project: project("old"), need: "", alreadyListed: false } as AddResult;
  });
  await start();
  await click("Add folder…");
  expect(mocked.AddProject.mock.calls).toEqual([["/work/old", false]]);
  find("dialog", "no Git repository");
  await click("Create repository and commit", "dialog");
  expect(mocked.AddProject.mock.calls[1]).toEqual(["/work/old", true]);
  find("h2", "old");
});

test("does nothing when the folder picker is cancelled", async () => {
  mocked.PickFolder.mockResolvedValue("");
  await start();
  await click("Add folder…");
  expect(mocked.AddProject).not.toHaveBeenCalled();
});

test("removes a project after confirmation", async () => {
  mocked.RemoveProject.mockImplementation(async (id: string) => {
    projects = projects.filter((p) => p.id !== id);
  });
  await start();
  await click("game", "nav");
  await click("Remove…");
  expect(mocked.RemoveProject).not.toHaveBeenCalled();
  await click("Remove from list", "dialog");
  expect(mocked.RemoveProject).toHaveBeenCalledWith("game");
  expect(find("nav", "site").textContent).not.toContain("game");
});

test("shows why a busy project cannot be removed", async () => {
  mocked.RemoveProject.mockRejectedValue(new Error("this project is busy. Stop it before removing it"));
  await start();
  await click("game", "nav");
  await click("Remove…");
  await click("Remove from list", "dialog");
  find('dialog [role="alert"]', "Stop it before removing it");
});

test("marks a missing project and offers no editor for it", async () => {
  projects = [project("gone", true), project("site")];
  await start();
  await click("gone", "nav");
  expect(pageText()).toContain("The project folder is missing");
  expect(document.querySelector("textarea")).toBeNull();
  await openFile("site");
  expect(editor().value).toBe("the plan");
});

test("saves an edit", async () => {
  await start();
  await click("game", "nav");
  await showFile("build.md");
  await type(editor(), "a better build");
  await click("Save");
  expect(disk["build.md"]).toBe("a better build");
  expect(find("button", "Save")).toHaveProperty("disabled", true);
});

test("keeps unsaved text when switching file and project", async () => {
  await start();
  await openFile("game");
  await type(editor(), "half a thought");
  await showFile("build.md");
  await openFile("site");
  expect(editor().value).toBe("the plan");
  await openFile("game");
  expect(editor().value).toBe("half a thought");
});

test("shows only the steps as tabs, and marks the step and the file with unsaved text", async () => {
  await start();
  await openFile("game");
  const tabs = () => [...document.querySelectorAll('[role="tab"]')].map((e) => e.textContent!.trim());
  expect(tabs()).toEqual(["Spec", "Build", "Deploy", "Git", "Chat"]);
  await type(editor(), "half a thought");
  expect(tabs()).toEqual(["Spec•, unsaved", "Build", "Deploy", "Git", "Chat"]);
  find('[role="tabpanel"] fieldset label', "plan.md •");
  await click("Git", '[role="tablist"]');
  await click("Spec", '[role="tablist"]');
  expect(editor().value).toBe("half a thought");
});

test("lets the user reload a file that changed outside the app", async () => {
  await start();
  await openFile("game");
  await type(editor(), "mine");
  disk["plan.md"] = "theirs";
  await click("Save");
  expect(disk["plan.md"]).toBe("theirs");
  expect(editor().value).toBe("mine");
  await click("Reload");
  expect(editor().value).toBe("theirs");
  expect(pageText()).not.toContain("changed outside");
});

test("lets the user overwrite a file that changed outside the app", async () => {
  await start();
  await openFile("game");
  await type(editor(), "mine");
  disk["plan.md"] = "theirs";
  await click("Save");
  await click("Overwrite");
  expect(disk["plan.md"]).toBe("mine");
  expect(pageText()).not.toContain("changed outside");
});

function control<T extends HTMLElement>(label: string, within = "dialog"): T {
  const id = (find(`${within} label`, label) as HTMLLabelElement).htmlFor;
  return document.getElementById(id) as T;
}

async function choose(label: string, value: string, within?: string) {
  const select = control<HTMLSelectElement>(label, within);
  select.value = value;
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
}

async function submit() {
  document.querySelector("dialog form")!.dispatchEvent(new SubmitEvent("submit", { cancelable: true }));
  await settle();
}

const claude = '[aria-label="Claude Code"]';
const openCode = '[aria-label="OpenCode"]';

test("shows the warnings of the launch", async () => {
  mocked.StartupWarnings.mockResolvedValue(["The login shell did not answer"]);
  await start();
  expect(pageText()).toContain("The login shell did not answer");
  await click("Dismiss");
  expect(pageText()).not.toContain("The login shell did not answer");
});

test("tells the app about unsaved edits, so that it can ask before quitting", async () => {
  await start();
  await openFile("game");
  expect(mocked.SetUnsaved).toHaveBeenLastCalledWith(false);
  await type(editor(), "half a thought");
  expect(mocked.SetUnsaved).toHaveBeenLastCalledWith(true);
  await click("Save");
  expect(mocked.SetUnsaved).toHaveBeenLastCalledWith(false);
});

test("shows the version of a CLI, or why its path does not work", async () => {
  mocked.FindCLI.mockResolvedValue("/bin/opencode");
  await start();
  await click("Settings…");
  expect(find(claude, "").textContent).toContain("Works: /bin/claude 1.0");
  const path = control<HTMLInputElement>("Path", claude);
  await type(path, "/wrong");
  path.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
  find(`${claude} [role="alert"]`, "No such file");
  await click("Detect", openCode);
  expect(mocked.FindCLI).toHaveBeenCalledWith("opencode");
  expect(find(openCode, "").textContent).toContain("Works: /bin/opencode 1.0");
});

test("saves settings with one allowed tool per line", async () => {
  await start();
  await click("Settings…");
  await choose("Permissions", "allowlist", claude);
  await type(control<HTMLTextAreaElement>("Allowed tools", claude), "Edit\n\n Bash(npm test *) \n");
  await submit();
  const saved = mocked.SaveSettings.mock.calls[0]![0];
  expect(saved.claude).toMatchObject({ permission: "allowlist", allowedTools: ["Edit", "Bash(npm test *)"] });
  expect(document.querySelector("dialog")).toBeNull();
});

test("skips permission checks only after confirmation", async () => {
  await start();
  await click("Settings…");
  await choose("Permissions", "bypass", claude);
  await submit();
  expect(mocked.SaveSettings).not.toHaveBeenCalled();
  find("dialog", "any command on this Mac");
  await click("Skip all checks", "dialog");
  expect(mocked.SaveSettings.mock.calls[0]![0].claude.permission).toBe("bypass");
  expect(document.querySelector("dialog")).toBeNull();
});

test("saves the settings of a project", async () => {
  await start();
  await click("game", "nav");
  await click("Project settings…");
  await choose("Agent", "opencode");
  await type(control<HTMLInputElement>("Maximum attempts"), "8");
  await type(control<HTMLInputElement>("Push branch"), " f/1 ");
  await submit();
  expect(mocked.SaveProjectSettings).toHaveBeenCalledWith("game", {
    cli: "opencode",
    maxAttempts: 8,
    timeoutMinutes: 30,
    mainBranch: "main",
    pushBranch: "f/1",
  });
});

test("keeps the dialog open when a limit is refused", async () => {
  mocked.SaveProjectSettings.mockRejectedValue(new Error("the time limit must be between 1 and 1440 minutes"));
  await start();
  await click("game", "nav");
  await click("Project settings…");
  await type(control<HTMLInputElement>("Time limit"), "");
  await submit();
  expect(mocked.SaveProjectSettings.mock.calls[0]![1].timeoutMinutes).toBe(0);
  find('dialog [role="alert"]', "between 1 and 1440 minutes");
});

/** Waits for something that only appears after an event, as repeated reads are kept apart. */
const eventually = (check: () => void) =>
  vi.waitFor(() => {
    flushSync();
    check();
  });

const emit = (type: string, project: string, error?: string) =>
  handlers.forEach((handler) => handler({ seq: 1, project, kind: "build", type, error } as FactoryEvent));

const panel = (title: string) => {
  const heading = find("main h2", title);
  return heading.closest("section") ?? heading.parentElement!.parentElement!;
};

const names = () => [...document.querySelectorAll("main [aria-label]")].map((e) => e.getAttribute("aria-label"));

test("lists every project with its step, state and attempt", async () => {
  states = {
    game: { state: State.Working, active: true, attempt: 2 },
    site: { state: State.Passed },
  };
  await start();
  expect(find("nav button", "game").textContent).toContain("Build · Attempt 2 of 5: agent working");
  expect(find("nav button", "site").textContent).toContain("Approval · Waiting for your approval");
});

test("moves a project on the floor when an event says that something changed", async () => {
  states = { game: { state: State.Working, active: true, attempt: 1 } };
  await start();
  expect(names()).toContain("game, running, at Build");
  states = { game: { state: State.Checking, active: true, attempt: 1 } };
  emit("changed", "game");
  await eventually(() =>
    expect(find("nav button", "game").textContent).toContain("Build · Attempt 1 of 5: checking goals"),
  );
  expect(names()).toContain("game, running, at Build");
  states = { game: { state: State.BuildFailed } };
  emit("finished", "game");
  await eventually(() => expect(names()).toContain("game, failed, at Build"));
});

test("does not read everything again for each line of output", async () => {
  await start();
  await new Promise((resolve) => setTimeout(resolve, 250));
  const reads = mocked.ProjectStatuses.mock.calls.length;
  emit("output", "game");
  await new Promise((resolve) => setTimeout(resolve, 250));
  expect(mocked.ProjectStatuses.mock.calls.length).toBe(reads);
});

test.each([
  [State.Drafting, "Spec"],
  [State.Reviewing, "Spec"],
  [State.Ready, "Build"],
  [State.BuildFailed, "Build"],
  [State.Passed, "Deploy"],
  [State.Deployed, "Deploy"],
])("opens a project that is %s at the %s step", async (state, tab) => {
  states = { game: { state } };
  await start();
  await click("game", "nav");
  expect(document.querySelector('[role="tab"][aria-selected="true"]')?.textContent?.trim()).toMatch(new RegExp(`^${tab}`));
});

test("leads from a passed build to its deploy, until that is handled", async () => {
  states = { game: { state: State.Passed } };
  await start();
  expect(panel("Waiting for you").textContent).toContain("game: deploy to approve");
  await click("Review deploy", "main");
  expect(document.querySelector('[role="tab"][aria-selected="true"]')?.textContent?.trim()).toMatch(/^Deploy/);
  states = { game: { state: State.Deploying, active: true } };
  await click("Control room", "nav");
  await eventually(() => expect(panel("Waiting for you").textContent).toContain("Nothing is waiting for you"));
});

test("shows how much waits for the user next to the control room and the tabs, until it is handled", async () => {
  const numbers = (selector: string) =>
    [...document.querySelectorAll(selector)].map((e) => e.textContent!.trim()).filter((text) => /\d/.test(text));
  states = { game: { state: State.Passed }, site: { state: State.Reviewing } };
  await start();
  expect(numbers("nav > button")).toEqual(["Control room 2 waiting for you"]);
  await click("game", "nav");
  expect(numbers('[role="tab"]')).toEqual(["Deploy1 waiting for you"]);
  states = { game: { state: State.Deploying, active: true }, site: { state: State.Reviewing } };
  emit("started", "game");
  await eventually(() => expect(numbers('[role="tab"]')).toEqual([]));
  expect(numbers("nav > button")).toEqual(["Control room 1 waiting for you"]);
});

test("stops only the chosen operation", async () => {
  states = {
    game: { state: State.Working, active: true, attempt: 1 },
    site: { state: State.Checking, active: true, attempt: 1 },
  };
  await start();
  const item = [...panel("Running now").querySelectorAll("li")].find((li) => li.textContent?.includes("site"))!;
  [...item.querySelectorAll("button")].find((b) => b.textContent?.includes("Stop"))!.click();
  await settle();
  expect(mocked.StopOperation.mock.calls).toEqual([["site"]]);
});

test("updates the list after an approval, which is no operation", async () => {
  states = { game: { state: State.Reviewing } };
  mocked.ApproveSpec.mockImplementation(async (id: string) => {
    states = { game: { state: State.Ready } };
    return { approved: true, review: { ...(await mocked.ReviewSpec(id)), state: "approved" } as Review };
  });
  await start();
  await click("game", "nav");
  await click("Approve", "main");
  await eventually(() => expect(find("nav button", "game").textContent).toContain("Approved, not built yet"));
});

test("shows an error of a project that is not open, with its name", async () => {
  await start();
  emit("finished", "site", "the disk is full");
  await eventually(() => find('[role="alert"]', "site: the disk is full"));
});
