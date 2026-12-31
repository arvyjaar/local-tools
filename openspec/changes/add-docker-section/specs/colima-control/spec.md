# Spec Delta

## Purpose

Shows the state of the Colima virtual machine that runs the local Docker, and lets the user start and stop it.

## ADDED Requirements

### Requirement: Colima status
The Colima page SHALL show whether the VM runs, its CPUs, and how much of its memory and disk is used.

#### Scenario: VM is running
- **WHEN** the user opens the Colima page while the VM runs
- **THEN** its state, CPUs, and used and total memory and disk are shown

### Requirement: Configured size not applied
The Colima page SHALL warn when the running VM has another number of CPUs, memory or disk than its configuration file says, and that a restart applies it.

#### Scenario: File changed while running
- **WHEN** the VM runs with 4 CPUs and the file says 6
- **THEN** the page shows both numbers and says that a restart applies the change

### Requirement: Start, stop and restart
The user SHALL be able to start, stop and restart Colima. The page SHALL show that the action is running and update itself when it ends.

#### Scenario: Starting
- **WHEN** the user starts Colima
- **THEN** the page shows that it is starting, and shows the running VM once done without a reload

#### Scenario: Start fails
- **WHEN** Colima cannot start
- **THEN** the page shows the last lines of its output

#### Scenario: Second action
- **WHEN** another start, stop or restart is requested while one is running
- **THEN** it is refused

### Requirement: Warning before stopping
Before stopping or restarting Colima the app SHALL say how many running containers will stop, and name the k3d clusters among them.

#### Scenario: Cluster is running
- **WHEN** the user stops Colima while a k3d cluster runs
- **THEN** the confirmation names the cluster

### Requirement: Colima not installed
When the `colima` command cannot be found, the page SHALL say so.

#### Scenario: Command missing
- **WHEN** the user opens the Colima page on a Mac without Colima
- **THEN** the page says that `colima` was not found instead of showing an empty status
