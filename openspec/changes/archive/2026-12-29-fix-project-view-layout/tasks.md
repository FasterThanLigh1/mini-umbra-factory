## 1. Width of the project view

- [x] 1.1 Add `min-w-0` to the root element of `frontend/src/views/ProjectView.svelte`

## 2. Action row of the Spec step

- [x] 2.1 In `frontend/src/views/SpecView.svelte`, make the "Spec and goals" section a flex column with `min-h-0 min-w-0` that does not scroll and has no padding
- [x] 2.2 In `frontend/src/views/SpecReview.svelte`, make the root fill the section, keep the row with the state and buttons as a `shrink-0` first child, and put the rest in a `min-h-0 flex-1 overflow-y-auto` box with the content column as a separate element inside it

## 3. Verification

- [x] 3.1 Run `npm --prefix frontend run check` and `npm --prefix frontend test`
- [x] 3.2 In WebKit or the running app, at 1280×820 and 900×600, open the Build tab of a project whose build has a log line wider than the window: Start build is fully visible and only the row of tabs scrolls sideways
- [x] 3.3 At both sizes, open every other tab and check that the header buttons and the tab's actions are within the window
- [x] 3.4 At both sizes, scroll a long spec to its end in the Spec step: the last line is readable, and Open the build (approved) or Approve (waiting) stays in place
