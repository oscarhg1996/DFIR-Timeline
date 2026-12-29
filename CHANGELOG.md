# Changelog

## v0.11.2

### Fixed

- Restored category, platform and query language suggestions in the floating Threat Hunting Quick Input window.
- Replaced native suggestion popups with inline menus for Quick Hunt Input.
- Corrected dark-theme styling for timezone, activity status and disposition controls.

### Improved

- Organized Quick Hunt Input into four collapsible sections: Activity Details, Hunting Query, Time & Search Range, and Results & Assessment.
- Preserved entered values when sections are collapsed.
- Kept required activity fields accessible by default.
- Preserved predefined suggestions and custom value entry.

### Validation

- Added six automated regression tests for inline suggestions and collapsible sections.
- All 404 frontend tests passed.
- All 14 Go package regression suites passed.
- All 12 targeted Windows functional validation checks passed.
- Go static analysis passed.

### Compatibility

- Regular Threat Hunting Activity Input remains unchanged.
- Incident Response functionality remains unchanged.
- No changes to backend APIs or storage schemas.
- No changes to the threat intelligence import schema or AI skill.

## v0.11.1

### Improved

- Added a floating Threat Hunting activity input window consistent with the Incident Response workflow.
- Reused browser Picture-in-Picture support for always-on-top activity capture.
- Added a standard popup fallback for unsupported browsers.
- Shared activity input fields, timezone conversion and numeric result validation.
- Added automatic workspace synchronization after confirmed activity saves.
- Preserved active hunt binding, draft retention and session termination protections.

### Compatibility

- No changes to the hunt storage schema.
- No changes to the threat intelligence import schema or external AI skill.
- Existing Incident Response Quick Input remains unchanged.
- Evidence attachments remain managed through saved hunting activities.

## v0.11.0

Released as an Early Access update.

### Added

- Dedicated Threat Hunting workspace.
- Independent local hunt storage and investigation metadata.
- Structured threat intelligence JSON import and merging.
- Manual intelligence management and custom indicator types.
- Searchable IOC Bank with grouped clipboard exports.
- Hunting activities with custom telemetry categories and platforms.
- Query documentation, findings, dispositions and visibility gaps.
- Timezone-aware activity timestamps normalized to UTC.
- Direct numeric result entry, distinguishing zero from unmeasured results.
- Supporting evidence attachments with SHA-256 verification.
- Verified evidence downloads and non-destructive association removal.
- Interactive read-only intelligence windows in Presenter View.
- Executive and technical threat hunting PDF reports.
- Lightweight audit history and five retained historical revisions.
- Historical revision restoration with evidence integrity verification.
- External AI intelligence extraction skill, schema and example.

### Security and reliability

- Authenticated, origin-restricted hunt mutation endpoints.
- Commit-time session authorization checks.
- Strict JSON validation and revision conflict protection.
- Root-scoped local filesystem access and file identity checks.
- Evidence limits of 25 MiB per file, 20 files per activity,
  and 1 GiB of evidence per hunt.
- Interrupted-save detection and audit maintenance warnings.
- Unsaved editor protection and authenticated workspace clearing.
- No automatic execution of hunting queries or external intelligence URLs.

### Validation

- All 14 Go application packages passed regression testing.
- JavaScript syntax validation passed.
- Comprehensive Windows investigation workflow tested.
- Focused timezone, numeric entry and presentation regression tests passed.

### Known limitations

- Early Access software without independent security certification.
- Local, single-investigator workflow.
- Audit history is not cryptographically tamper-proof.
- Removed evidence associations retain the underlying evidence files.
- Evidence limits apply per hunt rather than globally.
- Historical recovery requires a readable current hunt record.
- No integrated SIEM query execution or automated threat conclusions.
- External AI intelligence extraction requires independent analyst review.

## v0.10.0

### Added

- Privacy-focused local application diagnostics.
- Structured diagnostic event records with restricted fields.
- Bounded log rotation and crash-safe writer locking.
- Authenticated diagnostic ZIP export with explicit confirmation.
- Native macOS default investigation storage.
- Native macOS custom storage selection and validation.
- Native macOS evidence opening.
- Native macOS storage security tests.

### Improved

- Safari Input Window evidence attachment compatibility.
- Buffered evidence transfer validation.
- Platform-specific filesystem validation.
- Application terminal logging privacy.
- Diagnostic export session lifecycle handling.

### Security and Validation

- 389 automated frontend tests passed.
- All 13 backend packages passed.
- Windows race detector passed for all 13 packages.
- Seven native macOS storage security tests passed.
- Ten corrected Safari acceptance checks passed.
- Go vet and dependency verification passed.
- No vulnerabilities reported by govulncheck.
- Source and reachable Git history credential scans completed.
- Ninety commits examined by the historical credential scan.
- Three candidate binaries inspected for credentials and
  developer-specific information.
- All 30 targeted candidate binary checks passed after
  classification of false positives.
- No confirmed credential exposure identified.
- Branding and embedded resource inventories reviewed.

### Known Limitations

- Safari uses the ordinary Input Window popup fallback.
- Native Safari pinning is deferred.
- Intel macOS runtime validation remains outstanding.
- Unsaved drafts may be lost during unexpected disconnection.
- Diagnostic exports do not provide exhaustive troubleshooting data.
- Independent security assessment remains outstanding.

See docs/security-validation-v0.10.md for validation scope.


## v0.9.0 - 2026-12-02

### Added
- Always-on-top Input Window using Document Picture-in-Picture.
- Standard popup fallback when pinned mode is unavailable.
- Inline searchable tag and timezone suggestions.
- Nine additional frontend regression tests.
- Official neon-green hourglass and heartbeat branding.
- Embedded Windows executable icon.
- Local browser favicon and application header branding.
- Branding for the pinned Input Window.
- Windows and macOS icon assets for distribution.

### Improved
- Firefox authentication compatibility.
- Cross-browser pinned-window initialization.
- Input Window lifecycle and session cleanup.

### Security
- Retained strict Host and Origin validation.
- Retained Bearer authentication and single-use launch credentials.
- Restricted pinned-document Content Security Policy.
- Preserved the 60-minute inactivity timeout.
- No additional application dependencies.

### Validation
- 361 frontend automated tests passed.
- All 12 backend packages passed.
- 90 manual browser acceptance checks passed.
- Seven session expiration and PIN recovery checks passed.
- Go vet, govulncheck, go mod verify and Git validation passed.


All notable changes to DFIR-Timeline will be documented
in this file.

This project intends to follow Semantic Versioning and
the Keep a Changelog format.

## [0.8.0] - 2026-12-01

### Changed

- Reduced application header spacing.
- Collapsed investigation details by default.
- Simplified event creation around the Input Window.
- Hid standalone Input navigation.
- Collapsed the Analyst event editor.
- Preserved unsaved event draft visibility.
- Collapsed advanced timeline filters.
- Removed Presenter event counter.
- Added responsive two-column Presenter layout.
- Added Presenter field labels.

### Security and validation

- Completed dependency security checks.
- Completed Windows race detector testing.
- Passed all 352 frontend tests.
- Passed all 12 backend package tests.
- Completed dynamic network testing.
- Documented security validation and known limitations.

## [Unreleased]

Future enhancements will be evaluated after v0.11.2.

## [0.7.0] - PDF Timeline Export

### Added

- Offline PDF generation directly from Presenter view.
- Investigation title, case number and investigator attribution.
- Chronological event ordering and display timezone normalization.
- Event descriptions, evidence sources and tags.
- Evidence attachment filenames and URL references.
- Embedded Noto Sans fonts.
- Multi-page reports with page numbering.
- Sensitive investigation material footer.

### Security

- Authenticated PDF export endpoint.
- Exact origin validation and explicit export confirmation.
- Investigation and timeline version validation.
- Consistent export snapshot captured under the storage lock.
- Session revalidation before releasing PDF data.
- Single concurrent PDF generation operation.
- PDF rendering and response deadlines.
- Server-generated download filenames and no-store responses.
- PDF export does not modify saved investigation data.

### Known Limitations

- Events hidden from presentation are excluded.
- Temporary interface filters do not restrict PDF exports.
- Evidence files are referenced rather than embedded.
- Exported PDFs are not encrypted or digitally signed.
- PDF export is a timeline summary, not a full forensic report.
- Exported files must be protected by the investigator.

## [0.5.0-dev] - Evidence Management

### Added

- Local evidence attachment storage.
- SHA-256 hashing and integrity verification.
- Evidence attachment management in Analyst and Quick Input.
- Evidence references in Presenter View.
- Native file opening and folder navigation.
- Persistent HTTP and HTTPS evidence references.
- Optional descriptive URL labels.
- Automatic navigation to the event editing area.

### Security

- Validated evidence filenames and relative paths.
- Restricted direct opening of unsafe file extensions.
- Verified file identity retained through native launch requests.
- Individual attachment limit of 100 MiB.
- Cumulative upload limit of 250 MiB.
- Maximum 20 attachments and 20 URL references per event.
- Randomized temporary upload staging.
- Concurrent upload rejection.
- Session revalidation following upload staging.
- Authorized final persistence synchronized against session revocation.
- Rejection of unsafe URL schemes, credentials and ambiguous authorities.

### Validation

- Nine backend packages passing.
- 346 frontend automated tests passing.
- Go vet passing.
- Go race detector passing for three core packages.
- Streamed upload boundary tests passing.
- Evidence tampering and missing-file tests passing.
- Unauthorized access and session revocation tests passing.
- Upload concurrency and normal staging cleanup tests passing.
- Historical v0.3 and v0.4 fixture compatibility passing.
- Windows executable startup and loopback socket inspection successful.

### Known Limitations

- Native evidence opening remains path-based.
- Extension restrictions do not establish file safety.
- Abnormal termination may leave temporary evidence files.
- Evidence storage is not encrypted or immutable.
- External URL opening may generate browser network activity.
- Comprehensive dynamic network validation deferred to v0.8.
- Dedicated Analyst and Presenter evidence test coverage remains incomplete.
- Live HTTP deadline enforcement requires further validation.
- Historical compatibility testing covers representative fixtures.

See docs/v0.5-milestone.md for implementation details.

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
