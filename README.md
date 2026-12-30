# Umbra Factory

A personal macOS app that turns an approved spec into working code. It runs your installed Claude Code or OpenCode CLI in a loop until checks that the app runs itself all pass.

**[Download the latest version](https://github.com/FasterThanLigh1/mini-umbra-factory/releases/latest)** · [All releases](https://github.com/FasterThanLigh1/mini-umbra-factory/releases)

It is made for small and medium hobby projects of one person. The specs are in `openspec/specs/`, the design is in `openspec/changes/archive/2026-12-27-add-factory-mvp/`.

## Install

You need macOS 13 or newer, Git, and [Claude Code](https://code.claude.com/docs) or [OpenCode](https://opencode.ai) installed and logged in. To open pull requests from the app, you also need the [GitHub CLI](https://cli.github.com), logged in with `gh auth login`.

1. Download the `.dmg` from the [release page](https://github.com/FasterThanLigh1/mini-umbra-factory/releases/latest). It runs on Apple silicon and Intel.
2. Open it and drag the app to Applications.
3. The app is not notarized by Apple, so macOS blocks the first start. Try to open it once, then go to System Settings > Privacy & Security and press **Open Anyway**.

## Workflow

```mermaid
flowchart TD
    idea["Your idea"] --> spec["Spec: chat with the agent"]
    spec --> ok1{"You approve?"}
    ok1 -- "not yet" --> spec
    ok1 -- "yes" --> build["Build: the agent works"]
    build --> test["Test: the app runs every check"]
    test -- "a goal fails" --> build
    test -- "all goals pass" --> ok2{"You approve?"}
    ok2 -- "yes" --> deploy["Deploy: runs once"]
    test -- "all goals pass" --> ok3{"You push?"}
    ok3 -- "yes" --> git["Git: main branch or pull request"]
```

You decide at three points: what gets built, what gets deployed, and what gets pushed. The agent does the work in between.

### 1. Add a project

Press **New…** to create a folder, or **Add folder…** for one that you already have. Every project is a Git repository. The app adds a `.factory/` folder to it, which Git ignores locally, with one Markdown file of instructions per step: `plan.md`, `build.md` and `deploy.md`. You can edit them in the app, each in the tab of its step, or keep the defaults for the first two.

### 2. Spec

Describe your idea in the **Spec** tab. The agent asks questions, then writes `spec.md` (idea, technology, technique, output) and `goals.json`. Every goal has a check command that exits with 0 when the goal is met:

```json
{
  "version": 1,
  "goals": [
    { "id": "tests", "title": "All tests pass", "check": "npm test", "timeoutSeconds": 300 }
  ]
}
```

Read the spec and every check command, then press **Approve**. The app only checks the format, so a wrong check gives a wrong result.

### 3. Build and test

Commit or ignore any open changes, then press **Start build** in the **Build** tab. The app creates a `factory/<date>-<time>` branch and repeats this:

1. The agent works on the project.
2. The app runs every check itself. It never relies on the agent saying that it is done.
3. The app commits the changes. If a goal still fails, the agent gets the output and tries again.

The build ends when all goals pass or the attempts run out (5 by default, 30 minutes per agent run). You can press **Stop** at any time. A build pushes and merges nothing.

### 4. Deploy

Write your deploy steps in `deploy.md` first: the default publishes nothing. The **Deploy** tab then shows the exact instructions, branch and commit. Press **Approve and deploy** to run them once, on the commit that passed. The app does not verify the result, so check it yourself.

### 5. Push the result

Set the branches in **Project settings…** first. The **Git** tab then shows the commit that passed, the remote and the target, and pushes when you press the button. You do not have to deploy before.

| Main branch | Push branch | What happens |
|---|---|---|
| `main` | `main` | The commit is pushed straight to `main` |
| `main` | `f/1` | The commit is pushed to `f/1`, and a pull request into `main` is opened. The tab shows its link |

The app never forces a push and never merges a pull request: you do that on GitHub. If the remote branch has commits that the build does not contain, the push is refused. Bring them into your project and build again, or use another push branch.

A push changes nothing in your folder, and a new build starts from the branch that is checked out, which after a build is the last factory branch. After you merged a pull request, check out and pull the main branch before the next build. Without a remote, merge the factory branch yourself.

### 6. Ask questions

The **Chat** tab answers questions about the project at any point between runs: which tests pass, how one failed, what an attempt changed. The agent gets the results of the builds, the output of the checks and the last deploy. It can run commands, such as the tests, but is told not to change anything. Changes belong in a build, or in the spec.

### Control room

The control room shows where every project is, what is running and what waits for you. Several projects can run at the same time, with one operation per project.

## Settings

- The app finds `claude` and `opencode` through your login shell and stores their full paths. Both CLIs use their own login; the app never asks for a key. Log in from a terminal first.
- **Model**: leave it empty to use the default of the CLI. Set one for OpenCode if its default model is not installed.
- **Permissions**: *Automatic* is the default. *Allowlist* lets the agent edit files and use the tools that you list. *Bypass* (Claude Code only) lets it run any command on your Mac.
- The CLI, the attempts, the time limit, the main branch and the push branch can be set per project.
- Pushes use the login that Git and the GitHub CLI already have. The app never asks for one.

Your own Claude Code hooks, plugins and MCP servers also run inside factory agents.

## Where data is stored

`~/Library/Application Support/umbra-factory/` holds the settings, the project list, the approved specs and goals, the chats, the records of builds and deploys, and the result of the last push. Removing a project from the list leaves its folder and its history alone.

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

## Release a new version

Releases are made by hand and published on the [release page](https://github.com/FasterThanLigh1/mini-umbra-factory/releases).

1. Change the version in `build/config.yml` (`version` and `comments`), and run `npm version <version> --no-git-tag-version` in `frontend/`.
2. Update the app's metadata, run every check and build the `.dmg`:

   ```sh
   wails3 task common:update:build-assets
   wails3 task check
   wails3 task darwin:package:dmg
   ```

3. Open the `.dmg` and try the app.
4. Commit and push, then tag and publish. For version 1.1.0:

   ```sh
   git tag -a v1.1.0 -m "Umbra Factory 1.1.0"
   git push origin v1.1.0
   cp bin/umbra-factory.dmg bin/umbra-factory-1.1.0.dmg
   gh release create v1.1.0 bin/umbra-factory-1.1.0.dmg --verify-tag --title "Umbra Factory 1.1.0" --generate-notes
   ```

## UI components

`frontend/src/kitbash/` is copied from [kitbash-ui](https://github.com/plattegruber/kitbash-ui) (MIT) at the commit pinned in `frontend/components.json`. Do not edit it by hand. To update it, change the commit and run this in `frontend/`:

```sh
npx shadcn@4.24.1 add @kitbash/svelte --overwrite
```

## Known limits

- The agent runs with your user account and can reach your files. The app compares goals with a copy in memory, which catches accidents and simple tampering, not a determined process.
- The agent can weaken what a check depends on, for example a test file. Review the commits before you merge.
- During a build, `git push` to the configured remotes is blocked, but a push to a full URL or with another tool is not. A deploy may push.
- Both chats run commands with the permission level of the project, and a command can write anywhere. In the spec chat, Claude Code is only told to stay in `.factory/`; the file tools of OpenCode are kept there through an undocumented setting of its CLI. In the general chat, neither CLI has its file tools. The app warns when a reply changed files that it should not, but Git does not show it ignored files.
- The Git tab pushes to the remote named `origin` only, and opens pull requests on GitHub only.
- Only the commit that passed is pushed. Commits that a deploy made after it are not included.
- Do not edit a project while it builds: your changes would end up in the commit of the attempt.
- These commits skip your Git hooks and commit signing.
- Stop ends the processes that the agent started. A program supplied by macOS that detaches itself at the right moment can escape.
- When the app crashes or is killed, its agents go on and have to be ended by hand. The operation is shown as interrupted, and unfinished changes stay uncommitted on the factory branch: commit or discard them before the next build.
- The app keeps the Mac awake while something runs, but not with the lid closed. Time limits seem to count only the time that the Mac is awake.
- Stopping a deploy can leave it half done.
- Many parallel builds can hit the rate limits of your account. The build then ends with that error and can be started again.

## License

[MIT](LICENSE). The copied kitbash-ui components and the app icon are also under MIT, see [their notice](build/LICENSE-kitbash.txt).
