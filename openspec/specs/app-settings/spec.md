# app-settings Specification

## Purpose

Stores where the agent CLIs are and how they may run, so that the app works the same when it is opened from Finder as from a terminal.

## Requirements

### Requirement: CLI locations
The system SHALL store the absolute path of each agent CLI. It SHALL be able to detect them from the user's login shell and SHALL let the user set them by hand.

#### Scenario: Detect when opened from Finder
- **WHEN** the app is opened from Finder and a CLI is on the PATH of the user's login shell
- **THEN** detection finds it and stores its absolute path

#### Scenario: Check a path
- **WHEN** a CLI path is detected or entered
- **THEN** the system runs the CLI's version command and shows the version, or an error if it does not work

#### Scenario: CLI not available
- **WHEN** the CLI selected for a project has no working path
- **THEN** starting an agent operation is refused with a message that leads to settings

### Requirement: Child process environment
Agents and checks SHALL run with the environment of the user's login shell, so that tools and credentials that work in the user's terminal work in the app. The system MUST NOT write that environment to disk or to logs.

#### Scenario: Tool from the shell profile
- **WHEN** a check command uses a tool that is only on the PATH set by the user's shell profile, and the app was opened from Finder
- **THEN** the command finds the tool

#### Scenario: Shell environment cannot be read
- **WHEN** the login shell fails or does not answer in time
- **THEN** the app still starts, uses its own environment, and shows a warning

### Requirement: Run settings
The system SHALL let the user choose the default CLI, and for each CLI an optional model and a permission level for unattended runs. It SHALL let each project choose its CLI, maximum attempts and agent timeout. Defaults SHALL be automatic permission mode, 5 attempts and 30 minutes per agent run.

#### Scenario: Defaults
- **WHEN** the user starts a build without changing any settings
- **THEN** the build uses automatic permission mode, at most 5 attempts, and 30 minutes per agent run

#### Scenario: Risky permission level
- **WHEN** the user selects the level that skips all permission checks
- **THEN** the system warns that the agent can run any command on this Mac, and applies it only after confirmation

#### Scenario: Invalid value
- **WHEN** the user enters a limit that is not a positive number
- **THEN** the system rejects it and keeps the previous value

### Requirement: No credential handling
The system MUST NOT ask for, store or display agent logins or API keys. When a CLI reports that it is not logged in, the system SHALL show that message and tell the user to log in using the CLI itself.

#### Scenario: Not logged in
- **WHEN** an agent run fails because the CLI is not logged in
- **THEN** the user sees the CLI's message and is told to log in from a terminal
