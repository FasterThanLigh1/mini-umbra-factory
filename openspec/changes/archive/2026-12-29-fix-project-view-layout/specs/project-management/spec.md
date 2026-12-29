## ADDED Requirements

### Requirement: Project view fits the window
The view of an open project SHALL fit the width available to it at every window size the app allows. Long content SHALL wrap or scroll inside its own area, and MUST NOT widen the view or move an action out of sight sideways. When the tabs do not all fit, only the row of tabs SHALL scroll sideways.

#### Scenario: Build with long output
- **WHEN** the user opens the Build tab of a project whose newest build has log lines and commands wider than the window
- **THEN** Start build, or Stop while a build runs, is fully visible without scrolling sideways or resizing the window

#### Scenario: Smallest window
- **WHEN** the window has the smallest size the app allows and the user opens any tab
- **THEN** the project's header buttons and the actions of that tab are within the width of the window

#### Scenario: Output arrives
- **WHEN** a running build writes a line wider than the window
- **THEN** the width of the view does not change
