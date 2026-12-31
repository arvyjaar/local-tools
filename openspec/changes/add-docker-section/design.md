# Design

## Context

See proposal.md for motivation. The section follows the layout from the restructure: rules in `app`, handlers in `in/web`, Docker and Colima access in `out`. Docker 29 with API 1.40 to 1.54 runs in Colima here. No k3d cluster exists yet, so its handling is based on the labels k3d sets.

## Goals / Non-Goals

**Goals:**
- What may be removed is decided in one place, as plain functions over a snapshot.
- Pages open quickly even when Docker needs long to add up sizes.

**Non-Goals:**
- Supporting remote Docker hosts or other VMs than Colima.

## Decisions

### 1. Docker's HTTP API with the standard library

`out/engine` talks to the socket with `net/http` and decodes the few fields it needs. The official SDK would bring many dependencies for about ten calls; parsing `docker` output is fragile. The client reads the API-Version header from an unversioned HEAD /_ping and uses the highest mutually supported version, currently up to 1.57. Disk usage requests ask for verbose items and also accept the flat lists returned before 1.52.

The socket is `~/.colima/<profile>/docker.sock` (`COLIMA_HOME` is respected). `COLIMA_PROFILE` picks the profile; `DOCKER_SOCKET` overrides the path.

### 2. The colima command for the VM

`out/colima` runs `colima list --json` for state and size, which also works while the VM is stopped, and one `colima ssh` for memory and disk use. The configured size comes from the lines `cpu`, `memory` and `disk` in `colima.yaml`. Three top-level numbers do not justify a YAML dependency.

The command is looked up in `PATH`, then in the Homebrew folders.

### 3. Concrete types, no interfaces

`app` uses the two `out` packages directly. Tests run the real engine client against a fake server on a Unix socket, and the real Colima client against a small script.

### 4. One snapshot, plain rules

`app` reads containers, images and volumes into a snapshot and derives from it: what uses what, which k3d cluster owns what, and why something cannot be removed. Lists, single removals and cleanup all ask the same functions. Removals read a new snapshot first.

k3d ownership:
- containers and volumes with the label `app=k3d`; the cluster name is in `k3d.cluster`
- volumes mounted by such containers, which includes the unnamed ones holding the cluster's data
- images used by such containers, or from `rancher/k3s` and `ghcr.io/k3d-io/`

Starting and stopping single nodes stays allowed, since it loses nothing.

### 5. Sizes come later

Docker walks the file system to add up container and volume sizes. The lists open without them, and cells fetch them through the shared `data-lazy` mechanism. All cells share one request, cached for a minute and dropped after a removal. The cleanup page waits for sizes, since they are its point.

An image counts with the size it does not share with others, so shared layers are not counted twice. The total is still an estimate: layers that the build cache also holds are freed only once the cache is cleared too.

### 6. Cleanup removes ids, not categories

Docker's own prune calls remove whatever is unused at that moment, and would include k3d. The page therefore posts the ids that were ticked. The server keeps those that are still removable, removes them one by one in the order containers, images, volumes, and reports the rest. Only the build cache uses Docker's prune.

### 7. Long Colima actions run in the background

Starting takes from seconds to minutes. The service runs one action at a time, detached from the request and from the app's own process group, so closing the page or stopping the app does not interrupt it. The page polls until it ends. The last lines of output are kept for the error case.

### 8. Navigation

The sidebar lists the pages with a dot for Docker's state. Responses for page changes include it as an out-of-band swap, so the current page stays marked.

### 9. Trying out removals safely

Removals and cleanup are tried in the browser against a separate Docker daemon running in a container, through `DOCKER_SOCKET`, never against the user's own images and volumes.

## Risks / Trade-offs

- [k3d labels change, or a cluster is not recognised] → Volumes still need the name typed, and used images and volumes cannot be removed. Check again once a real cluster exists.
- [Docker changes its API] → Check the release notes and update response decoding and fixtures before raising the client maximum.
- [Fixed-size sums mislead when images share layers] → Shared size is left out, so the preview never promises too much.
