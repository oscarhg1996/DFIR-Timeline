# Changelog

All notable changes to DFIR-Timeline will be documented
in this file.

This project intends to follow Semantic Versioning and
the Keep a Changelog format.

## [Unreleased]

### Planned

- Evidence attachment management.
- Local evidence copying and SHA-256 hashing.
- Evidence references and integrity verification.

## [0.4.0-dev] - Interactive Timeline Views

### Added

- Functional Input, Analyst and Presenter views.
- Independent Quick Input browser window.
- Cross-window event submission and synchronization.
- Analyst event search and visibility filtering.
- Persistent presentation marker colors.
- Horizontal timeline with chronological event markers.
- Fullscreen presentation.
- Stable presentation navigation controls.
- Investigator-selected display timezone.

### Security

- Random case-bound Quick Input communication capability.
- Popup creation without an opener relationship.
- Restrictive Quick Input Content Security Policy.
- Duplicate submission protection.
- Unconfirmed-save retry restrictions.
- Quick Input session activity integration.
- Background heartbeats excluded from session renewal.

### Validation

- Nine backend packages passing.
- 334 frontend automated tests passing.
- Go vet passing.
- Go race detector passing for three core packages.
- Windows executable compilation and startup successful.
- Canonical default-color serialization round-trip passing.

### Known Limitations

- Native always-on-top functionality deferred.
- Complete browser-level security validation pending.
- Dedicated session activity integration tests pending.
- Historical v0.3 fixture compatibility testing pending.
- International ambiguous timestamp handling needs review.
- Evidence attachment management not implemented.

## [0.3.0-dev] - Timeline Persistence

### Added

- Manual timeline event management.
- Source timestamp preservation.
- Timezone normalization and chronological sorting.
- Immediate event persistence.
- Timeline revision and version-token validation.
- Lightweight event audit logging.

See docs/v0.3-milestone.md for milestone details.

## [0.2.0-dev] - Investigation Management

### Added

- Persistent local investigations.
- Investigation creation and metadata management.
- Automatic metadata saving.
- Revision history and recovery.
- Graphical investigation management.

See docs/v0.2-milestone.md for milestone details.


## [0.1.0] - Development Milestone

### Added

- Initial repository structure and Go module.
- Project documentation and security policy.
- Apache 2.0 license.
- Standalone Go application executable.
- Loopback-only HTTP server with dynamic port selection.
- Embedded frontend resources.
- Platform-specific browser launch implementations.
- Application startup and shutdown handling.
- Single-use launch authentication.
- Authenticated session management.
- Session activity tracking and passive monitoring.
- Browser session credential restoration.
- Persistent investigator profiles.
- Graphical investigator profile creation.
- PIN-based session recovery.
- Investigator name and PIN management.
- Go unit and integration tests.
- JavaScript frontend authentication and settings tests.
- Foundation implementation and validation record.

### Security

- Host and Origin validation.
- Bearer credential authorization.
- Restrictive browser security headers.
- Request size limits and HTTP timeouts.
- JSON input validation.
- Duplicate JSON property rejection.
- Cryptographically generated session credentials.
- Session expiration and shutdown revocation.
- Salted PBKDF2-HMAC-SHA256 PIN hashing.
- Current PIN verification before PIN modification.
- Stale frontend response protections.

### Validation

- 135 frontend automated tests passed.
- Go regression testing passed.
- Go race detector passed.
- Go vet passed.
- Manual Windows session recovery testing completed.
- Profile persistence and PIN record replacement observed.

### Known Limitations

- No operational incident management functionality.
- Filesystem hardening remains incomplete.
- Cross-platform runtime validation remains incomplete.
- Independent security assessment remains pending.
- PIN authentication is a local workspace privacy mechanism.

This is an internal development milestone, not a validated
public release.

See docs/foundation-v0.1.md for additional details.
