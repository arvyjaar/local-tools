SHELL := /bin/bash

.PHONY: build
build: # Build the binary
	go build -ldflags="-s -w" -o bin/local-tools .

.PHONY: run
run: build # Run the app on http://localhost:8084, with the settings in .env when there is one
	set -a; [ ! -f .env ] || source .env; set +a; exec bin/local-tools

APP := bin/Local Tools.app

.PHONY: app
app: build # Build the Mac app; it uses the .env of this folder
	rm -rf "$(APP)"
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp bin/local-tools "$(APP)/Contents/MacOS/"
	cp macos/AppIcon.icns "$(APP)/Contents/Resources/"
	cp macos/Info.plist "$(APP)/Contents/"
	plutil -insert LocalToolsProject -string "$(CURDIR)" "$(APP)/Contents/Info.plist"
	swiftc -O -o "$(APP)/Contents/MacOS/Local Tools" macos/*.swift
	codesign --force --deep --sign - "$(APP)"

.PHONY: install
install: app # Install the Mac app in ~/Applications; quit it first when it is running
	mkdir -p ~/Applications
	rm -rf ~/Applications/"Local Tools.app"
	cp -R "$(APP)" ~/Applications/

.PHONY: test
test: # Run unit and handler tests
	go test ./...

.PHONY: rustfs-up
rustfs-up: # Start RustFS, a local S3 server, for integration tests and trying things out
	docker compose up -d

.PHONY: rustfs-down
rustfs-down: # Stop RustFS; its data is kept
	docker compose down

.PHONY: test-integration
test-integration: # Run storage tests against the local RustFS (needs `make rustfs-up`)
	S3_TEST_ENDPOINT=localhost:9000 go test -count=1 ./internal/s3/out/minio/

TEST_CHROME ?= /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
.PHONY: test-browser
test-browser: # Run UI checks in an isolated Chrome profile against in-memory fixtures
	TEST_CHROME="$(TEST_CHROME)" go test -count=1 -run '^TestBrowser$$' ./internal/s3/in/web ./internal/docker/in/web

.PHONY: check-architecture
check-architecture: lint # Check section imports, template logic, view boundaries and rendering
	CHECK_DEPGUARD=1 go test -count=1 ./internal ./internal/ui

.PHONY: lint lint-fix
lint: # Check Go code, formatting and import boundaries
	golangci-lint run ./...

lint-fix: # Apply available fixes and report remaining issues
	golangci-lint run --fix ./...
