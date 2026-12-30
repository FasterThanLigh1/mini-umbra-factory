## MODIFIED Requirements

### Requirement: Factory floor
The control room SHALL show an isometric factory floor with stations for Spec, Build, Approval and Deploy, and every available project as an item at the station that matches its real state. A build SHALL be at Build from its start until it passes, including the checks. A build that failed, was stopped or was interrupted SHALL stay at Build and be shown as failed.

#### Scenario: Checks of a build
- **WHEN** a build runs its checks, before the first attempt or after one
- **THEN** its item is at Build and its text says that goals are being checked

#### Scenario: Another attempt
- **WHEN** checks fail and another attempt starts
- **THEN** the item stays at Build and its text shows the number of the new attempt

#### Scenario: Build that did not pass
- **WHEN** a build fails, is stopped or is interrupted
- **THEN** its item stays at Build, is shown as failed, and its text says how the build ended

#### Scenario: Build that passed
- **WHEN** all goals of a build pass
- **THEN** its item moves from Build to Approval

#### Scenario: Only real activity moves
- **WHEN** no operation is active in any project
- **THEN** nothing on the floor is shown as running
