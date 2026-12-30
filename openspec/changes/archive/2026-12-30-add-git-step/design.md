## Context

`internal/git` wraps the git command. Every long action is an operation in `internal/factory`, at most one per project. Deploy already has the pattern needed here: a preview, a start that takes what was on screen, and a stored record. See proposal.md for the motivation.

## Goals / Non-Goals

**Goals:** push one known commit safely, with no change to the user's folder or local branches.

**Non-Goals:** merging pull requests, updating the local main branch, a commit, history or conflict view, hosts other than GitHub for pull requests, a remote other than `origin`, a new station or attention item for work that is not pushed yet.

## Decisions

**Push the commit by its hash.** `git push origin <commit>:refs/heads/<branch>` needs no checkout and no local merge, so conflicts cannot leave the folder half merged. Git refuses anything that is not a fast-forward, which gives "no overwriting" for free. Merging locally and then pushing was rejected: it changes the checked-out branch and yields a commit that no check has run on.

**Use `gh` for pull requests.** It uses the user's own login, so the app handles no token. Calling the GitHub API directly would need one. `gh` is found on the PATH, which the app takes from the login shell. Installation and `gh auth status` for the remote's host are checked before the push, so the common failure leaves nothing half done. Commands: `gh pr list --head --base --state open --json url`, then `gh pr create --head --base --title --body`, both with `--repo` from the URL of `origin`, so that `gh` does not ask which repository is meant.

**Title and description.** The title is the first heading of the approved spec if it is still the contract of the build, else the project name. The description lists the titles of the goals that passed. Both are shown before the push, since they become visible to others. The spec itself is not included.

**A new package `internal/publish`** with `Preview`, `Begin`, `Run` and `Last`, started as `factory.Publish`. `Begin` takes the whole preview that was on screen and refuses when a new one differs in anything, so the title and description are covered too. The last result is one file, `projects/<id>/publish.json`, written after the push and again after the pull request. It has no running state, so an app that ends midway needs no recovery: pushing again is harmless.

**Settings live in `settings.Project`** as `mainBranch` and `pushBranch`. Files without them load with `main` and empty. Names are checked with `git check-ref-format --branch`, and names that start with `-` are refused. The Git tab links to the project settings dialog.

**No waiting for input.** Git runs with `GIT_TERMINAL_PROMPT=0`, `gh` with `GH_PROMPT_DISABLED=1`, both without stdin, through `internal/proc` with a limit of 5 minutes. The user's pre-push hook runs, as for a push by hand.

**Overview.** `Status` gets `pushing`, next to `answering`, and `publish` counts like `question` when deciding whether a build or deploy record really runs. The state stays what it was.

## Risks / Trade-offs

- [A pull request merged by squash makes the next build, which starts from the old factory branch, conflict with main] → The README says to check out and pull the main branch before the next build.
- [A deploy that commits, for example a version bump, is not in what is pushed] → The tab shows the exact commit. Only that one passed the checks.
- [An SSH host alias in the URL of `origin` hides the GitHub host from `gh`] → The error is shown and nothing is pushed.
- [A protected main branch refuses the push] → Git's message is shown. Another push branch solves it.
