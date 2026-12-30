## 1. Stations

- [x] 1.1 In `frontend/src/lib/project-state.ts`, remove `Test` from `Station` and `STATIONS`, and map `State.BuildFailed` to `Build`
- [x] 1.2 Remove `rework` from `Floor` and `floorOf`, and drop the `FactoryFloorProps` import if nothing else uses it
- [x] 1.3 In `frontend/src/views/ControlRoom.svelte`, remove the `rework` prop, so that the floor is drawn as a straight line

## 2. Tests

- [x] 2.1 In `frontend/src/lib/project-state.test.ts`, expect failed, stopped and interrupted builds at Build, update the place text and the index of Approval, and remove the rework tests
- [x] 2.2 In the test that tells projects apart from stations, name the project after a station that still exists
- [x] 2.3 In `frontend/src/App.test.ts`, expect the failed project at Build

## 3. Verification

- [x] 3.1 Run `npm --prefix frontend run check` and `npm --prefix frontend test`
- [x] 3.2 In WebKit or the running app, at 1280×820 and 900×600, open the control room with projects that are queued, running and failed at Build: there are four stations, no rework arrow, and every item and label is readable
- [x] 3.3 Select Build on the floor: the failed project is in the list below it and opens at its Build tab
