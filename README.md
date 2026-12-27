# Umbra Factory

A personal macOS app that turns an approved spec into working code. It runs your installed Claude Code or OpenCode CLI in a loop until checks that the app runs itself all pass.

It is made for small and medium hobby projects of one person. The specs are in `openspec/specs/`, the design is in `openspec/changes/archive/2026-12-27-add-factory-mvp/`.

## Install

You need macOS 13 or newer, Git, and [Claude Code](https://code.claude.com/docs) or [OpenCode](https://opencode.ai) installed and logged in.

1. Download the `.dmg` from the [latest release](https://github.com/FasterThanLigh1/mini-umbra-factory/releases/latest). It runs on Apple silicon and Intel.
2. Open it and drag the app to Applications.
3. The app is not notarized by Apple, so macOS blocks the first start. Try to open it once, then go to System Settings > Privacy & Security and press **Open Anyway**.

## How it works

Every project is a Git repository with a `.factory/` folder, which Git ignores locally. It goes through three steps, each driven by a Markdown file that you can edit in the app:

1. **Spec** (`plan.md`): you chat with the agent. It writes `spec.md` and `goals.json`, and you approve both. Every goal has a check command. The app only checks the format, so read each command before you approve: a wrong check gives a wrong result.
2. **Build and test** (`build.md`): on a new `factory/<date>-<time>` branch, the agent works and the app runs every check itself, until all goals pass or the attempts run out (5 by default, 30 minutes per agent run). Each attempt that changes files is committed. Nothing is pushed or merged.
3. **Deploy** (`deploy.md`): runs once, only after you press Approve, on the commit that passed. The app does not verify the result. The default `deploy.md` publishes nothing.

The control room shows where every project is and what waits for you. Several projects can run at the same time, with one operation per project.

A new build starts from the branch that is checked out, which after a build is the last factory branch. To keep the result, merge that branch yourself.

## Settings

- The app finds `claude` and `opencode` through your login shell and stores their full paths. Both CLIs use their own login; the app never asks for a key. Log in from a terminal first.
- **Model**: leave it empty to use the default of the CLI. Set one for OpenCode if its default model is not installed.
- **Permissions**: *Automatic* is the default. *Allowlist* lets the agent edit files and use the tools that you list. *Bypass* (Claude Code only) lets it run any command on your Mac.
- The CLI, the attempts and the time limit can be set per project.

Your own Claude Code hooks, plugins and MCP servers also run inside factory agents.

## Where data is stored

`~/Library/Application Support/umbra-factory/` holds the settings, the project list, the approved specs and goals, the chats, and the records of builds and deploys. Removing a project from the list leaves its folder and its history alone.

## Build from source

- macOS with the Xcode command line tools
- Go 1.26 or newer, Node.js and npm
- The Wails CLI, in the same version as in `go.mod`:

  ```sh
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
  wails3 doctor
  ```

## Commands

| Command | What it does |
|---|---|
| `wails3 dev` | Runs the app and reloads it when files change |
| `wails3 task check` | Runs `go vet`, the Go tests with the race detector, `svelte-check` and the frontend tests |
| `wails3 package` | Builds `bin/umbra-factory.app` for this Mac |
| `wails3 task darwin:package:dmg` | Builds `bin/umbra-factory.dmg` for Apple silicon and Intel |

Run `wails3 task check` before `go build` or `go test` in a fresh clone: `main.go` embeds the built frontend.

## UI components

`frontend/src/kitbash/` is copied from [kitbash-ui](https://github.com/plattegruber/kitbash-ui) (MIT) at the commit pinned in `frontend/components.json`. Do not edit it by hand. To update it, change the commit and run this in `frontend/`:

```sh
npx shadcn@4.24.1 add @kitbash/svelte --overwrite
```

## Known limits

- The agent runs with your user account and can reach your files. The app compares goals with a copy in memory, which catches accidents and simple tampering, not a determined process.
- The agent can weaken what a check depends on, for example a test file. Review the commits before you merge.
- During a build, `git push` to the configured remotes is blocked, but a push to a full URL or with another tool is not. A deploy may push.
- In the spec chat, OpenCode is kept to `.factory/` through an undocumented setting of its CLI (tested with 2.6.7). For both CLIs, the app warns when a reply changed other files.
- Do not edit a project while it builds: your changes would end up in the commit of the attempt.
- These commits skip your Git hooks and commit signing.
- Stop ends the processes that the agent started. A program supplied by macOS that detaches itself at the right moment can escape.
- When the app crashes or is killed, its agents go on and have to be ended by hand. The operation is shown as interrupted, and unfinished changes stay uncommitted on the factory branch: commit or discard them before the next build.
- The app keeps the Mac awake while something runs, but not with the lid closed. Time limits seem to count only the time that the Mac is awake.
- Stopping a deploy can leave it half done.
- Many parallel builds can hit the rate limits of your account. The build then ends with that error and can be started again.
