# git-publish Specification

## Purpose

Gets the work of a passed build to the project's remote repository when the user asks for it, either straight to the main branch or as a pull request.

## Requirements

### Requirement: Branch settings
The system SHALL let each project set a main branch and a push branch. The main branch SHALL be `main` by default. The push branch SHALL be empty by default, and nothing can be pushed until it is set. The system SHALL reject names that Git does not accept as a branch name.

#### Scenario: Push branch not set
- **WHEN** a build has passed and the project has no push branch
- **THEN** pushing is not available, and the user is led to the project settings

#### Scenario: Invalid name
- **WHEN** the user saves a branch name that Git does not accept, or an empty main branch
- **THEN** the system rejects it, says why, and keeps the previous values

### Requirement: Push conditions
Pushing SHALL be available only when the project's latest build passed and the repository has a remote named `origin`. It SHALL NOT require a deploy. When it is not available, the reason SHALL be shown.

#### Scenario: Passed, not deployed
- **WHEN** the latest build passed and was never deployed
- **THEN** the user can push it

#### Scenario: Latest build did not pass
- **WHEN** the latest build failed, was stopped, was interrupted or still runs
- **THEN** pushing is not available and the reason is shown

#### Scenario: No remote
- **WHEN** the repository has no remote named `origin`
- **THEN** pushing is not available and the user is told to add one

### Requirement: Explicit push
The system SHALL push only after the user presses the button on a view that shows the commit, the remote, the push branch and, for a pull request, the main branch, the title and the description. It SHALL push exactly the commit that passed, without uncommitted changes or later commits. If the commit or a branch changed after it was shown, nothing SHALL be pushed.

#### Scenario: Later changes in the folder
- **WHEN** the folder has uncommitted changes or a newer commit, and the user pushes
- **THEN** only the commit that passed is pushed, and the folder and its local branches are unchanged

#### Scenario: Settings changed
- **WHEN** the push branch changed after the view was shown and the user presses the button
- **THEN** nothing is pushed, and the new target is shown

### Requirement: Push to the main branch
When the push branch is the main branch, the system SHALL push the commit to that branch and SHALL NOT open a pull request.

#### Scenario: Both are main
- **WHEN** both branches are `main` and the user pushes
- **THEN** `main` on the remote is at the commit that passed, and the result says so

### Requirement: Push for a pull request
When the push branch is not the main branch, the system SHALL push the commit to the push branch, then open a pull request from it into the main branch and show the URL as a link. When one is already open between these branches, the system SHALL show its URL and not open another. The system MUST NOT merge a pull request.

#### Scenario: New pull request
- **WHEN** the push branch is `f/1`, the main branch is `main`, and the user pushes
- **THEN** `f/1` on the remote is at the commit that passed, a pull request from `f/1` into `main` is open, and its URL is shown

#### Scenario: Pull request already open
- **WHEN** a pull request from `f/1` into `main` is open and the user pushes a newer build to `f/1`
- **THEN** that pull request contains the new commit and its URL is shown

#### Scenario: GitHub CLI missing or not logged in
- **WHEN** the push needs a pull request and the GitHub CLI is not installed or not logged in
- **THEN** nothing is pushed, and the user is told what to do in a terminal

#### Scenario: Pull request fails after the push
- **WHEN** the branch was pushed but the pull request cannot be opened
- **THEN** the user sees that the branch is pushed and why the pull request failed, and can try again

### Requirement: No overwriting
The system MUST NOT force a push. When the remote branch has commits that the pushed commit does not contain, the push SHALL fail, the remote SHALL be unchanged, and the user SHALL be told what happened.

#### Scenario: Remote moved on
- **WHEN** the remote `main` has a commit that is not in the build, and the user pushes to `main`
- **THEN** the push is refused, the remote is unchanged, and the user is told to bring in the newer commits and build again, or to use another push branch

### Requirement: Push result
The system SHALL keep the result of a project's last push: the time, commit, branches, URL and any error. A push SHALL have a time limit, SHALL be stoppable, and SHALL never wait for input. The system MUST NOT ask for or store Git or GitHub credentials.

#### Scenario: After a restart
- **WHEN** the user opens the Git tab after restarting the app
- **THEN** the last push and its pull request URL are shown

#### Scenario: Login needed
- **WHEN** Git needs a password that it cannot get by itself
- **THEN** the push fails with Git's message instead of waiting
