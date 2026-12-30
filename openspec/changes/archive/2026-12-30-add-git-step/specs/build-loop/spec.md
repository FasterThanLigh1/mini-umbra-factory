## MODIFIED Requirements

### Requirement: No push or merge
A build MUST NOT push or merge. During a build the system SHALL tell the agent not to push, merge or switch branches, and SHALL block ordinary Git pushes to the repository's configured remotes from the agent's processes.

#### Scenario: Build passes
- **WHEN** a build ends with all goals passing
- **THEN** nothing has been pushed or merged, and the user is shown the branch name and can go to the Git step

#### Scenario: Agent tries to push
- **WHEN** the agent runs `git push` to a configured remote during a build
- **THEN** the push fails and the remote is unchanged
