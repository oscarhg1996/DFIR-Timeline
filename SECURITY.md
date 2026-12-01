# Security Policy

## Project Status

DFIR-Timeline is currently under development and has not yet been validated for operational or production use.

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

No production-supported versions are currently available.

Supported versions will be documented following the first validated public release.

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

The project intends to use:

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

The v0.1 application uses a local investigator profile,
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
Comprehensive dynamic network validation remains outstanding
and is deferred to the v0.8 security validation milestone.
