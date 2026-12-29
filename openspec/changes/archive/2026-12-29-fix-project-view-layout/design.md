## Context

See proposal.md - Why. The app runs in a macOS WebKit webview, 1280×820 by default and at least 900×600 (`main.go`).

Both problems were reproduced in WebKit with a copy of the frontend and mocked data:

| Case | Before | With the changes below |
| --- | --- | --- |
| Start build, right edge, 1280 px window, one build with a long log line | 3042 px | 1256 px |
| Same, 900 px window | 3042 px | 876 px |
| Start build, right edge, 900 px window, no builds | 906 px | 876 px |
| Open the build, top edge, after scrolling the spec by 600 px | -420 px | 176 px |

- **Width**: `App.svelte` puts `ProjectView` in a grid whose column is sized automatically. A grid item is by default never narrower than its content's minimum width, and an unwrapped log line or command counts in full, even inside a box that scrolls. The whole view grows and the app frame clips it. Without builds, the row of tabs causes a smaller version of this in a 900 px window.
- **Actions**: `SpecView` scrolls the whole of `SpecReview`, including its first row with the state and buttons.

`frontend/src/kitbash/` is copied from upstream and must not be edited by hand.

## Goals / Non-Goals

**Goals:**
- Fix the width once for all tabs, at its cause.
- Keep the Spec step's action row outside the scrolling area.

**Non-Goals:**
- A stacked layout for the Spec step in narrow windows. Its two columns still work at 900 px.
- Pinning the action row of the Build and Deploy tabs when they scroll vertically.

## Decisions

### `min-w-0` on the root of `ProjectView`
This lets the grid item shrink to its column, after which the existing wrapping and `overflow-x-auto` of the children take effect.

Alternatives:
- Wrapping or truncating each log line and command: treats every source separately, and the next long string breaks the view again.
- `overflow-x-auto` on the view: keeps the sideways scrolling that the user complained about.

### The action row sits above the scroller
The section in `SpecView` becomes a flex column that does not scroll. `SpecReview` fills it with the action row (`shrink-0`) and, below that, a `min-h-0 flex-1 overflow-y-auto` box for everything else. `ChatPane` beside it already has this structure.

Alternative: `sticky top-0` on the row. It needs an opaque background and a stacking order so that text does not show through, and the scrollbar runs past the row.

### The scroller and the column of content are separate elements
The content column (`flex flex-col gap-4`) goes inside the scroller. If one element does both, flexbox shrinks the code blocks, because they have `overflow-hidden`: in the reproduction the `spec.md` block got a height of 0 instead of 3052 px, so the spec could not be read.

The scroller keeps the current `p-1`, and the row gets the matching side padding.

## Risks / Trade-offs

- [jsdom has no layout, so the component tests cannot catch a regression here] → Check the measurements in a real window as listed in tasks.md. A browser test setup is not worth a new dependency for two layout fixes.
- [In a 900 px window the last tab, Chat, is partly cut off and the row has no visible scrollbar] → It scrolls with the trackpad and the arrow keys, and the cut-off label shows that there is more.
