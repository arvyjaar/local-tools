# Tasks

`go test ./...` passes after every task. Manual checks run against RustFS, never against the bucket in `.env`.

## 1. Run natively

- [x] 1.1 Remove the running `s3-manager` container with `make down` while compose still defines it; verify `docker ps -a` no longer lists it
- [x] 1.2 Rename the Go module and binary to `local-tools`; verify `make build` creates `bin/local-tools`
- [x] 1.3 Listen on `127.0.0.1` with default port 8084 and validate `HTTP_PORT`; verify with tests for the default, a chosen port and invalid values
- [x] 1.4 Detect a used port by connecting to `127.0.0.1` and `[::1]` before listening; verify with a test that holds the port on all interfaces and expects an error naming the port and `HTTP_PORT`
- [x] 1.5 Add the host check and `http.CrossOriginProtection` around all routes; verify with tests for a foreign host, a cross-origin POST, another localhost port, and a same-origin POST
- [x] 1.6 Delete `Dockerfile` and `.dockerignore`, reduce `compose.yaml` to RustFS on `127.0.0.1`, replace `make up` and `make down` with `make rustfs-up` and `make rustfs-down`, and let `make run` work without `.env`; verify `make rustfs-up` followed by `make test-integration` passes
- [x] 1.7 Update `.env.dist` and the README sections on running, configuration and access; verify that the documented commands run as written

## 2. Split S3 into adapter and application

- [x] 2.1 Move `internal/storage` to `internal/s3/out/minio`, and `Store`, `Entry`, `FolderStats`, `Object` and `ErrNotFound` to `internal/s3/app`; verify that unit and integration tests pass
- [x] 2.2 Move path helpers, protection and the stats cache with their tests to `internal/s3/app`; verify that the moved tests pass
- [x] 2.3 Add `app.Service` with listing, search, tree, folder creation, protection, upload and download; verify that the existing HTTP tests pass with unchanged expectations
- [x] 2.4 Move single and multiple deletes into `Service`, with the `ConfirmRequired` error; verify with service tests for a protected folder, an item inside it, a parent of it, and several items
- [x] 2.5 Move the handlers and S3 templates to `internal/s3/in/web`; verify that `internal/web` contains only shared code
- [x] 2.6 Add the import test for the rules in design.md, decision 1; verify that it fails when a forbidden import is added temporarily

## 3. Shared UI and shell

- [x] 3.1 Create `internal/ui` with the htmx helpers, renderer, layout, notifications and confirm dialog; verify that the htmx tests pass there and `internal/web` is gone
- [x] 3.2 Add the section navigation with the current section marked; verify with a test on the full page
- [x] 3.3 Move all S3 routes, links and assets below `/s3/` and redirect `/` with its query; verify with the existing tests on the new URLs, plus tests for `/`, `/s3` and `/?prefix=reports/&q=jan`
- [x] 3.4 Split `app.js` into `ui.js` and `s3.js` using the data attributes in design.md, decision 6; verify that `ui.js` contains no S3 URLs or S3 element ids
- [x] 3.5 Split `style.css` into shared and S3 styles; verify that S3 pages look the same before and after, in wide and narrow windows

## 4. Independent sections

- [x] 4.1 Collect S3 settings problems instead of exiting, and show them on a page below `/s3/`; verify with tests for a missing key, an invalid `PROTECTED_PREFIXES`, and credential values not appearing on the page
- [x] 4.2 Create the bucket in the background, retrying with 10 seconds per attempt; verify by starting the app while S3 is unreachable, then making it reachable and reloading the page
- [x] 4.3 Update the README on section behaviour, URLs and code layout; verify that every path it names exists

## 5. Integration checks

- [x] 5.1 Check in the browser against RustFS: browsing, search, reload, back button, folder tree, creating a folder, and sorting by each column
- [x] 5.2 Check in the browser against RustFS: upload by button and by drop, opening another folder during an upload, download, shift-click selection, and deleting single, several and protected items
- [x] 5.3 Stop Colima, with the user's agreement since it stops all containers, and verify that the app starts and serves its pages
