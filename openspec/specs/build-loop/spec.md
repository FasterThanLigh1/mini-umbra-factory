# build-loop Specification

## Purpose

Turns an approved spec into working code without supervision, by repeating agent attempts until checks run by the app itself prove every goal, within fixed limits and on a separate branch.

## Requirements

### Requirement: Start conditions
A build SHALL start only when the spec and goals are approved and unchanged, the selected CLI works, and the project's repository has at least one commit and no uncommitted changes, including untracked files that are not ignored.

#### Scenario: Uncommitted changes
- **WHEN** the user starts a build in a project with uncommitted changes
- **THEN** no branch is created, no agent runs, and the changed files are listed

#### Scenario: Not approved
- **WHEN** the current spec or goals are not approved
- **THEN** the build cannot be started

### Requirement: Separate branch
Each build SHALL create and use a new branch named `factory/<timestamp>`, starting from the commit that is checked out. The user SHALL see that starting point before starting. The branch SHALL stay checked out when the build ends.

#### Scenario: Build starts
- **WHEN** a build starts while `main` is checked out
- **THEN** a new `factory/` branch is created from it and `main` does not change during the build

#### Scenario: Agent switches branch
- **WHEN** the checked-out branch is no longer the build's branch after an agent run
- **THEN** the build fails with that reason and the system commits nothing

### Requirement: No push or merge
A build MUST NOT push or merge. During a build the system SHALL tell the agent not to push, merge or switch branches, and SHALL block ordinary Git pushes to the repository's configured remotes from the agent's processes.

#### Scenario: Build passes
- **WHEN** a build ends with all goals passing
- **THEN** nothing has been pushed or merged, and the user is shown the branch name and can go to the Git step

#### Scenario: Agent tries to push
- **WHEN** the agent runs `git push` to a configured remote during a build
- **THEN** the push fails and the remote is unchanged

### Requirement: Checks run by the app
The system SHALL decide whether a goal passes only by running its check command itself, in the project folder. Exit code zero within the time limit is a pass; anything else is a fail. The agent's own claims MUST NOT affect the result. The default time limit SHALL be 5 minutes per check.

#### Scenario: Agent claims success
- **WHEN** the agent reports that everything is done but a check exits with a non-zero code
- **THEN** that goal is failed and the build does not pass

#### Scenario: Earlier goal breaks
- **WHEN** a goal passed after the previous attempt but its check fails now
- **THEN** the goal is failed, because every goal is checked after every attempt

#### Scenario: Check hangs
- **WHEN** a check reaches its time limit
- **THEN** its processes are stopped and the goal is failed as timed out

### Requirement: Attempt loop
The system SHALL run all checks once before the first attempt. While any goal fails and attempts remain, it SHALL run an attempt: one agent run, then all checks, then a commit. Each attempt SHALL receive the build instructions, the approved spec and goals, and the output of the checks that failed.

#### Scenario: Passes on a later attempt
- **WHEN** one goal fails after attempt 1 and all goals pass after attempt 2
- **THEN** the build ends as passed after 2 attempts, and attempt 2 was given the failed check's output

#### Scenario: Limit reached
- **WHEN** a goal still fails after the maximum number of attempts
- **THEN** the build ends as failed and lists the goals that failed with their last output

#### Scenario: Already passing
- **WHEN** every check passes before the first attempt
- **THEN** the build ends as passed without running the agent, and says so

#### Scenario: Agent times out
- **WHEN** the agent run in an attempt times out
- **THEN** the attempt counts, the checks still run, and the loop continues if attempts remain

#### Scenario: Agent error
- **WHEN** the agent run fails for a reason other than a timeout, such as a login or service error
- **THEN** the build ends as failed with the CLI's message instead of using up the remaining attempts

### Requirement: Protected goals
A build SHALL use the approved goals as they were when it started. Changes made in the project during the build MUST NOT change which checks run. The system SHALL detect changes to the stored approved copy.

#### Scenario: Agent edits project goals
- **WHEN** the agent changes `.factory/goals.json` during a build
- **THEN** the same approved checks still run

#### Scenario: Approved copy changed
- **WHEN** the stored approved copy no longer matches what the user approved
- **THEN** the build ends as failed with that reason and the user must approve again

### Requirement: Commit per attempt
The system SHALL commit all changes that are not ignored at the end of each attempt, including failed, timed-out and stopped attempts, with a message naming the attempt and its result.

#### Scenario: Failed attempt
- **WHEN** attempt 1 changes files and a goal still fails
- **THEN** the branch has a commit for attempt 1 stating how many goals passed

#### Scenario: No changes
- **WHEN** an attempt changed nothing
- **THEN** no empty commit is made and the attempt is recorded as having no changes

### Requirement: Stop a build
The user SHALL be able to stop a build at any point. The system SHALL stop the running agent or check, commit the unfinished work, start no further attempt, and record the build as stopped.

#### Scenario: Stop during an agent run
- **WHEN** the user presses Stop during attempt 2
- **THEN** all its processes end, the unfinished work is committed on the build's branch, and no attempt 3 starts

### Requirement: Build history
The system SHALL show live progress of the current attempt and each goal's state, and SHALL keep the log, check output, commit and result of past builds across restarts.

#### Scenario: Review a past build
- **WHEN** the user opens a finished build after restarting the app
- **THEN** its attempts, goal results, check output and commits are shown
