# deploy Specification

## Purpose

Ships a build that passed all of its goals, only after the user has seen what will run and explicitly approved it.

## Requirements

### Requirement: Deploy conditions
Deploy SHALL be available only when the project's latest build passed, the commit that passed is checked out, there are no uncommitted changes, and the approved spec and goals have not changed since that build.

#### Scenario: Latest build failed
- **WHEN** the latest build did not pass
- **THEN** Approve is not available and the reason is shown

#### Scenario: Code changed after passing
- **WHEN** a different commit is checked out or there are uncommitted changes
- **THEN** Approve is not available, and the commit that passed is named

### Requirement: Explicit approval
A deploy SHALL run only after the user presses Approve on a view showing the exact deploy instructions, project, branch and commit. Each approval SHALL allow one deploy run.

#### Scenario: Approve
- **WHEN** the user presses Approve
- **THEN** one deploy run starts with exactly the instructions that were shown

#### Scenario: Instructions changed
- **WHEN** `deploy.md` changed after it was shown and the user presses Approve
- **THEN** nothing runs, and the new content is shown for approval

#### Scenario: Deploy again
- **WHEN** a deploy has finished and the user wants to run it again
- **THEN** a new approval is required

### Requirement: Deploy run
The system SHALL run the agent once with the approved deploy instructions, without a retry loop, with live output, a time limit and Stop. The system itself MUST NOT push, merge or commit during a deploy; the deploy instructions MAY tell the agent to push.

#### Scenario: Deploy fails
- **WHEN** the agent run ends with an error or times out
- **THEN** the deploy is shown as failed with the output, and is not retried

#### Scenario: Stop
- **WHEN** the user presses Stop during a deploy
- **THEN** its processes end, and the user is warned that the deploy may be partly complete

### Requirement: Honest result
The system SHALL present a finished deploy as reported by the agent, and SHALL NOT claim to have verified it. It SHALL keep a record of each deploy with its approval time, commit, instructions, output and result.

#### Scenario: Agent reports success
- **WHEN** the agent run ends without an error
- **THEN** the deploy is shown as finished, with the agent's final message and a note that the app did not verify it
