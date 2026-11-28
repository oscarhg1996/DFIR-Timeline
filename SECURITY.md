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