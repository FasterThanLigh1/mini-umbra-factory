Work on one group at a time. At the end of each group: run the tests, tick the tasks, and stop for review.

## 1. Scaffold

- [x] 1.1 Install `wails3` v3.2.0 and confirm that `wails3 doctor` reports no missing requirement
- [x] 1.2 Generate the Svelte + TypeScript template in a temporary folder and move it into the repository without touching `openspec/`, `.claude/` or `.opencode/`; pin Wails versions and add `.gitignore`
- [x] 1.3 Add Tailwind CSS and install the kitbash-ui Svelte components from the commit pinned in design.md, with dark theme and fonts
- [x] 1.4 Show an app frame and a sample factory floor in the real app window, and check rendering, animation and clicks there
- [x] 1.5 Set up `go test -race ./...`, `go vet`, Vitest and `svelte-check` behind one documented command
- [x] 1.6 Package the `.app`, open it from Finder, and write a short README with the dev, test and package commands

## 2. Projects

- [x] 2.1 `store`: app data paths, permissions, atomic JSON writes and append-only logs, with tests
- [x] 2.2 `git`: repository root, status, first commit, current branch and local exclude, tested on temporary repositories
- [x] 2.3 `project`: create, add, list, remove and missing folders, covering every scenario in the project-management spec
- [x] 2.4 Default `plan.md`, `build.md` and `deploy.md`, created only when missing; reading and saving with change detection
- [x] 2.5 `desktop` service with folder picker (confirm the Wails directory dialog API first) and generated TypeScript bindings
- [x] 2.6 Project list, new/add/remove dialogs and step file editor in the UI

## 3. Agent runner

- [x] 3.1 `proc`: process groups, streamed output, timeout, stop and left-over cleanup, tested with the fake CLI (hangs, ignores SIGTERM, starts children)
- [x] 3.2 `settings`: login shell environment, CLI detection and version check, limits, permission levels and validation, with tests
- [x] 3.3 Record real output from both CLIs in a throwaway repository (success, tool use, error, denial), remove personal data, and save it as test fixtures with the CLI versions
- [x] 3.4 `agent`: Runner interface, in-process fake, Claude Code and OpenCode commands and parsers, tested against the fixtures
- [x] 3.5 Confirm with real runs that Stop ends commands started by each CLI, including OpenCode with `--standalone`; update design.md if not
- [x] 3.6 `factory`: one operation per project, parallel projects, stop, interrupted state on launch, with race tests
- [x] 3.7 Settings screen, and the confirm-and-stop flow when quitting

## 4. Build loop

- [x] 4.1 `goals`: parsing, validation, approval copies and hashes, with tests
- [x] 4.2 `check`: run commands with time limits and stored output, with tests
- [x] 4.3 Extend `git`: clean check, new branch, commit all, branch verification and push block, with tests that real pushes to local remotes fail, with and without a separate push URL
- [x] 4.4 `build`: start conditions, baseline, attempts, prompt, commits, limits, stop and history, with a fake-agent test for every scenario in the build-loop spec
- [x] 4.5 Build screen: starting point, Start and Stop, attempts, goal states, live log and past builds
- [x] 4.6 Temporary approve action for a hand-written spec and goals, so the loop can be used before the chat exists
- [x] 4.7 One real build of a tiny project with each CLI, with the results noted for review
- [x] 4.8 `awake`: keep the Mac awake while an operation is active, confirmed by a real test with the display off

## 5. Spec chat

- [x] 5.1 Confirm Claude Code's edit rule syntax for limiting writes to `.factory/`, and what OpenCode allows
- [x] 5.2 `spec`: first and follow-up turns, saved transcript, new conversation, CLI change and warning about other changed files, tested with the fake agent
- [x] 5.3 Chat screen with live replies, Stop, and the spec and goals beside it with every check command visible
- [x] 5.4 Validation errors with "ask the agent to fix it"
- [x] 5.5 Approval view with changed-while-reviewing protection, difference view and restore; remove the temporary action from 4.6
- [x] 5.6 One real conversation with each CLI, from idea to approved goals

## 6. Deploy

- [x] 6.1 `deploy`: conditions, approval bound to instructions and commit, single run, stop and records, with a fake-agent test for every scenario in the deploy spec
- [x] 6.2 Deploy screen: what will run, Approve, live output, and a result marked as not verified by the app
- [x] 6.3 One real deploy that only copies files to a local folder, with each CLI

## 7. Control room

- [x] 7.1 Derived project state in Go and the single status mapping in TypeScript, with a test for every row of the table in design.md
- [x] 7.2 Factory floor driven by live events, with movement between stations and the rework path
- [x] 7.3 Project list, attention items, stop and empty state
- [x] 7.4 Check with several projects running in parallel using the fake CLI, then with real builds
- [ ] 7.5 Full pass over all spec scenarios in the packaged app opened from Finder; finish the README, including the known limits from design.md
- [x] 7.6 Number of waiting items next to the control room entry and the Spec, Build and Deploy tabs
