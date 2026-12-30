## ADDED Requirements

### Requirement: Push in progress
While a project is being pushed, the control room SHALL show it as running at the station where it already is, with text that says it is being pushed. Selecting it SHALL open its Git step.

#### Scenario: Push after a build
- **WHEN** a project that waits at Approval is being pushed
- **THEN** its item stays at Approval, is shown as running, and its text says that it is being pushed

#### Scenario: Push ends
- **WHEN** the push ends
- **THEN** the project has the same state as before the push
