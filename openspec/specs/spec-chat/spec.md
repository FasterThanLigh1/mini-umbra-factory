# spec-chat Specification

## Purpose

Lets the user turn an idea into a short spec and a set of checkable goals by chatting with the agent, and records exactly what the user approved.

## Requirements

### Requirement: Spec conversation
The system SHALL provide a chat with the agent in the Spec step, guided by `.factory/plan.md`. The conversation SHALL keep its context between messages and across app restarts.

#### Scenario: Follow-up message
- **WHEN** the user sends a second message that refers to the first
- **THEN** the agent answers with knowledge of the earlier messages

#### Scenario: Restart
- **WHEN** the user reopens the app and the project
- **THEN** the earlier messages are shown and the conversation can continue

#### Scenario: Start over
- **WHEN** the user starts a new conversation
- **THEN** the agent no longer has the earlier messages as context, and the existing spec files are kept

#### Scenario: CLI changed
- **WHEN** the user switches the project to the other CLI and sends a message
- **THEN** a new conversation starts and the user is told that the earlier context does not carry over

### Requirement: Spec outputs
The conversation SHALL produce `.factory/spec.md`, covering the idea, technology, technique and output, and `.factory/goals.json`, listing the goals. The user SHALL see both beside the chat, updated after each agent reply.

#### Scenario: Files produced
- **WHEN** the agent writes the spec and goals during a reply
- **THEN** both are shown when the reply ends, including the exact check command of every goal

### Requirement: Goal validation
The system SHALL validate `goals.json`. It MUST contain at least one goal, and every goal MUST have a unique id, a title and a non-empty check command. A goal MAY set its own check time limit.

#### Scenario: Goal without a check
- **WHEN** a goal has no check command
- **THEN** the system names that goal and the problem, and approval is not possible

#### Scenario: Ask the agent to fix it
- **WHEN** validation fails and the user chooses to have the agent fix it
- **THEN** the validation errors are sent to the agent as the next message

### Requirement: Writes limited to step files
During the Spec step the agent is meant to write only inside `.factory/`. The agent SHALL be told so, and the system SHALL restrict its file tools where the CLI can combine that with the permission level. The system SHALL warn the user when a reply changed any other file.

#### Scenario: Command in the chat
- **WHEN** the agent runs a command in the Spec step, such as the project's tests
- **THEN** the permission level of the project decides whether it is allowed, as in a build

#### Scenario: Other file changed
- **WHEN** an agent reply changes a file outside `.factory/`
- **THEN** the system lists the changed files and does not revert them itself

### Requirement: Approval
Building SHALL require the user to approve `spec.md` and `goals.json` together. On approval the system SHALL store copies outside the project folder. Only an explicit user action in the app SHALL count as approval.

#### Scenario: Approve
- **WHEN** both files are valid and the user presses Approve
- **THEN** exactly the content that was shown is stored outside the project, and Build becomes available

#### Scenario: Files changed while reviewing
- **WHEN** either file changed on disk after it was shown and the user presses Approve
- **THEN** nothing is approved and the new content is shown for review

#### Scenario: Files changed after approval
- **WHEN** `spec.md` or `goals.json` differs from the approved copy
- **THEN** the system shows the difference, and Build is not available until the user approves the new version or restores the approved one

### Requirement: Approval actions stay visible
In the Spec step, the approval state and the actions that belong to it SHALL stay visible in the same place while the user scrolls through the spec and goals. All of the spec and goals SHALL remain reachable by scrolling.

#### Scenario: Open the build after reading
- **WHEN** the spec is approved and the user scrolls down through a long spec
- **THEN** Open the build stays visible and can be pressed without scrolling back

#### Scenario: Approve after reading
- **WHEN** the spec waits for approval and the user scrolls to its last line
- **THEN** that line is shown in full and Approve is still visible
