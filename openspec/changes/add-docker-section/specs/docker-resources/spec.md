# Spec Delta

## Purpose

Shows the containers, images and volumes of the local Docker and lets the user manage them one by one, without endangering a k3d cluster or data by mistake.

## ADDED Requirements

### Requirement: Container list
The Docker section SHALL list all containers, running or not, with state, image, published ports, project and size.

#### Scenario: Running and stopped containers
- **WHEN** one container runs and another has exited
- **THEN** both are listed, and their states are told apart by text and colour

### Requirement: Container actions
The user SHALL be able to start, stop, restart and remove a container. A running container cannot be removed.

#### Scenario: Restarting
- **WHEN** the user restarts a container
- **THEN** it is restarted, and the list shows its new state

#### Scenario: Removing a running container
- **WHEN** a request to remove a running container arrives
- **THEN** it is refused with the advice to stop it first

### Requirement: Container logs
The user SHALL be able to read the latest log lines of a container next to the list, and refresh them.

#### Scenario: Container that exited with an error
- **WHEN** the user opens the logs of a stopped container
- **THEN** its latest output, from both standard output and standard error, is shown without leaving the list

### Requirement: Image list
The Docker section SHALL list all images with tags, size, creation date and the containers that use them. Unused images can be removed; used ones cannot.

#### Scenario: Image in use
- **WHEN** a stopped container still uses an image
- **THEN** the image shows that container and offers no removal
- **AND** a request to remove it is refused

#### Scenario: Image with several tags
- **WHEN** the user removes an unused image with two tags
- **THEN** both tags and the image are gone

### Requirement: Volume list
The Docker section SHALL list all volumes with size, project and the containers that use them.

#### Scenario: Volume of a stopped container
- **WHEN** a volume is used only by a stopped container
- **THEN** it counts as used and cannot be removed

### Requirement: Removing volumes needs confirmation by name
Removing a volume SHALL require typing its name, or the number of items when several are removed. The server SHALL enforce this regardless of the page.

#### Scenario: Name not typed
- **WHEN** a request to remove an unused volume arrives without the right name
- **THEN** nothing is removed and the page asks for the name

### Requirement: k3d clusters are protected
Containers, volumes and images that belong to a k3d cluster SHALL be marked as such and SHALL NOT be removable in the app, whether the cluster runs or not.

#### Scenario: Stopped cluster
- **WHEN** a k3d cluster is stopped and a request to remove one of its containers, volumes or images arrives
- **THEN** it is refused with a message naming the cluster

### Requirement: Docker not reachable
When Docker does not answer, the pages of the section SHALL say so and offer to start Colima. Other sections keep working.

#### Scenario: Colima is stopped
- **WHEN** the user opens the container list while Colima is stopped
- **THEN** the page says that Docker is not running and has a button to start Colima
