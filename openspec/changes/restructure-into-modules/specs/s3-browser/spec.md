# Spec Delta

## Purpose

Lets the user browse and manage the files and folders of one S3 bucket from the local UI, with a safeguard against deleting protected data by mistake.

## ADDED Requirements

### Requirement: S3 operations
The S3 section SHALL let the user browse folders, search, create folders, upload, download, delete single or several items, and see folder totals.

#### Scenario: Browsing a folder
- **WHEN** the user opens `/s3/?prefix=reports/`
- **THEN** the files and subfolders of `reports/` are listed

#### Scenario: Deleting several items
- **WHEN** the user selects files and folders and confirms the deletion
- **THEN** all of them are deleted, folders with everything inside them
- **AND** the current folder is shown without them

#### Scenario: Uploading while opening another folder
- **WHEN** the user opens another folder while an upload runs
- **THEN** the upload continues into the folder where it was started

### Requirement: Own address space
All pages, actions and assets that belong to the S3 section SHALL have addresses below `/s3/`.

#### Scenario: Search in the address bar
- **WHEN** the user searches for `jan` in the folder `reports/`
- **THEN** the address bar shows an address below `/s3/` with the folder and the query
- **AND** reloading it shows the same results

### Requirement: Old links to folders and searches
Links to folders and searches made before the S3 section moved SHALL still open the same folder or search.

#### Scenario: Old bookmark
- **WHEN** the user opens `/?prefix=reports/&q=jan`
- **THEN** the S3 section shows the results for `jan` in `reports/`

### Requirement: Protected deletes
Deleting anything that would remove data in a protected folder SHALL require typing the name of what is deleted, or the number of items when several are deleted. The server SHALL enforce this regardless of the page.

#### Scenario: Name not typed
- **WHEN** a delete request for a protected folder, something inside it, or a folder containing it arrives without the right name
- **THEN** nothing is deleted
- **AND** the page asks for the name and says what is protected

#### Scenario: Name typed
- **WHEN** the same request arrives with the right name
- **THEN** the item is deleted

### Requirement: Folder protection
The user SHALL be able to protect and unprotect folders in the UI. Folders listed in `PROTECTED_PREFIXES` SHALL always be protected and cannot be unprotected in the UI.

#### Scenario: Unprotecting a configured folder
- **WHEN** a request to unprotect a folder listed in `PROTECTED_PREFIXES` arrives
- **THEN** it is refused with a message naming `PROTECTED_PREFIXES`

### Requirement: Missing or invalid settings
With missing or invalid S3 settings, every address below `/s3/` SHALL show a page that names the settings to fix. The page SHALL NOT show the values of the credentials.

#### Scenario: Secret key missing
- **WHEN** the app starts without `S3_SECRET_ACCESS_KEY` and the user opens `/s3/`
- **THEN** the page says that `S3_SECRET_ACCESS_KEY` is missing

#### Scenario: Invalid protection list
- **WHEN** `PROTECTED_PREFIXES` cannot be read
- **THEN** the S3 section is unavailable rather than running without that protection

### Requirement: S3 unreachable at startup
The app SHALL start when S3 cannot be reached, and the S3 section SHALL work once S3 is reachable again, without a restart.

#### Scenario: Connection returns
- **WHEN** the app starts while S3 is unreachable, S3 becomes reachable, and the user reloads the S3 section
- **THEN** the folder listing is shown
