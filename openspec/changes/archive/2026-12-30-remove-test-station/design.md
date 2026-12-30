## Context

See proposal.md for the motivation. `project-state.ts` is the only place that maps a project state to a station, so the change is small. The floor is drawn by `FactoryFloor`, which is copied from upstream and must not be edited. Two of its rules matter here: `rework` runs from a station to an earlier one, and without a `layout` it draws a U for more than four stations and a straight line for four or fewer.

## Goals / Non-Goals

**Goals:**
- Every station on the floor is a step that a project really passes through.

**Non-Goals:**
- Changing the states that the Go code reports, or how a build runs.
- Starting a build automatically after the spec is approved.
- Changing the README diagram. It describes what happens in a build, where testing is a real step, not the stations.

## Decisions

**Map `BuildFailed` to Build and delete the Test station.** The Build tab is already where the user acts on a failed build, so station and tab now agree. Alternative: move a build to Test while its checks run. That was the behaviour in 1.0.0, and it made a new build look as if it had skipped Build, because the checks also run before the first attempt.

**Remove `rework` from `Floor` and from the control room.** With one station for the loop there is nothing to draw it between. Alternative: draw it from Approval to Build. That would be wrong, since a failed check never reaches Approval.

**Draw the floor as a straight line, which is the default for four stations.** The labels then read in order from Spec to Deploy. Alternative: set `layout="u"` to keep the old shape. It is drawn a bit larger, but with four stations the label of Approval sits above the label of Spec. Both were compared in WebKit, and the user chose the line.

## Risks / Trade-offs

- [Testing is no longer visible as its own step] → The text of a running build still says "checking goals".
- [Build can hold waiting, running and failed projects together, and its lamp shows only the strongest status, with running before failed] → Each item keeps its own status, and a failed or interrupted build is still listed under "Waiting for you".
- [The line is drawn smaller than the U] → Check that labels are readable at both window sizes before finishing.
