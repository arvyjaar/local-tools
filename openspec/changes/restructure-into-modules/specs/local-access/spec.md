# Spec Delta

## Purpose

Defines how the app is reached on the user's own Mac, and keeps other devices and other websites from using it, since it has no login and acts with the user's credentials.

## ADDED Requirements

### Requirement: Runs without a container
The app SHALL run as a process on the Mac and SHALL NOT need Docker or Colima to be running.

#### Scenario: Colima is stopped
- **WHEN** the user starts the app while Colima is stopped
- **THEN** the app starts and serves its pages

### Requirement: Configurable port
The app SHALL listen on the port given in `HTTP_PORT`, and on 8084 when it is not set.

#### Scenario: Default port
- **WHEN** the app starts without `HTTP_PORT`
- **THEN** it is available at `http://localhost:8084`

#### Scenario: Chosen port
- **WHEN** the app starts with `HTTP_PORT=9090`
- **THEN** it is available at `http://localhost:9090`

#### Scenario: Invalid port
- **WHEN** the app starts with an `HTTP_PORT` that is not a number from 1 to 65535
- **THEN** it exits with an error naming `HTTP_PORT`

### Requirement: Port already in use
The app SHALL exit with an error that names the port and mentions `HTTP_PORT` when another program already answers on that port on this Mac, including one listening on all interfaces.

#### Scenario: Old container still running
- **WHEN** the app starts while a container is published on the same port on all interfaces
- **THEN** it exits with an error saying that the port is in use and that `HTTP_PORT` changes it

### Requirement: Reachable from this Mac only
The app SHALL accept connections only on the loopback interface.

#### Scenario: Another device connects
- **WHEN** another device on the network connects to the Mac's address on the app's port
- **THEN** the app does not accept the connection

### Requirement: Rejects unknown host names
The app SHALL reject requests whose host is not `localhost`, `127.0.0.1` or `[::1]`, so that a website cannot reach it by pointing its own domain at this Mac.

#### Scenario: Foreign host name
- **WHEN** a request arrives with the host `example.com`
- **THEN** the app answers 403 and does nothing else

### Requirement: Rejects changes triggered by other websites
The app SHALL reject requests that could change something when the browser marks them as coming from another origin.

#### Scenario: Another website posts to the app
- **WHEN** a page from another origin, including another port on localhost, sends a POST or DELETE request to the app
- **THEN** the app answers 403 and changes nothing

#### Scenario: The app's own page
- **WHEN** the app's own page sends a POST or DELETE request
- **THEN** the request is handled normally
