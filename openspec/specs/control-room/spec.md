# control-room Specification

## Purpose

Gives the user one place to see where every project is, what is moving, and what is waiting for them.

## Requirements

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

### Requirement: Project list
The control room SHALL also list every project as text with its step, state and current attempt, so that nothing can be learned only from the graphic. Selecting a project SHALL open it.

#### Scenario: Open a project
- **WHEN** the user selects a project in the list
- **THEN** its view opens at the step it is currently in

#### Scenario: No projects
- **WHEN** there are no projects
- **THEN** the control room offers to create a project or add an existing one

### Requirement: Attention items
The control room SHALL show what is waiting for the user: a spec to approve, a deploy to approve, and builds or deploys that failed or were interrupted. Each item SHALL lead to the place where the user can act. The number of items SHALL be shown next to the control room entry for all projects, and next to the Spec, Build and Deploy tabs of an open project for that step.

#### Scenario: Deploy waiting
- **WHEN** a build passes
- **THEN** an attention item appears that opens the project's Deploy step

#### Scenario: Handled
- **WHEN** the user acts on the item so that it no longer applies
- **THEN** it disappears

#### Scenario: Numbers
- **WHEN** one project has a deploy to approve and another has a spec to approve
- **THEN** the control room entry shows 2, and the Deploy tab of the first project shows 1

### Requirement: Stop from the control room
The user SHALL be able to stop any active operation from the control room.

#### Scenario: Stop one project
- **WHEN** two projects are building and the user stops one there
- **THEN** only that build stops

### Requirement: Push in progress
While a project is being pushed, the control room SHALL show it as running at the station where it already is, with text that says it is being pushed. Selecting it SHALL open its Git step.

#### Scenario: Push after a build
- **WHEN** a project that waits at Approval is being pushed
- **THEN** its item stays at Approval, is shown as running, and its text says that it is being pushed

#### Scenario: Push ends
- **WHEN** the push ends
- **THEN** the project has the same state as before the push
