## Why

Once a project has a build, long log lines and commands stretch the project view far beyond the window, so the user has to drag sideways to find Start build. In the Spec step, Open the build and Approve scroll away with the text, so the user has to scroll back up to act.

## What Changes

- The project view always fits the width of the window. Long content wraps or scrolls inside its own box and no longer pushes buttons off screen. This applies to every tab.
- When the row of tabs is wider than the window allows, only that row scrolls sideways.
- In the Spec step, the approval state and its buttons (Approve, Restore, Open the build) stay in place while the spec and goals scroll below them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `project-management`: adds a requirement that the view of an open project fits the window.
- `spec-chat`: adds a requirement that the approval state and actions stay visible while the user reads.

## Impact

- `frontend/src/views/ProjectView.svelte`, `SpecView.svelte` and `SpecReview.svelte`: layout only.
- No change to the Go code, bindings, dependencies or the copied `frontend/src/kitbash/` components.
