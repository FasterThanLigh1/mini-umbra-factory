## Why

The factory floor has a Test station, but a running build never goes there: it stays at Build for its whole loop, including the checks. Only a build that failed, was stopped or was interrupted moves to Test. The station therefore says "Test" when it means "this build did not pass", and its rework arrow shows a path that no project takes.

## What Changes

- The floor has four stations: Spec, Build, Approval and Deploy. Test is removed.
- A build that failed, was stopped or was interrupted stays at Build and is shown as failed there. Its text changes from "Test · Build failed" to "Build · Build failed" everywhere the place is shown.
- The rework arrow is removed, because it needs two different stations. The text still shows the attempt, for example "Attempt 2 of 5: checking goals".

The build itself, its checks, the project states, the tabs and the items that wait for the user do not change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `control-room`: the "Factory floor" requirement has no Test station and no rework path, and a build that did not pass is at Build.

## Impact

- `frontend/src/lib/project-state.ts` and its tests
- `frontend/src/views/ControlRoom.svelte`
- One expectation in `frontend/src/App.test.ts`
- No change in Go code, stored data, the README or the copied files in `frontend/src/kitbash/`
