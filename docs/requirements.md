# DFIR-Timeline — Functional Requirements

**Document version:** 0.1.0
**Status:** Draft
**Project:** DFIR-Timeline

## 1. Purpose

DFIR-Timeline is a standalone, offline-first application designed to assist digital forensics and incident response professionals with documenting, organizing, analyzing, and presenting incident timelines.

The application is intended to complement existing security investigation tools rather than replace them.

## 2. Design Principles

- Security and privacy by design.
- Simple and efficient data entry.
- Forensic timestamp accuracy.
- Local ownership of investigation data.
- Minimal runtime dependencies.
- Cross-platform portability.
- Maintainable and auditable source code.
- Professional presentation capabilities.

## 3. Functional Requirements

### FR-001 — Application Startup

- Run as a standalone compiled executable.
- Automatically launch the default web browser.
- Operate through a loopback-only HTTP server.
- Require no internet connection during normal operation.
- Provide a controlled application shutdown mechanism.

### FR-002 — Incident Management

- Create, open, edit, archive, and delete incidents.
- Assign an incident identifier and title.
- Record incident classification, status, severity, and description.
- Store each incident independently.
- Support false-positive, benign-positive, and true-positive investigations.

### FR-003 — Event Management

- Create, edit, and delete events.
- Automatically organize events chronologically.
- Support events with identical timestamps.
- Support individual timestamps and duration-based events.
- Highlight the originating security alert.
- Allow events to be marked as significant for executive presentations.
- Record event creation and modification timestamps.

### FR-004 — Event Input

Required fields:

- Event date.
- Event time.
- Source time zone.
- Analyst-define event title.

Optional fields:

- Event description and annotations.
- Event category.
- Evidence source.
- MITRE ATT&CK techniques.
- Affected identity.
- Affected asset.
- Custom tags.
- Custom fields.
- Evidence attachments and source links.
- Evidence confidence.
- Event color.
- Event end timestamp.
- Significant event designation.

Event titles shall be freely defined by the analyst.

The application shall not require predefined security
categories or MITRE ATT&CK classifications.

Optional fields shall remain collapsed by default.

The application should remember previously selected
input preferences to reduce repetitive data entry.

### FR-005 — Timestamp Normalization

- Accept timestamps from multiple time zones.
- Preserve the original source timestamp and time zone.
- Normalize timestamps internally to UTC.
- Support subsecond timestamp precision.
- Account for daylight saving time.
- Detect ambiguous or invalid local timestamps.
- Allow analysts to select the presentation time zone.
- Support chronological sorting across dates and time zones.
- Never silently modify the original source timestamp.

### FR-006 — Evidence Management

- Associate multiple evidence items with individual events.
- Support local files, screenshots, images, and source URLs.
- Allow evidence to be copied into an incident-specific evidence directory.
- Preserve original filenames and source metadata.
- Calculate SHA-256 hashes for imported evidence.
- Allow verification of stored evidence integrity.
- Display supported images within the application.
- Never automatically execute attached files.
- Never automatically retrieve external URL contents.
- Never modify original source files.

### FR-007 — Timeline Visualization

- Display events on a horizontal timeline.
- Automatically update the timeline when events change.
- Display analyst-defined event titles as primary labels.
- Display normalized timestamps alongside event titles.
- Support configurable event colors.
- Highlight the originating security alert when designated.
- Support previous and next event navigation.
- Support keyboard arrow navigation.
- Allow direct selection of individual events.
- Display elapsed time between selected events.
- Support individual events and activity-duration windows.
- Support horizontal scrolling for larger incidents.
- Clearly distinguish chronological ordering from
  proportional time spacing.

Security categories, tags, and MITRE ATT&CK mappings
shall remain supporting metadata rather than mandatory
timeline labels.

### FR-008 — Presentation Mode

- Provide a dedicated read-only presentation interface.
- Support full-screen presentation.
- Display analyst-defined event titles prominently.
- Support previous and next event navigation.
- Support direct event selection.
- Support keyboard arrow navigation.
- Allow presentation of all events or selected significant
  events.
- Display event descriptions and selected supporting evidence.
- Inherit the presentation time zone selected by the analyst.
- Allow supporting metadata to be included or excluded.
- Support PDF export.
- Exclude data-entry and event-editing controls.

Presentation navigation shall not modify investigation data.

### FR-009 — Investigation Findings

Support the following finding states:

- Observed.
- Not observed within reviewed telemetry.
- Suspected.
- Inconclusive.
- Not yet investigated.

Allow findings to be associated with supporting evidence, investigation scope, and MITRE ATT&CK techniques.

Absence of observed activity must not automatically establish a false-positive disposition.

### FR-010 — MITRE ATT&CK Mapping

- Associate events with MITRE ATT&CK techniques.
- Support multiple techniques per event.
- Use a locally available ATT&CK dataset.
- Record the dataset version.
- Support filtering by technique and tactic.
- Require no automatic external connectivity.

### FR-011 — Automatic Saving

- Automatically persist incident changes.
- Display saving, saved, and failed-save states.
- Prevent silent data loss.
- Support recovery following unexpected termination.
- Retain a previous valid incident version.
- Protect against partial or corrupted file writes.

### FR-012 — Reporting and Export

- Export timelines as PDF documents.
- Support executive and technical report formats.
- Allow evidence images to be included or excluded.
- Clearly identify the selected time zone.
- Include incident metadata and disposition.
- Support portable incident data export.
- Ensure exported reports accurately represent the selected events.

### FR-013 — Filtering and Organization

- Filter events by category, tag, identity, asset, and MITRE technique.
- Search event descriptions and annotations.
- Filter for significant events.
- Preserve chronological ordering when filters are applied.

### FR-014 — Application Views

The application shall provide three distinct views using
a shared incident dataset and local application backend.

#### Quick Input View

- Provide a compact, resizable browser window.
- Support rapid event creation.
- Display the currently selected incident.
- Remember input date and time-zone preferences.
- Support optional evidence attachments and source links.
- Display automatic save status.
- Clear submitted input only after successful persistence.
- Synchronize newly recorded events with the Analyst View.
- Exclude timeline visualization and incident management.

Native always-on-top functionality may be evaluated
in a future release.

#### Analyst View

- Serve as the primary application workspace.
- Support incident creation and management.
- Support event creation, editing, and deletion.
- Display the horizontal timeline and event records.
- Support source timestamp review and correction.
- Support display time-zone selection.
- Support date ranges, searching, and filtering.
- Support evidence management and integrity verification.
- Support MITRE ATT&CK mapping and investigation findings.
- Allow selection of events for presentation.
- Support presentation configuration and PDF export.
- Display automatic save status.

#### Presenter View

- Provide a read-only incident presentation.
- Display analyst-defined event titles and timestamps.
- Support chronological event-by-event navigation.
- Support full-screen presentation.
- Display selected descriptions and supporting evidence.
- Respect analyst-configured presentation settings.
- Exclude event creation, editing, and deletion controls.

#### Shared State

- All views shall operate on the same incident dataset.
- The backend shall remain authoritative for incident data.
- Changes shall synchronize between applicable views.
- Concurrent requests shall not cause silent data loss.
- Presentation navigation shall not modify incident records.
- Persistent storage shall not depend on browser storage.

## 4. Nonfunctional Requirements

### NFR-001 — Security

- Restrict application network services to loopback interfaces.
- Validate untrusted input.
- Protect against unauthorized local HTTP requests.
- Prevent path traversal and unsafe file access.
- Prevent unintended external network communication.
- Minimize runtime dependencies.
- Apply secure coding practices throughout development.

### NFR-002 — Privacy

- Store operational investigation data locally.
- Provide no telemetry or analytics.
- Provide no cloud synchronization.
- Keep investigation data outside the source-code repository.
- Use exclusively synthetic investigation data for public demonstrations and testing.

### NFR-003 — Reliability

- Prevent silent storage failures.
- Preserve evidence integrity.
- Handle invalid input gracefully.
- Maintain predictable chronological ordering.
- Recover from supported application interruption scenarios.

### NFR-004 — Usability

- Minimize the number of interactions required to record an event.
- Keep optional input fields collapsed by default.
- Provide clear application status indicators.
- Support small investigations and complex multi-event incidents.
- Provide professional, readable executive presentations.

### NFR-005 — Portability

- Primary development platform: Windows.
- Primary supported platforms: Windows and macOS.
- Linux support subject to validation.
- No separately installed language runtime required for distributed executables.

### NFR-006 — Maintainability

- Use readable and documented source code.
- Maintain automated tests for critical functionality.
- Track changes through Git.
- Use semantic versioning.
- Document architectural and security decisions.
- Review dependencies before adoption.

## 5. Out of Scope

The following features are excluded from the initial application:

- SIEM integrations.
- EDR integrations.
- Automated incident response.
- Artificial intelligence inference.
- Cloud storage.
- Remote collaboration.
- External API integrations.
- Automatic evidence collection.
- Malware analysis or execution.
- Automatic external updates.

## 6. Acceptance Criteria

A validated release must demonstrate:

- Accurate chronological reconstruction across multiple time zones.
- Reliable automatic saving and recovery.
- Safe evidence attachment handling.
- Accurate evidence hash verification.
- Functional horizontal timeline navigation.
- Accurate PDF reporting.
- Offline operation without unexpected external connections.
- Successful functional and security testing.
- Verified operation on supported platforms.

## 7. Requirements Management

Requirements may be added or modified throughout development.

Each change should be reviewed for its functional value, security implications, implementation complexity, and testing requirements.

A documented requirement does not indicate that the corresponding functionality has been implemented or validated.
## 8. Investigator Profile and Session Requirements

### FR-015 - Investigator Profile Management

- Support a single local investigator profile.
- Require investigator first and last name.
- Allow investigator names to be modified.
- Make investigator information available for future
  investigation reports and presentations.
- Preserve local profile configuration across restarts.
- Do not require an external identity provider.

### FR-016 - Application Session Management

- Automatically authenticate application startup.
- Expire inactive sessions after 60 minutes.
- Enforce a 24-hour absolute session lifetime.
- Do not extend session lifetime through passive monitoring.
- Require the application PIN for eligible expired-session
  recovery.
- Revoke session authorization during application shutdown.
- Prevent expired sessions from performing new authorized
  application operations.

### FR-017 - Application PIN Management

- Accept 4 to 12 ASCII digits.
- Support leading-zero PINs.
- Never intentionally persist plaintext PINs.
- Store a salted derived authentication hash.
- Require the current PIN before changing the PIN.
- Generate a new random salt during PIN changes.
- Preserve the current authenticated session after PIN change.
- Do not impose an intentional failed-PIN lockout period.

The PIN provides local workspace privacy and is not intended
to establish strong identity assurance or protect files from
authorized operating-system users.

See foundation-v0.1.md for current implementation status.
