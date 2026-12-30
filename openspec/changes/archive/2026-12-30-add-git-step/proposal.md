## Why

After a build passes, the finished work sits on a local `factory/<date>-<time>` branch. To get it to GitHub the user has to leave the app and merge, push and open a pull request by hand. The factory should finish that step too, when the user asks for it.

## What Changes

- Each project gets two settings: the **main branch** (default `main`) and the **push branch** (empty until the user sets it).
- A new **Git** tab shows the commit that passed, where it will go, and one button:
  - Push branch is the main branch, for example both `main`: the app pushes the commit straight to `main`.
  - Push branch is another one, for example `f/1`: the app pushes the commit to `f/1`, opens a pull request from `f/1` into the main branch, and shows its URL. If that pull request is already open, the push updates it and the same URL is shown.
- The app never merges the pull request. The user does that on GitHub.
- The tab is usable as soon as a build has passed. A deploy is not needed first.
- Nothing is pushed without a press of the button, and never with force.
- The block on pushes from the agent during a build stays as it is.

## Capabilities

### New Capabilities

- `git-publish`: the branch settings of a project, and pushing a passed build to the main branch or to a pull request.

### Modified Capabilities

- `build-loop`: "No push or merge" is about builds only, since the app can now push when the user asks.
- `control-room`: a project that is being pushed is shown as running at the station where it is.

## Impact

- New Go package `internal/publish`; changes in `internal/git`, `internal/settings`, `internal/factory`, `internal/overview`, `internal/desktop` and `main.go`
- New `frontend/src/views/GitView.svelte`; changes in the project settings dialog, the project view, `project-state.ts` and `api.ts`
- Pull requests need the GitHub CLI (`gh`), installed and logged in. Pushing straight to the main branch needs only Git.
- README: workflow, "Keep the result", settings and known limits
