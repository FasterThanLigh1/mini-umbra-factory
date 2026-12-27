## Why

Building small hobby projects with a coding agent means babysitting it: re-prompting, checking whether "done" is really done, and juggling several folders. Umbra Factory is a personal macOS app that turns an approved spec into working code by looping an installed coding CLI until checks that the app runs itself all pass.

## What Changes

- New macOS desktop app that manages many projects, each a normal folder with a Git repository.
- Each project moves through three steps, each driven by an editable Markdown file in `<project>/.factory/`:
  1. **Spec** (`plan.md`): the only step with a chat. It produces `spec.md` and `goals.json`, which the user approves.
  2. **Build/test** (`build.md`): an unattended loop of agent run, app-run checks and commit, until every goal passes or a limit is reached.
  3. **Deploy** (`deploy.md`): one agent run on the commit that passed, only after the user presses Approve.
- The app runs the user's installed Claude Code or OpenCode CLI. It has no agent of its own and never handles logins or API keys.
- Approved goals are kept outside the project, and the app decides pass or fail only from check results.
- Builds happen on their own Git branch. The app never pushes or merges.
- Different projects can run at the same time, with at most one active operation per project.
- A control room shows every project on an isometric factory floor, plus what needs the user's attention.

Out of scope for this change: other platforms, other agent CLIs, a database, accounts or sync, scheduling, automatic merge or pull requests, Git worktrees, spending limits, and code signing or notarization.

## Capabilities

### New Capabilities

- `project-management`: create, add, list and remove projects, prepare their Git repository and `.factory/` files, and edit those files.
- `app-settings`: find, check and store CLI paths, permission level, model and limits.
- `agent-runner`: run Claude Code or OpenCode as a child process with live output, timeouts and a reliable stop.
- `spec-chat`: chat with the agent to produce the spec and goals, validate them, and record the user's approval.
- `build-loop`: the attempt loop with app-run checks, protected goals, limits and Git rules.
- `deploy`: the approval gate and the single deploy run.
- `control-room`: overview of all projects, the factory floor and attention items.

### Modified Capabilities

None. There are no existing specs.

## Impact

- **Code**: everything is new. Go core packages, a thin Wails layer and a Svelte frontend, in this repository.
- **Dependencies**: Wails v3, Svelte 5, TypeScript, Vite, Tailwind CSS, and kitbash-ui component source copied into the repository.
- **Tools to install**: the `wails3` CLI is not on this Mac yet. Claude Code, OpenCode, Go, Node and Git are.
- **User's machine**: writes app data under `~/Library/Application Support/umbra-factory/`. In each project it adds `.factory/`, one line in the repository's local exclude file, and `factory/*` branches with commits.
- **Cost**: agent runs use the user's own CLI subscription or API credit. Parallel builds use it faster.
