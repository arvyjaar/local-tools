# Spec Delta

## Purpose

Hosts independent tools as sections of one local web UI, so that they share navigation and look the same while a problem in one does not affect the others.

## ADDED Requirements

### Requirement: Section navigation
Every full page SHALL show a navigation listing all sections, with the current section marked.

#### Scenario: Current section is marked
- **WHEN** the user opens a page of the S3 section
- **THEN** the navigation shows an S3 entry marked as current

### Requirement: Start page
The root address SHALL redirect to the first section, keeping the query string.

#### Scenario: Opening the root address
- **WHEN** the user opens `/`
- **THEN** the browser ends up on `/s3/`

### Requirement: Sections fail independently
A section that cannot run because of its settings SHALL NOT prevent the app from starting or other sections from working.

#### Scenario: One section has no settings
- **WHEN** the app starts without any S3 settings
- **THEN** the app keeps running and answers its health check
- **AND** the S3 section stays in the navigation

### Requirement: Results and errors are shown as notifications
The result of every action SHALL be shown as a notification. Success notifications close by themselves; error notifications stay until dismissed.

#### Scenario: Action fails
- **WHEN** an action fails while no dialog is open
- **THEN** an error notification with the reason appears and stays until dismissed
- **AND** the page content stays as it was
