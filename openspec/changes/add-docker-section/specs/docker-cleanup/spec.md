# Spec Delta

## Purpose

Frees disk space in the local Docker in one step, while showing beforehand exactly what will be removed.

## ADDED Requirements

### Requirement: Cleanup preview
The cleanup page SHALL list what can be removed, grouped into stopped containers, untagged images, other unused images, unused volumes and build cache, with sizes and a total for what is ticked.

#### Scenario: Ticking items
- **WHEN** the user ticks an item or a whole group
- **THEN** the number of items and the space they free are updated

#### Scenario: Default selection
- **WHEN** the cleanup page opens
- **THEN** only untagged images and the build cache are ticked

### Requirement: Only previewed items are removed
A cleanup SHALL remove only items that were ticked in the preview and can still be removed when it runs.

#### Scenario: Item came into use
- **WHEN** a ticked container was started after the preview was shown
- **THEN** it is kept, the other ticked items are removed, and the result says that one was skipped

#### Scenario: New unused item
- **WHEN** another image became unused after the preview was shown
- **THEN** it is kept

### Requirement: Cleanup result
After a cleanup the app SHALL say how many items were removed and how much space was freed. A failure on one item SHALL NOT stop the others.

#### Scenario: One item fails
- **WHEN** Docker refuses to remove one of three items
- **THEN** the other two are removed, and the result names the reason for the failed one

### Requirement: Volumes in a cleanup
A cleanup that includes volumes SHALL require typing the number of volumes, enforced by the server.

#### Scenario: Count not typed
- **WHEN** a cleanup with two volumes arrives without the text `2 volumes`
- **THEN** nothing at all is removed and the page asks for it

### Requirement: k3d is left out
Containers, volumes and images of k3d clusters SHALL NOT be offered or removed by a cleanup, and the page SHALL say that they were left out.

#### Scenario: Stopped cluster
- **WHEN** a k3d cluster is stopped and the user opens the cleanup page
- **THEN** none of its containers, volumes or images is listed
- **AND** a cleanup request naming one of them leaves it in place
