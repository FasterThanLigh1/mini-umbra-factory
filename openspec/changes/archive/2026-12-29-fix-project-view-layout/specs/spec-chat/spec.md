## ADDED Requirements

### Requirement: Approval actions stay visible
In the Spec step, the approval state and the actions that belong to it SHALL stay visible in the same place while the user scrolls through the spec and goals. All of the spec and goals SHALL remain reachable by scrolling.

#### Scenario: Open the build after reading
- **WHEN** the spec is approved and the user scrolls down through a long spec
- **THEN** Open the build stays visible and can be pressed without scrolling back

#### Scenario: Approve after reading
- **WHEN** the spec waits for approval and the user scrolls to its last line
- **THEN** that line is shown in full and Approve is still visible
