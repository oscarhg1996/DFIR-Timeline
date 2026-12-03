# DFIR-Timeline

![DFIR Timeline logo](assets/branding/logo.png)

An offline-first digital forensics and incident response timeline application designed to support real-time investigation documentation, chronological event reconstruction, and executive-level incident presentations.

## Project Status

**Current milestone: v0.9.0 - Pinned Input Window**

The application foundation, investigation management,
timeline persistence, interactive timeline views and evidence management
have been implemented on the primary Windows platform.

DFIR-Timeline remains under development and is not
approved for production use.

## Implemented Functionality

### Application Foundation

- Standalone Go executable with embedded web resources.
- Loopback-only HTTP server.
- Automatic browser launch and session authentication.
- Local investigator profiles and PIN-based recovery.
- Session expiration and investigator activity tracking.

### Investigation Management

- Local investigation creation and management.
- Investigation metadata and configurable display timezone.
- Automatic saving and revision management.
- Recovery from retained revision snapshots.
- Investigation-specific local storage.

### Timeline Management

- Manual event creation, editing and deletion.
- Immediate persistence of submitted changes.
- Preservation of original source timestamps.
- Timezone normalization and chronological sorting.
- Lightweight event change audit log.
- Optimistic revision and version-token validation.

### Interactive Timeline Views

- Input, Analyst and Presenter views.
- Independent compact Quick Input window.
- Cross-window event synchronization.
- Analyst search and visibility filtering.
- Configurable presentation marker colors.
- Horizontal chronological presentation timeline.
- Fullscreen presentation with stationary navigation.
- Reversible event visibility controls.

### Evidence Management

- Local evidence attachments with original filenames.
- Investigation-specific evidence storage.
- SHA-256 integrity verification.
- Multiple attachments and URL references per event.
- Optional descriptive URL labels.
- Explicit confirmation before opening external URLs.
- Native evidence opening and folder navigation on Windows.
- Restricted direct opening of potentially unsafe file types.
- Evidence references available in Analyst and Presenter views.
- Attachment support in Quick Input.
- Historical attachment retention following event edits.
- Authenticated, bounded and serialized evidence uploads.

### Validation

- Nine backend packages passing.
- 346 automated frontend tests passing.
- Go race detector passing for timeline, incident
  and server packages.
- Successful Windows executable compilation and startup.

See the milestone records for implementation details,
validation scope and known limitations.

- [v0.1 Foundation](docs/foundation-v0.1.md)
- [v0.2 Investigation Management](docs/v0.2-milestone.md)
- [v0.3 Timeline Persistence](docs/v0.3-milestone.md)
- [v0.4 Interactive Timeline Views](docs/v0.4-milestone.md)
- [v0.5 Evidence Management](docs/v0.5-milestone.md)


## Objectives

- Simplify incident documentation during active investigations.
- Automatically organize events chronologically.
- Normalize timestamps across multiple time zones while preserving original source timestamps.
- Associate investigation events with supporting evidence.
- Produce professional, interactive timelines and PDF reports.
- Support both false-positive investigations and complex security incidents.

## Planned Features

- Persistent custom tags and categorization.
- Graceful application shutdown from the interface.
- MITRE ATT&CK technique mapping.
- PDF timeline export.
- Investigation archive import and export.
- Native always-on-top Quick Input support.
- Additional filesystem and application hardening.
- Packaging and code signing.
- Cross-platform runtime validation.


## Technology Stack

- Go — application backend.
- HTML, CSS and JavaScript — browser-based interface.
- JSON — structured incident storage.
- Local filesystem — evidence and report storage.
- Embedded frontend resources and time-zone data.

## Security and Privacy

The application is designed around local operation and minimal runtime dependencies.

- No telemetry or analytics.
- No cloud storage.
- No external API or SIEM integrations.
- Loopback-only web server.
- Secure handling of untrusted input.
- Preservation of original evidence.
- Security testing throughout development.

## Development Philosophy

This project prioritizes security, usability, maintainability and forensic accuracy over feature quantity.

Development follows an incremental process involving requirements definition, threat modeling, implementation, code review, automated testing and manual security validation.

## Supported Platforms

Planned support:

- Windows
- macOS
- Linux — subject to future validation.

## Development Roadmap

- v0.1.0 — Application foundation.
- v0.2.0 — Incident storage and automatic saving.
- v0.3.0 — Event management and time-zone normalization.
- v0.4.0 — Interactive timeline visualization.
- v0.5.0 — Evidence management.
- v0.6.0 — Investigation enhancements.
- v0.7.0 — Executive reporting and PDF export.
- v0.8.0 — Security hardening and validation.
- v0.9.0 — Packaging and code signing.
- v1.0.0 — First validated public release.

## Disclaimer

DFIR-Timeline is currently under development. Its functionality, security and forensic accuracy have not yet been validated for operational use.
