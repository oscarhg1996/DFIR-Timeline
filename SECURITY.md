# Security Policy

## Project Status

DFIR-Timeline v0.11.0 is an early-access release with internal functional and security validation. It has not undergone independent security assessment or enterprise production certification.

## Security Principles

DFIR-Timeline is designed around the following principles:

- Offline-first operation.
- Minimal runtime dependencies.
- Least privilege.
- Loopback-only application communication.
- Secure handling of untrusted input.
- Protection of investigation data.
- Preservation of evidence integrity.
- Continuous security testing.
- Transparent disclosure of known limitations.

## Supported Versions

Version 0.11.0 is the current early-access release. No enterprise production support or security update SLA is provided.

Security findings will be evaluated against the current release. Previous development milestones are not maintained.

## Reporting a Vulnerability

Security vulnerabilities should be reported privately through the repository's GitHub private vulnerability reporting feature once enabled.

Please do not publicly disclose sensitive vulnerability details before appropriate review.

Reports should include, where applicable:

- Affected application version.
- Vulnerability description.
- Reproduction steps.
- Expected and observed behavior.
- Potential security impact.
- Relevant supporting evidence.

Do not include confidential organizational information, credentials, or actual investigation data.

## Security Validation

The project's validation process includes:

- Manual source-code review.
- Automated unit and integration testing.
- Static security analysis.
- Dependency vulnerability scanning.
- Local HTTP application security testing.
- Dynamic process and network analysis.
- Cross-platform validation.
- Release integrity verification.

Additional details are documented in:

- docs/threat-model.md
- docs/testing.md
- docs/architecture.md

## Security Limitations

DFIR-Timeline does not claim to provide protection against a fully compromised operating system or privileged local attacker.

Evidence integrity verification does not independently establish chain of custody.

Users remain responsible for appropriate workstation security, encryption, access controls and organizational data-handling requirements.

No software can be guaranteed free of vulnerabilities.
## Application Authentication Limitations

The application uses a local investigator profile,
automatic startup authentication and PIN-based session
recovery.

The application PIN is a workspace privacy mechanism.

It does not provide:

- Encryption of investigation data.
- Enterprise identity verification.
- Protection against privileged local processes.
- Strong resistance to PIN guessing.
- Protection against direct access to files by users
  with sufficient operating-system permissions.

Restarting the application intentionally establishes
a new startup authentication session.

Platform-specific filesystem hardening, independent
security assessment and complete cross-platform
validation remain outstanding.

See docs/foundation-v0.1.md for the implemented security
controls, validation baseline and residual risks.


## Evidence Management Limitations

Evidence attachments are local copies of submitted file
contents. SHA-256 verification detects content differences
relative to recorded attachment metadata.

The application does not guarantee:

- Immutable evidence storage.
- Cryptographically authenticated chain of custody.
- Preservation of filesystem metadata or alternate data streams.
- Encryption of stored evidence.
- Protection against privileged local filesystem modification.
- Safe execution or rendering of untrusted files.
- Elimination of filesystem races during native file opening.

Native evidence opening uses operating-system file associations.
File extensions are restricted, but permitted files may still
contain malicious content.

Temporary upload files are cleaned during normal request
completion and handled failures. Abnormal process termination
may leave temporary evidence on disk.

Explicit URL opening can initiate external browser connections.
The application does not automatically retrieve URL contents.

Loopback-only listening has been observed on Windows.
Dynamic Windows network validation was performed during v0.8.
Equivalent comprehensive validation across all macOS
configurations remains outstanding.


## Application Diagnostics

Diagnostic records are stored locally and use an approved set of
structured event codes and metadata fields.

The diagnostic logger is designed not to record:

- Credentials, PINs or session tokens.
- Investigator names or investigation identifiers.
- Investigation descriptions or evidence contents.
- Request bodies or raw application error messages.
- User-specific filesystem paths.

Diagnostic exports require explicit investigator authorization.

No diagnostic records are automatically uploaded. Investigators
should review exported archives before voluntarily sharing them.

Diagnostic coverage is intentionally limited. Missing, malformed
or unavailable diagnostic records may prevent useful troubleshooting.

## Release Integrity

Release artifacts should be obtained from the repository's
official GitHub Releases page.

Verify downloaded archive SHA-256 checksums before use.
Checksums establish consistency with the published manifest;
they are not equivalent to trusted publisher code signing.

Distribution signing status is documented in the release notes.

## v0.10 Validation

See docs/security-validation-v0.10.md for internal validation
results, credential scanning scope and residual risks.


## Threat Hunting Security Considerations

Threat Hunting records and evidence are stored locally in the
investigator-approved storage directory.

Evidence attachments are treated as untrusted files. The application
records SHA-256 hashes and verifies stored evidence before download.
Investigators should handle downloaded files using appropriate
forensic procedures.

The local audit history supports investigation documentation and
revision recovery. It is not an immutable or cryptographically
tamper-proof chain-of-custody system.

External AI intelligence extraction is optional. Do not submit
confidential investigation data, credentials or restricted evidence
to external AI services without appropriate authorization.

Imported intelligence and externally executed hunting queries
require independent investigator validation.
