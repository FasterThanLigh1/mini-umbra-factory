## Context

See proposal.md for motivation. The repository has no app code yet. Facts that shape the design, checked on 26 December 2026 against current docs and local `--help` output:

- Wails v3 is stable; v3.2.0 is the latest release. `wails3` is not installed on this Mac.
- kitbash-ui is not an npm package. The shadcn CLI copies its source into the project. Its Svelte set includes `FactoryFloor`, chat, log and status components, and it allows six statuses only: `idle`, `queued`, `running`, `blocked`, `failed`, `done`.
- Claude Code (2.1.358) prints newline-delimited JSON with `-p --output-format stream-json --verbose`. A result can be an error even when its subtype says `success`.
- OpenCode (2.6.7) has `run --format json`. By default its tools run in a shared background server, so killing the client would not stop them. `--standalone` uses a private server. I found no documentation of its JSON event format.
- Both CLIs run with the user's own file access.

## Goals / Non-Goals

**Goals:**

- All rules (loop, goals, Git, approvals) live in plain Go packages that `go test` covers without Wails, a network or a real agent.
- Differences between the CLIs stay inside one package.
- A crash never loses an approval or leaves a half-written state file.

**Non-Goals:**

- Sandboxing the agent. The app reduces accidents; it is not a security boundary.
- A plugin system for more CLIs, or a general workflow engine. There are exactly three steps.

## Decisions

### 1. Layout: plain core, thin Wails layer

```
main.go                 Wails setup only
internal/
  desktop/              the only package besides main that imports Wails
  store/                app data paths, atomic JSON files, append-only logs
  settings/             settings, CLI detection, login shell environment
  project/              project list, .factory files
  overview/             derived state of every project, for the control room
  proc/                 child processes: groups, timeouts, stop
  git/                  small wrapper around the git command
  agent/                Runner interface, claude.go, opencode.go, fake
  goals/                goals.json parsing and validation, approvals
  check/                runs check commands
  awake/                keeps the Mac awake
  build/                the attempt loop
  spec/                 chat turns and transcript
  deploy/               deploy gate and run
  factory/              one operation per project, start/stop, event fan-out
frontend/src/
  kitbash/              copied components, not edited by hand
  lib/                  bindings wrapper, event store, status mapping
  views/                ControlRoom, Project (Spec, Build, Deploy), Settings
```

`internal/desktop` exposes one Wails service that calls `factory`. The core reports progress through a small callback interface, which `desktop` forwards as Wails events. *Alternative:* logic in Wails services. Less code, but it could not be tested without Wails.

### 2. State in files, step derived rather than stored

```
~/Library/Application Support/umbra-factory/     (folders 0700, files 0600)
  settings.json
  projects.json
  projects/<id>/
    settings.json
    approval.json  approved/spec.md  approved/goals.json
    chat.json      chat.jsonl
    builds/<id>/build.json   log.jsonl   checks/<attempt>-<goal>.txt
    deploys/<id>/deploy.json log.jsonl   deploy.md
```

JSON files are written to a temporary file and renamed. Logs are append-only. Stored output per check keeps the last 1 MB. A project's step and state are computed from these files plus the active operation, so there is no separate status that can disagree with them. On launch, any build or deploy still recorded as running becomes `interrupted`.

### 3. `.factory/` is excluded locally, not committed

Creating `.factory/` would make a clean repository dirty and block its own build. The app adds `.factory/` to the repository's local exclude file (located with `git rev-parse --git-path info/exclude`). This changes no tracked file, and the folder stays in place when branches switch.

If a project already tracks `.factory/`, the app leaves that alone, and edits there count as uncommitted changes like any others. *Alternative:* commit `.factory/` on the factory branch. Rejected because the files would then vanish when the user returns to `main` before merging.

### 4. One process helper for everything

`proc` starts each child in its own session, without a terminal, so a password prompt fails instead of hanging. Stop, timeout and app quit all use the same path: SIGTERM to every process of the run, 5 seconds of grace, then SIGKILL. The same happens after a normal exit, so a left-over dev server cannot influence the checks.

The process group alone is not enough: real runs in task group 3 showed that Claude Code starts each shell command in its own session, so a server left in the background survived. `proc` therefore finds the processes of a run in two ways: it follows the descendants of the child every 20 ms while it runs, and at the end it looks for processes that carry a random marker in their environment. macOS hides the environment of its own programs, so neither way is enough alone.

The app reads the user's environment once at launch from an interactive login shell, with a timeout, and keeps it only in memory. This makes nvm, goenv, Homebrew and exported API keys work when the app is opened from Finder. CLI paths are still stored as absolute paths in settings. *Alternative:* store a PATH string only. Rejected because a key exported in the shell profile would be missing.

### 5. Agent runner

```go
type Runner interface {
    Run(ctx context.Context, req Request, onEvent func(Event)) (Result, error)
}
```

`Request` has the folder, prompt, step, optional session, model and permission level. `Event` is text, tool activity, denial, error or raw line. `Result` has the session id, final text, error and cost if reported.

| | Claude Code | OpenCode |
|---|---|---|
| Base command | `claude -p --output-format stream-json --verbose` | `opencode run --format json --standalone` |
| Prompt | stdin | message argument |
| Continue chat | `--session-id`, then `--resume` | `--session` |
| Automatic (default) | `--permission-mode auto --permission-prompts none` | `--auto` |
| Allowlist | `--permission-mode acceptEdits` plus `--allowedTools` | no `--auto`; rules come from the user's OpenCode config |
| Spec chat, at every level | `--permission-mode dontAsk --allowedTools 'Edit(.factory/**)'` | `--agent` with an agent from `OPENCODE_CONFIG_CONTENT` that may edit only `.factory/` and may not run commands or start subagents |
| Bypass | `--permission-mode bypassPermissions` | not offered; `--auto` is already the most open mode |

`--bare` is not used, because it ignores the user's subscription login. The OpenCode event parser and the claim that `--standalone` makes Stop reliable are both based on recorded real runs in task group 3, not on assumptions. If a real run disproves either one, the design is updated before work continues.

There are two fakes: an in-process `Runner` for loop tests, and a small fake CLI executable that replays recorded output, hangs, ignores SIGTERM or starts children, for testing `proc` and the parsers.

### 6. Goals and approval

```json
{
  "version": 1,
  "goals": [
    { "id": "tests", "title": "All tests pass", "check": "go test ./...", "timeoutSeconds": 300 }
  ]
}
```

`timeoutSeconds` is optional. Checks run with `/bin/sh -c` in the project root.

Approve sends the hashes of what was on screen. The app re-reads both files, refuses if they differ, and otherwise stores the copies and their SHA-256 hashes. A build loads the approved content into memory at the start and uses only that. It compares the stored copy with the hash before each round of checks.

### 7. Build loop

```
preconditions -> new branch -> checks (baseline)
  all pass -> passed
  repeat up to maxAttempts:
    agent run -> verify branch and approval -> all checks -> commit -> record
    all pass -> passed
-> failed
```

- **Fresh session per attempt.** The code on disk is the memory, and the prompt carries the failed output (the last 200 lines per check). *Alternative:* resume one session. Rejected because context grows and wrong ideas persist.
- **Commit after the checks,** so the commit includes anything the checks changed, and the tree is clean when the attempt ends. Deploy can then insist on the exact commit with a clean tree.
- **Work in the project folder,** not a worktree. A worktree would lack ignored files such as `node_modules` and `.env`. The cost is that the user should not edit the project during a build; the screen says so.
- **Agent errors end the build.** Repeating a login or quota error five times helps nobody. Claude Code already retries temporary API errors itself.
- **Push block.** The agent's environment carries Git settings (`GIT_CONFIG_COUNT` and related variables) that first clear each remote's push URL list and then point it at an invalid address. The clearing step is needed: without it, a remote that already has its own push URL is still pushed to (tested with Git 2.54). This works for both CLIs and changes no file, and fetching still works. Deploy does not set it.

### 8. Spec chat

The first prompt contains `plan.md`, the goals format and the user's message; later turns resume the CLI session. The agent writes `spec.md` and `goals.json` itself, and the app validates them after each turn. Both CLIs get edit rules limited to `.factory/`, as listed in section 5, and real runs showed that an edit elsewhere is denied. `OPENCODE_CONFIG_CONTENT` is not documented by OpenCode, so an update could drop it. The user's own rules, hooks and MCP servers can also allow more. For both reasons the app also compares Git status and file hashes before and after a turn to warn about other changes.

### 9. Deploy

Approve sends the shown `deploy.md` hash and commit. The app re-checks both and the deploy conditions, saves the instructions with the deploy record, and runs from that saved text. This matters because the build agent could have edited `deploy.md`. Each build record keeps a hash of the approved spec and goals it worked towards, so a later approval of something else does not count as built. The deploy uses the same agent timeout setting as builds.

### 10. Frontend

Events only wake a view up. On an event, when it opens, and when its window gets focus or becomes visible, a view reads the records and the active operations again, and asks the log only for the entries it does not have yet. macOS suspends the page while its window is fully covered, so a view that relied on receiving every event would show old state. Repeated reads are at least 200 ms apart. Project states map to kitbash in one file:

| Project state | Station | Status |
|---|---|---|
| No valid spec yet | Spec | `idle` (`running` during a reply) |
| Waiting for spec approval | Spec | `blocked` |
| Approved, not built | Build | `queued` |
| Agent working | Build | `running` |
| Checks running | Test | `running` |
| Build failed, stopped or interrupted | Test | `failed` |
| Passed, waiting for approval | Approval | `blocked` |
| Deploying | Deploy | `running` |
| Deploy failed, stopped or interrupted | Deploy | `failed` |
| Deploy finished | Deploy | `done` |

kitbash-ui has no release tags, so its registry URL is pinned to commit `04043f75a8d235b106cd4edebe9fbbbf9b0dd47c` instead of `main`. A later install then gives the same code. Wails is pinned to v3.2.0 for the CLI, the Go module and `@wailsio/runtime`.

## Risks / Trade-offs

- **The agent can weaken what a check depends on**, for example by deleting a failing test. The app protects goals, not test files. → The prompt forbids it, every attempt is a commit the user can review, and the default `plan.md` asks for checks that are hard to fake.
- **The agent has the user's file access** and could change app data on purpose. → Goals are held in memory and hashes are compared, which catches accidents and simple tampering but not a determined process.
- **The push block covers `git push` to configured remotes only.** An agent could still use a full URL or another tool. → The prompt forbids it; the limitation is documented in the README.
- **A process can still escape Stop.** → Only when it detaches from its parent between two scans and is also a program supplied by macOS, whose environment cannot be read. Accepted.
- **When the app itself is killed, running agents go on.** → Quitting always stops them; after a crash the operation is shown as interrupted, but its processes have to be ended by hand.
- **The Mac can still go to sleep during a build.** Each operation holds macOS's `caffeinate -i -s`, which ends with the app. Tested on battery with the lid open: 12 minutes with the display off and no sleep. Not tested on AC power. It does not cover a closed lid, or an operation that starts while the Mac is already half asleep. Time limits appear to count only the time the Mac is awake. → Accepted; keep the lid open during long builds.
- **Claude Code's automatic mode needs a supported model and plan, and may deny some actions, deploys in particular.** → Denials are shown, and the permission level can be changed in settings.
- **CLI output formats change between versions.** → Parsers ignore unknown lines, keep the raw log, and are tested against recorded output with the CLI version noted.
- **kitbash-ui is tested upstream in Playwright's WebKit, not in a macOS web view.** → Task group 1 shows the factory floor in the real app window before anything depends on it.
- **Parallel builds can hit CLI rate limits.** → This shows up as an agent error that ends the build, and the user can start it again.

## Migration Plan

Nothing to migrate. To remove the app, delete it and its Application Support folder. Projects stay ordinary Git repositories; `factory/*` branches and `.factory/` can be deleted by hand.
