## 1. Settings and Git

- [x] 1.1 Add `mainBranch` (default `main`) and `pushBranch` to `settings.Project`, with validation and tests, including a settings file from before this change
- [x] 1.2 Add to `internal/git`: the URL of `origin`, the branch name check, and a push of a commit to a branch without force or prompts. Test against a local bare repository, including a refused push after the remote moved on

## 2. Publish

- [x] 2.1 Create `internal/publish` with the preview: conditions, target, title and description
- [x] 2.2 Add the `gh` calls: installed and logged in, find an open pull request, create one. Test with a fake `gh` script
- [x] 2.3 Add `Begin`, `Run` and the stored last result, with tests for both modes, changed settings, a failed pull request after the push, stop, and that the folder and local branches stay unchanged
- [x] 2.4 Add `factory.Publish` and `pushing` in the overview, with tests
- [x] 2.5 Add the service methods, connect them in `main.go`, and generate the bindings

## 3. Frontend

- [x] 3.1 Add both branches to `ProjectSettingsDialog.svelte`, and make sure saving keeps them
- [x] 3.2 Add `GitView.svelte`: reason when unavailable, target, title and description, "Push to main" or "Push and open pull request", Stop, and the last result with the link. Add tests
- [x] 3.3 Add the Git tab to `ProjectView.svelte`, reload it after the settings are saved, and add "Pushing" to `project-state.ts` with tests
- [x] 3.4 Lead from a passed build to the Git tab

## 4. Documentation and verification

- [x] 4.1 Update the README: workflow, "Keep the result", settings, `gh`, and known limits
- [x] 4.2 Run `wails3 task check` and `openspec validate add-git-step --strict`
- [x] 4.3 Check the Git tab in WebKit at 1280×820 and 900×600
- [ ] 4.4 With the user's agreement, try both modes from the app on a throwaway GitHub repository
