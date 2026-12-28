# agent-runner Specification

## Purpose

Runs the user's installed coding CLI for every step in the same way, with live output, limits, and a stop that leaves nothing running behind.

## Requirements

### Requirement: Supported CLIs
The system SHALL run Claude Code and OpenCode in their non-interactive modes, in the project folder, and SHALL present both through the same kinds of output: text, tool activity, errors and a final result.

#### Scenario: Either CLI
- **WHEN** the same step runs once with Claude Code and once with OpenCode
- **THEN** both show agent text and tool activity live and end with a success or error result

#### Scenario: Unknown output
- **WHEN** the CLI prints a line the system does not recognize
- **THEN** the run continues and the raw line is kept in the run's log

### Requirement: Error detection
The system SHALL treat a run as failed when the CLI cannot start, exits with an error, or reports an error in its final result, even if the exit code is zero.

#### Scenario: Error reported with exit code zero
- **WHEN** the CLI exits with code zero but its final result is marked as an error
- **THEN** the run is recorded as failed with the CLI's message

#### Scenario: Denied actions
- **WHEN** the CLI reports that an action was denied by its permission rules
- **THEN** the denial is visible in the run's output

### Requirement: Timeout
Every agent run SHALL have a time limit. When it is reached, the system SHALL stop the run and record it as timed out.

#### Scenario: Run takes too long
- **WHEN** an agent run reaches its time limit
- **THEN** its processes are stopped and the result says that it timed out

### Requirement: Stop
The user SHALL be able to stop any active agent run or check. Stopping SHALL first ask the processes to end, then force them, and SHALL cover child processes that they started. Processes left over after a run ends normally SHALL also be stopped.

#### Scenario: Stop with child processes
- **WHEN** the user presses Stop while the agent is running a command that started its own child process
- **THEN** within 10 seconds the agent, the command and the child process have all ended

#### Scenario: Process ignores the request
- **WHEN** a process does not end when asked
- **THEN** it is forced to end within the same 10 seconds

#### Scenario: Left-over server
- **WHEN** an agent finishes normally but leaves a development server running that it started
- **THEN** the server is stopped before the next check or step begins

### Requirement: Quit and crash
The system SHALL ask before quitting while operations are active, and SHALL stop them if the user confirms. After an unexpected exit, it SHALL mark operations that were active as interrupted and MUST NOT resume them automatically.

#### Scenario: Quit during a build
- **WHEN** the user quits while a build is active and confirms
- **THEN** the build is stopped and its processes end before the app closes

#### Scenario: Reopen after a crash
- **WHEN** the app reopens after it exited unexpectedly during a build
- **THEN** the build is shown as interrupted and nothing starts until the user acts

### Requirement: Keep the Mac awake
The system SHALL keep the Mac from going to idle sleep while a chat turn, build or deploy is active, and SHALL allow it again when the last one ends, also when the app exits unexpectedly. The display MAY turn off. If the system cannot keep the Mac awake, the operation SHALL still run.

#### Scenario: Unattended build
- **WHEN** a build is active and nobody uses the Mac
- **THEN** the display may turn off, but the Mac does not go to idle sleep before the build ends

#### Scenario: Nothing active
- **WHEN** the last active operation ends
- **THEN** the Mac can go to sleep as its own settings say

#### Scenario: App ends unexpectedly
- **WHEN** the app exits unexpectedly while an operation is active
- **THEN** it no longer keeps the Mac awake

### Requirement: One operation per project
The system SHALL allow at most one active reply in either chat, build or deploy per project, and SHALL allow different projects to be active at the same time.

#### Scenario: Two projects
- **WHEN** the user starts builds in two different projects
- **THEN** both run at the same time, and stopping one does not affect the other

#### Scenario: Same project
- **WHEN** a build is active and the user sends a chat message or starts another build in that project
- **THEN** the system refuses until the active operation ends
