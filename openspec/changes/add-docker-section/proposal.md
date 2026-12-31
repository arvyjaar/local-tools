# Proposal

## Why

Seeing what runs in the local Docker, and freeing the space it takes, needs several `docker` and `colima` commands and some care not to remove the wrong thing. The app now has room for a second section, so these tasks can move into the same UI as S3.

## What Changes

- New **Docker** section below `/docker/`, with pages for containers, images, volumes, cleanup and Colima.
- **Containers**: state, ports, project and size; start, stop, restart, remove; logs in a side panel.
- **Images** and **volumes**: size and what uses them; remove unused ones. Removing a volume needs its name typed.
- **Cleanup**: a preview of what can go and how much it frees, then removal of exactly what was ticked, including the build cache.
- **Colima**: status, CPU, memory and disk use, a warning when the configured size is not applied yet; start, stop, restart.
- Everything that belongs to a k3d cluster is protected from removal, since a stopped cluster looks unused to Docker.
- Shared UI gains status badges, usage bars and a side panel.

Out of scope: a Kubernetes section, changing the VM size, a terminal in containers, creating containers, networks, acting on whole compose projects.

## Capabilities

### New Capabilities

- `docker-resources`: viewing and managing single containers, images and volumes, container logs, and the protection of k3d clusters.
- `docker-cleanup`: previewing and removing unused things in bulk.
- `colima-control`: the state and size of the Colima VM, and starting and stopping it.

### Modified Capabilities

None.

## Impact

- **Code**: new `internal/docker` module and its wiring; additions to `internal/ui`. `internal/s3` does not change.
- **Systems**: uses Docker's API through Colima's socket, and runs the `colima` command.
- **Dependencies**: none added.
- **Settings**: optional `COLIMA_PROFILE` and `DOCKER_SOCKET`.
