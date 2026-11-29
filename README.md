# DFIR-Timeline

An offline-first digital forensics and incident response timeline application designed to support real-time investigation documentation, chronological event reconstruction, and executive-level incident presentations.

## Project Status

**Current milestone: v0.1.0 - Application Foundation**

The application foundation has been implemented and tested
on the primary Windows development platform.

DFIR-Timeline remains under development and is not approved
for production use.

## Implemented Functionality

- Standalone Go executable.
- Embedded graphical application interface.
- Loopback-only HTTP server.
- Automatic browser launch and session authentication.
- Session expiration and PIN-based recovery.
- Persistent local investigator profiles.
- Investigator settings and PIN management.
- Automated backend and frontend testing.

Incident management, timeline visualization, evidence
management and reporting remain under development.

See [Foundation Implementation Record](docs/foundation-v0.1.md)
for validation results and known limitations.

## Objectives

- Simplify incident documentation during active investigations.
- Automatically organize events chronologically.
- Normalize timestamps across multiple time zones while preserving original source timestamps.
- Associate investigation events with supporting evidence.
- Produce professional, interactive timelines and PDF reports.
- Support both false-positive investigations and complex security incidents.

## Planned Features

- Manual event creation and editing.
- Automatic saving and recovery.
- Horizontal timeline visualization.
- Interactive presentation mode with event navigation.
- Custom fields and tags.
- MITRE ATT&CK technique mapping.
- Evidence attachments and source references.
- SHA-256 evidence integrity verification.
- Executive and technical presentation modes.
- PDF export.
- Configurable display time zones.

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
