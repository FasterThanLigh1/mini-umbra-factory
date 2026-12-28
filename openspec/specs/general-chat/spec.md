# general-chat Specification

## Purpose

Answers the user's questions about a project and the results of its builds, checks and deploys, apart from the conversation about the spec.

## Requirements

### Requirement: General conversation
Every project SHALL have a general chat with its own conversation, separate from the spec chat. It SHALL keep its context between messages and across app restarts, and the user SHALL be able to start over.

#### Scenario: Separate conversations
- **WHEN** the user sends a message in the general chat
- **THEN** the spec chat and its context stay as they are

### Requirement: Knowledge of results
The agent SHALL get the state of the builds, the result of every check of the latest build with the end of its output, and the latest deploy. It SHALL get them again when they changed since the last message.

#### Scenario: Asking about a finished build
- **WHEN** a build ended and the user asks which tests passed and how one failed
- **THEN** the agent can answer from the recorded results without running the checks again

#### Scenario: New build during a conversation
- **WHEN** another build ended since the last message
- **THEN** the next message gives the agent the new results

### Requirement: Questions only
The agent SHALL be told not to change the project, and SHALL NOT have the file tools that write. Commands SHALL follow the permission level of the project. The system SHALL warn the user when a reply changed files.

#### Scenario: File changed
- **WHEN** a command in a reply changes a file that Git does not ignore
- **THEN** the system lists the file and does not revert it itself

### Requirement: Place in the control room
A project whose general chat is replying SHALL stay at its station and be shown as running.

#### Scenario: Question after a build
- **WHEN** a passed build waits for deploy approval and the user asks a question
- **THEN** the project stays at Approval, is shown as answering, and the approval still counts as waiting
