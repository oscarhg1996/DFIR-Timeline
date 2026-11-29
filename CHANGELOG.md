# Changelog

All notable changes to DFIR-Timeline will be documented
in this file.

This project intends to follow Semantic Versioning and
the Keep a Changelog format.

## [Unreleased]

### Planned

- Incident metadata and schema.
- Incident creation and loading.
- Incident-specific directories.
- Persistent incident storage.
- Revision management.
- Automatic saving and recovery.
- Graphical incident management.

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
