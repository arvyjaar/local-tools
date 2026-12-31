# Tasks

`go test ./...` passes after every task. Removals are tried only against a separate Docker daemon, never against the user's own.

## 1. Access to Docker and Colima

- [x] 1.1 Add `out/engine` with listing, disk usage, container actions, removals, build cache and logs; verify with tests against a fake server on a Unix socket, including errors and both log formats
- [x] 1.2 Add `out/colima` with state, configured size, memory and disk use, and start, stop, restart; verify with tests against a script standing in for `colima`

## 2. Rules

- [x] 2.1 Add the snapshot with usage, k3d ownership and the reasons against removal; verify with tests for used, unused, stopped-cluster and unlabelled k3d items
- [x] 2.2 Add container actions, single and multiple removals with typed names; verify with tests that refused requests reach Docker with no change
- [x] 2.3 Add cleanup preview and run; verify with tests for items that came into use, one failing item, volumes without the count, and k3d
- [x] 2.4 Add background Colima actions; verify with tests for success, failure output and a second action

## 3. Pages

- [x] 3.1 Add badges, usage bars and side panel to `internal/ui`; verify that S3 pages look the same
- [x] 3.2 Add the containers page with actions and logs; verify with handler tests
- [x] 3.3 Add the images and volumes pages; verify with handler tests, including typed names
- [x] 3.4 Add the cleanup page with running total; verify with handler tests
- [x] 3.5 Add the Colima page with polling and the state shown when Docker is not reachable; verify with handler tests
- [x] 3.6 Mount the section, read `COLIMA_PROFILE` and `DOCKER_SOCKET`, and update the README and `.env.dist`; verify with a test that both sections answer, also without S3 settings

## 4. Integration checks

- [x] 4.1 Check all pages, actions, removals and cleanup in the browser against the separate daemon, with containers labelled like a k3d cluster
- [x] 4.2 Check the pages read-only against the real Docker, and compare with `docker ps`, `docker images` and `docker volume ls`
- [x] 4.3 Check the Colima page against the real VM, and stop and start against a script standing in for `colima`
