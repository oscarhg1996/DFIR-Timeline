# DFIR-Timeline

![DFIR Timeline logo](assets/branding/logo.png)

An offline-first digital forensics and incident response timeline
application designed to support real-time investigation documentation,
chronological event reconstruction and executive-level incident presentations.

## Project Status

**Current release: v0.11.2 - Early Access**

### New in v0.11.2: Quick Hunt Input Improvements

- Restored category, platform and query language suggestions in the floating input window.
- Added inline suggestion menus with filtering and custom value support.
- Organized activity fields into four collapsible sections.
- Improved dark-theme consistency for timezone, status and disposition controls.
- Preserved activity values when sections are collapsed.
- Added six automated regression tests for the updated workflow.

### New in v0.11.1: Threat Hunting Quick Input

- Floating activity input window consistent with Incident Response.
- Always-on-top input in supported browsers.
- Standard popup fallback when pinned mode is unavailable.
- Shared activity fields and validation.
- Automatic workspace updates after confirmed saves.
- Active hunt binding, draft protection and session cleanup.
- Existing activity editing and evidence management remain available.

### New in v0.11.0: Threat Hunting

DFIR-Timeline now includes a dedicated offline-first Threat
Hunting workspace alongside the existing Incident Response
workspace.

- Import and merge structured threat intelligence.
- Organize IOCs, IOAs, MITRE ATT&CK techniques and sources.
- Search, group and copy indicators for external hunting queries.
- Create and edit hunting activities across telemetry categories.
- Document queries, findings, dispositions and visibility gaps.
- Enter activity timestamps using timezone-aware controls.
- Attach supporting evidence with SHA-256 verification.
- Present investigation findings and interactive intelligence details.
- Export executive and technical PDF reports.
- Review audit history and restore historical revisions.

Threat hunting queries are executed outside the application.
Investigators remain responsible for evaluating intelligence,
correlating findings and determining investigation conclusions.

An optional external AI intelligence extraction skill is included
in [skills/threat-intelligence](skills/threat-intelligence/README.md).
The application itself does not require an AI service or automatically
retrieve threat intelligence URLs.


DFIR-Timeline is a standalone, locally operated application for
incident responders, forensic investigators and security analysts.

Windows x64 and Apple Silicon macOS have undergone functional and
security validation. Intel macOS builds are available subject to
runtime validation.

This project has not undergone an independent security assessment
and is not certified for enterprise production use.

## Key Features

### Investigation Management

- Local investigation creation and management.
- Investigator profiles and PIN-based session recovery.
- Configurable investigation storage and display timezone.
- Automatic metadata saving and revision management.
- Recovery from retained revision snapshots.

### Timeline Management

- Manual event creation, editing and deletion.
- Immediate persistence of submitted events.
- Preservation of original source timestamps.
- Timezone normalization and chronological sorting.
- Lightweight event change audit log.
- Persistent custom tags and categorization.
- MITRE ATT&CK technique mapping.
- Optimistic revision and version-token validation.

### Interactive Timeline Views

- Compact Quick Input Window for rapid event documentation.
- Always-on-top Input Window where supported.
- Standard browser popup fallback.
- Analyst timeline with search and visibility filtering.
- Configurable presentation marker colors.
- Horizontal chronological Presenter timeline.
- Fullscreen presentation and navigation.
- Reversible event visibility controls.

### Evidence Management

- Multiple local evidence attachments per event.
- Investigation-specific evidence storage.
- SHA-256 evidence integrity verification.
- URL references with optional descriptive labels.
- Explicit confirmation before opening external URLs.
- Native evidence opening on Windows and macOS.
- Restricted direct opening of potentially unsafe file types.
- Historical attachment retention following event edits.
- Authenticated, bounded and serialized evidence uploads.

### Reporting

- Offline PDF timeline generation.
- Chronological presentation of visible events.
- Investigation and investigator attribution.
- Evidence filenames and URL references.
- Embedded fonts and multi-page reporting.
- No external reporting services.

### Application Diagnostics

- Local structured diagnostic records.
- Bounded diagnostic log rotation.
- Application lifecycle and selected failure event logging.
- Explicitly authorized diagnostic ZIP export.
- No automatic diagnostic uploads.

## Getting Started

Download the appropriate distribution from the repository's
GitHub Releases page.

### Windows

1. Download and extract the Windows x64 distribution.
2. Verify the archive SHA-256 checksum against the release manifest.
3. Run the DFIR-Timeline executable.
4. Complete the investigator profile setup.
5. Create or open an investigation.

### macOS

1. Download the distribution appropriate for your processor.
2. Verify the archive SHA-256 checksum against the release manifest.
3. Extract the application bundle.
4. Open the application and complete investigator profile setup.

Distribution signing status and any platform-specific launch
instructions are documented in the release notes.

Do not disable operating-system security protections globally
to run this application.

### Using DFIR-Timeline

1. Create an investigation.
2. Select the investigation display timezone.
3. Open the Input Window to document events.
4. Enter each event's original source timestamp and timezone.
5. Add descriptions, tags, classifications and supporting evidence.
6. Submit the event to save it locally.
7. Review the chronological timeline in Analyst view.
8. Use Presenter view or export a PDF timeline when needed.

Use the application's Exit control to shut down the local server.

## Supported Platforms

| Platform | Architecture | Validation |
| --- | --- | --- |
| Windows | x64 | Runtime tested |
| macOS | Apple Silicon ARM64 | Runtime tested |
| macOS | Intel x64 | Compilation tested only |
| Linux | Not distributed | Future consideration |

### Browser Compatibility

Chrome, Edge and Firefox have undergone Windows acceptance testing.
Chrome and Safari have also undergone Apple Silicon macOS testing.

Always-on-top behavior depends on browser and operating-system
capabilities. A standard popup is used when pinned mode is unavailable.

Safari supports ordinary Input Window operation, including evidence
attachments, but native always-on-top pinning is deferred.

Browser behavior may vary between versions and platforms.

## Local Storage

The default investigation storage directories are:

- Windows: `C:\DFIR-Timeline\Incidents`
- macOS: `~/DFIR-Timeline/Incidents`

Custom storage locations can be selected through application settings.

Application configuration, investigator profiles and diagnostic
records are stored separately in the operating system's user
configuration location.

Investigators are responsible for protecting and backing up their
local data. Investigation storage is not encrypted by the application.

## Security and Privacy

DFIR-Timeline is designed around local operation and minimal
runtime dependencies.

- No telemetry or analytics.
- No automatic diagnostic uploads.
- No cloud storage or external API integrations.
- Loopback-only HTTP application listener.
- Authenticated application sessions.
- Host and Origin validation.
- Request validation and bounded uploads.
- Cryptographically generated session credentials.
- Local evidence integrity verification.
- Structured diagnostic records with restricted event fields.

The application PIN is a workspace privacy mechanism, not a
replacement for operating-system authentication or disk encryption.

Opening external evidence URLs or files may invoke other applications
that perform network activity.

## Validation

The v0.10 development validation included:

- 389 automated frontend tests.
- All 13 backend packages passing.
- Windows race detector passing for all 13 packages.
- Seven native macOS storage security tests passing.
- Ten corrected Safari acceptance checks passing.
- Go static analysis and dependency integrity verification.
- No vulnerabilities reported by the executed govulncheck scan.
- Source and reachable Git history credential scanning.
- Targeted privacy inspection of three release candidate binaries.
- Branding metadata and embedded resource inventory review.

No confirmed credential exposure was identified during these checks.
These results do not guarantee that every vulnerability or secret
has been discovered.

See [v0.10 security validation](docs/security-validation-v0.10.md)
and [Security Policy](SECURITY.md) for validation scope and limitations.

## Known Limitations

- Native Safari always-on-top pinning is not implemented.
- Intel macOS runtime compatibility has not been validated.
- Unsaved Input Window drafts may be lost during disconnection.
- Large Safari evidence batches may require additional browser memory.
- Evidence storage is not immutable or encrypted by the application.
- SHA-256 verification does not independently establish chain of custody.
- File extension restrictions do not guarantee safe file contents.
- Exported PDFs are not encrypted or digitally signed.
- Diagnostic coverage does not include every possible application failure.
- No enterprise identity integration or centralized management.
- No independent security assessment has been completed.

## Technology Stack

- Go application backend.
- HTML, CSS and JavaScript frontend.
- JSON investigation records.
- Local filesystem evidence and configuration storage.
- Embedded browser resources, reporting fonts and time-zone data.

## Development History

- v0.1.0 - Application foundation.
- v0.2.0 - Investigation storage and automatic saving.
- v0.3.0 - Event management and timezone normalization.
- v0.4.0 - Interactive timeline visualization.
- v0.5.0 - Evidence management.
- v0.6.0 - Investigation enhancements.
- v0.7.0 - Executive reporting and PDF export.
- v0.8.0 - Security hardening and validation.
- v0.9.0 - Pinned Input Window and branding.
- v0.11.2 - Quick Hunt Input dropdown corrections and collapsible activity layout.
- v0.11.1 - Floating Threat Hunting Quick Input and workflow consistency improvements.
- v0.11.0 - Threat Hunting workspace, intelligence management, evidence, reporting and historical recovery.
- v0.10.0 - Diagnostics, macOS compatibility and early-access distribution.

See [CHANGELOG.md](CHANGELOG.md) for additional implementation history.

## Future Enhancements

Potential future improvements include:

- Browser-independent native floating Input Window.
- Additional cross-platform validation.
- Investigation archive import and export.
- Distribution signing improvements.
- Additional reliability and filesystem hardening.

Future enhancements are not required for the v0.10 release.

## Disclaimer

DFIR-Timeline is early-access open-source software.
Investigators must independently validate its suitability for their
environment, forensic requirements and data-handling obligations.

Use appropriate workstation protections, backups, encryption and
evidence preservation procedures.

## License

Licensed under the Apache License, Version 2.0.

See [LICENSE](LICENSE) for details.
