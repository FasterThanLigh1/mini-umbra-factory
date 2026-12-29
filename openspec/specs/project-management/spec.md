# project-management Specification

## Purpose

Lets the user bring many project folders into the factory, prepares each one for the three steps, and keeps the step files editable without risking the user's own work.

## Requirements

### Requirement: Create a new project
The system SHALL create a project from a parent folder and a name. It SHALL create the folder, initialize a Git repository with a first commit, and add the project to the list.

#### Scenario: New folder
- **WHEN** the user chooses a parent folder and a name that does not exist there
- **THEN** the folder is created with a Git repository containing one commit
- **AND** the project appears in the list

#### Scenario: Folder already has content
- **WHEN** the chosen folder already exists and is not empty
- **THEN** the system creates nothing and suggests adding it as an existing project

#### Scenario: Git cannot commit
- **WHEN** Git refuses the first commit, for example because no user name is configured
- **THEN** the system shows Git's message and does not list the project as ready to build

### Requirement: Add an existing folder
The system SHALL add an existing folder as a project without changing the user's own files or Git history, unless the user confirms a change.

#### Scenario: Existing repository
- **WHEN** the user adds a folder that is the root of a Git repository with at least one commit
- **THEN** the project is added and no commit is made

#### Scenario: Folder without a usable repository
- **WHEN** the folder has no Git repository, or its repository has no commits
- **THEN** the system explains that it must create a repository or first commit containing the current files
- **AND** it does so only after the user confirms

#### Scenario: Folder inside another repository
- **WHEN** the folder is a subfolder of a Git repository
- **THEN** the system refuses it and names the repository root to add instead

#### Scenario: Same folder twice
- **WHEN** the user adds a folder that is already in the list, including through a symbolic link
- **THEN** the system opens the existing project instead of adding a duplicate

### Requirement: Prepare step files
The system SHALL make sure `.factory/plan.md`, `.factory/build.md` and `.factory/deploy.md` exist, using default content for missing files. It MUST NOT overwrite an existing file. It SHALL keep an untracked `.factory/` out of Git status without changing any file that Git tracks.

#### Scenario: Some files exist
- **WHEN** a project already has its own `.factory/build.md` but no `plan.md` or `deploy.md`
- **THEN** only the two missing files are created

#### Scenario: Clean repository stays clean
- **WHEN** a clean repository without `.factory/` is added as a project
- **THEN** `git status` still reports no changes

### Requirement: Edit step files
The system SHALL let the user view and edit the Markdown step files and `spec.md` and `goals.json` in the app. It MUST NOT silently overwrite a change made outside the app.

#### Scenario: Save an edit
- **WHEN** the user edits `build.md` in the app and saves
- **THEN** the file on disk has the new content, and the next build uses it

#### Scenario: File changed elsewhere
- **WHEN** the file on disk changed after it was opened in the app and the user saves
- **THEN** the system does not write, and lets the user reload the file or overwrite it

### Requirement: List and remove projects
The system SHALL keep the project list across restarts. Removing a project SHALL only take it out of the list and MUST NOT delete or change its folder.

#### Scenario: Restart
- **WHEN** the user quits and reopens the app
- **THEN** the same projects are listed with their last known state

#### Scenario: Remove
- **WHEN** the user removes a project and confirms
- **THEN** it leaves the list, and its folder, branches and `.factory/` files are unchanged

#### Scenario: Remove while active
- **WHEN** the user tries to remove a project that has an active operation
- **THEN** the system refuses and asks the user to stop it first

#### Scenario: Folder missing
- **WHEN** a listed project's folder was moved or deleted
- **THEN** the project is shown as missing, its actions are disabled, and other projects still work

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
