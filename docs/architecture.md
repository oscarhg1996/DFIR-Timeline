# DFIR-Timeline — Application Architecture

**Document version:** 0.1.0
**Status:** Draft

## 1. Architecture Overview

DFIR-Timeline is a standalone, offline-first digital forensics and incident response application using a compiled Go backend and browser-based graphical interfaces.

The application shall provide three dedicated views:

- Quick Input View — Capture.
- Analyst View — Analyze.
- Presenter View — Present.

All three views shall use a shared application backend and incident dataset.

The application shall not require a dedicated server, external database, cloud service, or separately installed language runtime during normal operation.

## 2. Technology Stack

| Component | Technology |
|---|---|
| Backend | Go |
| HTTP server | Go net/http |
| Frontend | Native HTML, CSS and JavaScript |
| Frontend packaging | Go embed |
| Incident serialization | JSON |
| Persistent storage | Local filesystem |
| Timestamp normalization | Go time package |
| Time-zone database | Go time/tzdata |
| Evidence hashing | SHA-256 |
| Initial PDF generation | Browser print-to-PDF |
| Version control | Git |
| Repository hosting | GitHub |

Third-party runtime dependencies shall be avoided where practical.

Any proposed dependency must be reviewed for functional necessity, security, licensing and maintenance.

## 3. Presentation Architecture

### 3.1 Quick Input View

The Quick Input View shall operate as a compact, resizable browser window designed for rapid event capture during active investigations.

Responsibilities include:

- Displaying the active incident.
- Recording event dates, times and source time zones.
- Recording analyst-defined event titles.
- Accepting optional descriptions and metadata.
- Attaching supporting files, images and source references.
- Submitting events to the backend.
- Displaying automatic save status.

The interface shall remember applicable input preferences to reduce repetitive data entry.

Submitted event data shall not be cleared until successful persistence is confirmed.

The Quick Input View shall not contain timeline visualizations or incident management controls.

Native always-on-top functionality is deferred pending platform-specific implementation review.

### 3.2 Analyst View

The Analyst View shall serve as the primary application workspace and default startup interface.

Responsibilities include:

- Incident creation and management.
- Event creation, editing and deletion.
- Horizontal timeline visualization.
- Reviewing and correcting source timestamps.
- Selecting timeline display time zones.
- Evidence management and integrity verification.
- Date ranges, searching and filtering.
- MITRE ATT&CK mapping.
- Investigation findings.
- Significant event selection.
- Presentation configuration.
- Report preparation and export.
- Automatic save status.

The Analyst View shall provide access to the Quick Input and Presenter views.

### 3.3 Presenter View

The Presenter View shall provide a dedicated read-only interface for incident briefings.

Responsibilities include:

- Displaying a horizontal chronological timeline.
- Displaying analyst-defined event titles prominently.
- Displaying normalized timestamps.
- Presenting event descriptions.
- Displaying selected supporting evidence.
- Previous and next event navigation.
- Keyboard arrow navigation.
- Direct event selection.
- Full-screen presentation.
- Presenting all events or selected significant events.
- PDF export.

Security classifications, MITRE ATT&CK mappings and other metadata shall remain optional supporting information.

The Presenter View shall not contain event creation, modification or deletion controls.

Presentation navigation shall not modify incident records.

Read-only presentation behavior shall be enforced through the permitted application operations, rather than relying exclusively on hidden interface controls.

### 3.4 Frontend Resources

All required frontend resources shall be embedded into the compiled Go executable.

The frontend shall not contain:

- External scripts.
- External fonts.
- CDN references.
- Analytics or telemetry.
- Automatic remote resource loading.

Untrusted event content shall be rendered as text rather than executable HTML.

## 4. HTTP Server Architecture

The Go HTTP server shall provide communication between the browser interfaces and application logic.

Responsibilities include:

- Serving embedded frontend resources.
- Handling local application requests.
- Validating request methods and content types.
- Enforcing request size limits.
- Validating Host and Origin information.
- Enforcing session-specific authorization.
- Returning structured error responses.
- Preventing unauthorized filesystem access.

The HTTP server shall bind exclusively to the IPv4 loopback address.

An available local port should be selected at startup to minimize conflicts.

Wildcard network bindings shall not be permitted.

Unrestricted cross-origin requests shall not be enabled.

## 5. Shared State and Synchronization

The backend shall remain the authoritative source of incident data.

All three views shall operate on the same incident dataset.

Changes submitted through the Quick Input View shall become available in the Analyst View after successful persistence.

The Presenter View shall consume incident data without modifying investigation records.

The synchronization implementation shall:

- Prevent silent overwriting of concurrent changes.
- Detect stale event modifications.
- Serialize persistent storage operations.
- Provide confirmation of successful changes.
- Handle failed requests without silently discarding input.
- Avoid unnecessary duplication of incident data.

The initial implementation may use lightweight local polling.

Alternative synchronization mechanisms shall be considered only when justified by functional requirements.

## 6. Application Logic

Application logic shall remain independent of browser presentation concerns.

### 6.1 Incident Management

- Incident creation and loading.
- Incident metadata validation.
- Event creation and modification.
- Incident classification and disposition.
- Investigation findings.

### 6.2 Timeline Management

- Chronological event sorting.
- Deterministic ordering of equivalent timestamps.
- Duration calculations.
- Event filtering.
- Significant event selection.
- Presentation ordering.

Analyst-defined event titles shall be the primary timeline labels.

### 6.3 Timestamp Management

- Source timestamp validation.
- UTC normalization.
- Daylight saving time handling.
- Ambiguous timestamp detection.
- Display time-zone conversion.
- Timestamp precision preservation.

### 6.4 Evidence Management

- Controlled attachment imports.
- Evidence metadata generation.
- SHA-256 calculation.
- Evidence integrity verification.
- Safe evidence retrieval.
- Supported passive image previews.

### 6.5 Storage Management

- Incident persistence.
- Automatic saving.
- Recovery management.
- Schema version validation.
- Filesystem boundary enforcement.
- Concurrent modification protection.

## 7. Data Storage Architecture

Each incident shall be stored independently in a local project directory.

Operational data shall remain outside the application source-code repository.

Proposed incident structure:

    incident-directory/
        incident.json
        evidence/
        reports/
        recovery/

The incident JSON document shall contain:

- Schema version.
- Incident identifier.
- Incident metadata.
- Event records.
- Original and normalized timestamps.
- Evidence references.
- Custom fields and tags.
- MITRE ATT&CK mappings.
- Investigation findings.
- Presentation settings.
- Creation and modification timestamps.
- Record revision information.

Application-generated identifiers shall be used to manage incident records and stored evidence paths.

User-controlled names shall not be trusted as filesystem paths.

Browser storage shall not be the authoritative persistent data store.

## 8. Automatic Saving and Recovery

The application backend shall control persistent incident storage.

Automatic saving shall use serialized storage operations.

The storage implementation shall:

- Validate data before persistence.
- Use temporary files and appropriate replacement operations.
- Preserve a previous valid incident version.
- Detect and report storage failures.
- Prevent concurrent writes from corrupting incident data.
- Support recovery following interrupted saves.

The frontend shall report a successful save only after receiving confirmation from the backend.

Failed saves shall be clearly displayed to the analyst.

The durability and replacement behavior shall be tested independently on Windows and macOS.

## 9. Timestamp Architecture

The normalized UTC timestamp shall be the authoritative value for chronological sorting.

Each event shall retain:

- Original source timestamp.
- Original source time zone or UTC offset.
- Normalized UTC timestamp.
- Original timestamp precision.
- Event creation timestamp.
- Event modification timestamp.

Duration-based events shall additionally preserve applicable end timestamp information.

Changing the display time zone shall not modify the original source timestamps or normalized UTC values.

Ambiguous or nonexistent local timestamps shall require explicit resolution rather than silent correction.

The application shall use an embedded time-zone database to support consistent offline conversions.

## 10. Evidence Architecture

Evidence files may be copied into incident-specific evidence directories.

Original source files shall not be modified by the application.

Stored evidence metadata shall include:

- Evidence identifier.
- Original filename.
- Stored filename.
- File size.
- SHA-256 hash.
- Import timestamp.
- Description.
- Associated event identifiers.

Evidence references shall use controlled relative paths or application-generated identifiers.

Only explicitly supported passive image formats shall be eligible for inline previews.

Other evidence formats shall be treated as opaque files.

External source URLs shall remain passive references and shall not be automatically retrieved.

Evidence hashing supports integrity verification but does not independently establish forensic chain of custody.

## 11. Application Startup

The proposed startup sequence is:

1. Initialize application configuration.
2. Resolve and validate the local data directory.
3. Establish exclusive application data access.
4. Initialize session security controls.
5. Bind the HTTP server to a loopback address.
6. Start the local HTTP server.
7. Launch the default browser.
8. Display the Analyst View.

If automatic browser launching fails, the application shall provide a safe manual access method.

Startup failures shall be reported clearly.

The application shall not require administrator privileges for normal operation.

## 12. Application Shutdown

The application shall support controlled shutdown.

Shutdown should:

- Stop accepting new state-changing requests.
- Complete or safely abort pending storage operations.
- Release application data locks.
- Terminate the local HTTP server.

Closing an individual browser window shall not automatically terminate the application while other views are active.

The final shutdown mechanism remains subject to implementation review.

## 13. Security Boundaries

The application shall recognize the following trust boundaries:

- Browser to local HTTP server.
- Untrusted input to application logic.
- Application logic to local filesystem.
- Imported files to evidence storage.
- Incident data to presentation and report generation.
- Concurrent requests to shared incident state.

Localhost communication shall not be considered inherently trusted.

Security controls shall include:

- Session-specific request authorization.
- Cross-site request forgery protection.
- DNS rebinding protection.
- Input validation.
- Path containment.
- Content Security Policy.
- Safe rendering of untrusted text.
- Resource limits.
- Controlled file permissions.
- Concurrent modification protection.

The application shall not provide arbitrary command execution, arbitrary filesystem access or automatic external resource retrieval.

## 14. Network Architecture

The application shall require no external network connectivity during normal operation.

Permitted application communication:

- Browser communication with the local Go HTTP server.

Excluded communication:

- Telemetry.
- Cloud synchronization.
- External API requests.
- Automatic updates.
- SIEM or EDR integrations.
- Remote resource loading.

Application-controlled traffic shall be distinguished from independent operating system and browser traffic during security testing.

## 15. Build and Distribution

The application shall be compiled into platform-specific executables.

Frontend assets and time-zone data shall be embedded.

Release artifacts shall include:

- Platform-specific executable.
- Version identifier.
- SHA-256 checksum.
- Release notes.
- Applicable licensing information.

Platform-specific code signing shall be introduced before validated public distribution.

The build process shall be documented and automated where practical.

## 16. Proposed Source Structure

    DFIR-Timeline/
        main.go
        go.mod
        README.md
        internal/
            server/
            incident/
            timeline/
            storage/
            evidence/
            timestamps/
        web/
            index.html
            quick-input.html
            presenter.html
            css/
            js/
        docs/
        tests/
            fixtures/

Directories and components shall be introduced incrementally as implementation requires them.

Go unit tests should normally reside alongside the source files they validate.

## 17. Architectural Constraints

- Offline-first operation.
- Minimal runtime dependencies.
- Cross-platform compatibility.
- Single application backend.
- Shared authoritative incident storage.
- No external database service.
- No remote collaboration.
- No automated incident response.
- No execution of attached evidence.
- No operational investigation data in version control.

## 18. Open Design Decisions

The following require further implementation review:

- Platform-specific application data directories.
- Session initialization and browser launch security.
- JSON schema and migration strategy.
- Automatic save scheduling.
- Cross-window synchronization.
- Concurrent application instance handling.
- Storage recovery retention.
- Supported evidence formats and size limits.
- Presentation consistency during concurrent edits.
- PDF generation limitations.
- Code signing and release distribution.

## 19. Architecture Status

This document describes the proposed application architecture.

No component shall be considered implemented, secure or validated solely because it is described in this document.
## 20. Implemented Foundation Baseline

The v0.1 application infrastructure has been implemented.

The current application contains the browser, profile,
server and strictjson packages. Frontend resources reside
under internal/server/web and are embedded in the executable.

The implemented startup sequence uses automatic browser
authentication through a single-use launch credential.

Application profiles are stored in platform-specific
configuration directories.

Exclusive cross-process data access and complete incident
storage management remain pending.

If browser launch fails, the current implementation requires
application restart rather than exposing the launch credential
through ordinary terminal output.

See foundation-v0.1.md for implementation details,
validation results and residual risks.
