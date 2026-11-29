# DFIR-Timeline — Testing Strategy

**Document version:** 0.1.0
**Status:** Draft

## 1. Purpose

This document establishes the testing methodology, quality requirements, security validation procedures and release acceptance criteria for DFIR-Timeline.

The objective is to produce a reliable, secure, maintainable and usable application supported by reproducible test results.

Successful compilation alone shall not establish application correctness or release readiness.

## 2. Testing Principles

- Testing shall occur throughout development.
- Security controls shall be tested when implemented.
- Critical application functionality shall receive automated testing.
- Expected behavior, invalid inputs and failure conditions shall be tested.
- Test results shall be reproducible.
- Known limitations shall be documented.
- Operational investigation data shall not be used in development or public testing.
- AI-generated code and tests shall receive human review.
- Test failures shall not be concealed or suppressed without documented justification.

## 3. Testing Categories

### 3.1 Unit Testing

Unit tests shall validate individual application components independently.

Areas of coverage include:

- Input validation.
- Timestamp parsing.
- Time-zone conversion.
- Chronological sorting.
- Duration calculations.
- Incident metadata validation.
- Event identifiers.
- JSON serialization.
- Evidence hashing.
- File path validation.
- Authorization logic.
- Revision and conflict detection.

Go unit tests shall normally reside alongside the source files being tested.

### 3.2 Integration Testing

Integration tests shall validate interactions between application components.

Areas of coverage include:

- Browser-to-backend requests.
- HTTP request validation.
- Incident creation and persistence.
- Event creation and modification.
- Automatic saving.
- Evidence attachment and retrieval.
- Cross-window synchronization.
- Session authorization.
- Storage recovery.
- Presentation data retrieval.

Integration tests shall use isolated temporary directories and synthetic incident data.

### 3.3 Functional Testing

Functional testing shall validate implemented application requirements.

Testing shall include:

- Application startup and shutdown.
- Incident creation and reopening.
- Event creation, editing and deletion.
- Chronological ordering.
- Time-zone selection.
- Custom event titles.
- Custom fields and tags.
- Evidence attachments.
- MITRE ATT&CK mappings.
- Timeline filtering.
- Presentation navigation.
- PDF reporting.

Each applicable functional requirement shall have corresponding test coverage or documented manual validation.

### 3.4 Usability Testing

Usability testing shall evaluate the application from an incident responder's perspective.

Quick Input View:

- Compact window behavior.
- Rapid event entry.
- Minimal required fields.
- Remembered input preferences.
- Evidence attachment workflow.
- Clear save confirmation.
- Preservation of input following save failures.

Analyst View:

- Event creation and editing.
- Clear horizontal timeline.
- Time-zone management.
- Date range filtering.
- Evidence review.
- Selection of significant events.
- Synchronization with Quick Input.

Presenter View:

- Readable event titles.
- Clear chronological ordering.
- Previous and next navigation.
- Keyboard navigation.
- Full-screen behavior.
- Supporting evidence visibility.
- Absence of editing controls.
- Accurate report output.

Usability testing should eventually include feedback from individuals other than the primary developer.

### 3.5 Security Testing

Security tests shall validate the mitigations documented in the application threat model.

Testing shall include:

- Unauthorized HTTP requests.
- Unexpected Host and Origin headers.
- Cross-site request forgery.
- DNS rebinding protections.
- Cross-site scripting.
- Path traversal.
- Symbolic links and filesystem redirection.
- Malicious attachment handling.
- Unsafe URL schemes.
- Oversized requests.
- Malformed JSON.
- Session authorization.
- Presenter authorization restrictions.
- Concurrent modification attempts.
- Unintended external network communication.

Security testing shall be performed exclusively against authorized test environments.

### 3.6 Dynamic Analysis

Compiled application behavior shall be evaluated using independent monitoring tools.

Monitoring shall include:

- Process creation.
- Child processes.
- Loaded modules.
- Filesystem activity.
- Registry activity on Windows.
- Network connections.
- DNS requests.
- Persistent configuration changes.
- Unexpected application behavior.

Dynamic analysis shall compare observed behavior against documented application architecture.

Unexpected behavior shall be investigated before release.

### 3.7 Regression Testing

Existing tests shall be rerun when application components change.

Resolved defects should receive regression tests where practical.

A previously resolved defect shall not be considered permanently addressed without continued validation.

## 4. Test Environments

### 4.1 Development Environment

Primary development platform:

- Windows AMD64.
- Go toolchain.
- Visual Studio Code.
- Git.

Development testing shall use synthetic incident data.

### 4.2 Isolated Security Testing Environment

A dedicated virtual machine should be used for dynamic analysis and security testing.

The environment should support:

- Virtual machine snapshots.
- Controlled network connectivity.
- Filesystem monitoring.
- Process monitoring.
- Network packet capture.
- Repeatable test execution.

Real organizational investigation data shall not be introduced into the test environment.

### 4.3 Platform Validation

Primary supported platforms:

- Windows AMD64.
- macOS ARM64.
- macOS AMD64, subject to available testing hardware.

Linux support remains subject to future validation.

Successful cross-compilation shall not establish that an application has been functionally tested on the target operating system.

## 5. Testing Tools

### 5.1 Go Development Tools

- go test — automated tests.
- go test -race — race condition detection on supported platforms.
- go vet — suspicious code constructs.
- Go fuzz testing — malformed and unexpected inputs.
- go test coverage — test coverage measurement.
- govulncheck — known Go vulnerability detection.
- staticcheck — code quality and correctness.
- gosec — static security analysis.

### 5.2 Web Application Security

- OWASP ZAP.
- Browser developer tools.
- Manual HTTP request testing.

### 5.3 Dynamic Analysis

- Process Monitor.
- Process Explorer.
- Sysmon.
- Wireshark.
- TCPView.

Microsoft Defender for Endpoint telemetry may supplement validation on authorized systems.

### 5.4 Repository and Build Security

- GitHub Actions.
- GitHub CodeQL.
- Dependency inventory.
- Secret scanning.
- Release checksum verification.
- Platform-specific signature verification.

Tool availability and configuration shall be reviewed before adoption.

Development and security testing tools shall not become application runtime dependencies without explicit approval.

## 6. Core Test Scenarios

### TS-001 — False-Positive Investigation

Create an incident containing legitimate activity that triggered a security alert.

Validate:

- Event creation.
- Chronological ordering.
- Supporting evidence.
- Investigation findings.
- Analyst-defined disposition.
- Executive presentation.

### TS-002 — Phishing True Positive

Create a synthetic phishing incident containing:

- Email received.
- Malicious link clicked.
- Alert triggered.
- Account disabled.
- Sessions revoked.
- Device contained.

Validate event ordering, evidence references, presentation navigation and PDF reporting.

### TS-003 — Complex Security Incident

Create a synthetic investigation containing multiple endpoints, identities, security alerts, findings and response activities.

Validate filtering, timeline navigation and presentation selection.

### TS-004 — Timestamp Normalization

Test:

- UTC timestamps.
- Multiple international time zones.
- Daylight saving transitions.
- Ambiguous local timestamps.
- Nonexistent local timestamps.
- Date boundaries.
- Identical timestamps.
- Subsecond precision.
- Duration-based events.

Verify normalized UTC values against independently established expected results.

### TS-005 — Cross-Window Synchronization

Open Quick Input, Analyst and Presenter views.

Validate:

- Newly created events become available in the Analyst View.
- Concurrent event creation does not lose records.
- Stale edits cannot silently overwrite newer changes.
- Failed submissions preserve input.
- Presenter navigation does not modify incident records.

### TS-006 — Automatic Saving and Recovery

Test:

- Normal application shutdown.
- Unexpected process termination.
- Interrupted writes.
- Storage permission failures.
- Disk exhaustion.
- Malformed incident files.
- Recovery from a previous valid version.

Verify that unsuccessful saves are never reported as successful.

### TS-007 — Evidence Integrity

Import synthetic evidence files.

Validate:

- SHA-256 calculation.
- Original filename preservation.
- Evidence metadata.
- Multiple attachments per event.
- Integrity verification.
- Detection of modified evidence.
- Preservation of original source files.

### TS-008 — Malicious Input and Attachments

Test:

- HTML and JavaScript strings.
- Unsafe filenames.
- Path traversal inputs.
- Unsupported active content.
- Malformed images.
- Oversized attachments.
- Malformed incident JSON.
- Unsafe URL schemes.

Verify that invalid input is safely handled and does not cause unauthorized execution, access or disclosure.

### TS-009 — Offline Operation

Perform normal application workflows with external network access blocked.

Validate:

- Application startup.
- Incident creation.
- Event management.
- Time-zone conversion.
- Evidence attachments.
- Timeline presentation.
- PDF export.

Monitor application-controlled network activity.

Distinguish unrelated browser and operating system traffic from application-generated requests.

### TS-010 — Performance and Scalability

Evaluate synthetic incidents containing:

- 10 events.
- 100 events.
- 1,000 events.
- 10,000 events.

Measure:

- Application startup time.
- Event submission latency.
- Save duration.
- Timeline rendering time.
- Memory consumption.
- CPU utilization.
- Presentation navigation responsiveness.

Performance targets shall be established after collecting baseline measurements.

These event counts are proposed testing workloads, not guaranteed supported capacities.

### TS-011 — Report Accuracy

Generate reports using different incident configurations.

Validate:

- Event ordering.
- Selected time zone.
- Event titles and descriptions.
- Significant event selection.
- Evidence inclusion and exclusion.
- Incident disposition.
- Page layout.
- Long text and multi-page behavior.

Verify that reports do not unintentionally disclose excluded investigation information.

### TS-012 — Release Validation

Test platform-specific release artifacts.

Validate:

- Executable startup.
- Embedded frontend resources.
- Offline functionality.
- Operation without a separately installed Go runtime.
- Operation without administrator privileges.
- Release version information.
- SHA-256 checksums.
- Code signatures, where applicable.
- Clean workstation compatibility.

## 7. Test Documentation

Each significant test record should include:

- Test identifier.
- Requirement or threat-model reference.
- Application version.
- Git commit identifier.
- Test environment.
- Test date.
- Test procedure.
- Expected result.
- Actual result.
- Pass, fail or blocked status.
- Supporting evidence.
- Identified defects.

Security findings shall additionally include severity, affected components and remediation status.

## 8. Quality Gates

### 8.1 Feature Acceptance

A feature shall not be considered complete until:

- Its requirements are understood.
- Applicable security risks are reviewed.
- Source code is reviewed.
- Relevant automated tests pass.
- Relevant manual tests pass.
- Known limitations are documented.

### 8.2 Commit Acceptance

Before committing application changes:

- Review staged files.
- Confirm no operational investigation data is included.
- Format Go source code.
- Run applicable automated tests.
- Run applicable static analysis.
- Resolve or document identified findings.

### 8.3 Public Release Acceptance

Before publishing a validated public release:

- All required functional tests shall pass.
- Critical security controls shall be explicitly tested.
- No unresolved critical or high-severity security findings shall remain.
- Remaining findings shall be reviewed and documented.
- Automatic saving and recovery shall be validated.
- Timestamp accuracy shall be validated.
- Evidence integrity shall be validated.
- Offline operation shall be validated.
- Supported platforms shall receive functional testing.
- Release binaries shall be checksummed and signed according to the release policy.
- Documentation shall accurately reflect implemented functionality.
- Independent human code review shall be completed.

A target of at least 80 percent automated test coverage shall apply to core application logic.

Coverage measurements shall not replace critical-path testing or security review.

## 9. Defect Management

Identified defects shall be tracked through GitHub Issues or an appropriate private security reporting mechanism.

Defect records should include:

- Description.
- Reproduction steps.
- Affected version.
- Expected and actual behavior.
- Severity or priority.
- Remediation status.
- Regression test reference, where applicable.

Sensitive vulnerability details shall not be publicly disclosed before appropriate review and remediation.

## 10. Testing Limitations

Testing cannot guarantee the absence of all software vulnerabilities.

Automated scanning does not replace manual code review.

Successful testing on one operating system does not establish equivalent behavior on another operating system.

Evidence hashing does not independently establish chain of custody.

Absence of observed external connections applies only to the monitored test scenarios and environment.

All test results shall be reported accurately.

## 11. Testing Strategy Maintenance

This document shall be updated when:

- New application functionality is introduced.
- New threat scenarios are identified.
- Dependencies are introduced.
- Supported platforms change.
- Storage or evidence formats change.
- Significant defects are discovered.
- Public releases are prepared.

All testing requirements remain pending until their associated tests have been implemented and executed.
## 12. Foundation Validation Baseline

The v0.1 foundation has received automated Go and JavaScript
testing and manual Windows development validation.

Frontend testing uses the Node.js built-in test runner and
simulated browser interfaces.

Development-only tooling is not an application runtime
dependency.

Network listener tests shall not bind wildcard or non-loopback
addresses without explicit approval.

Testing shall not require firewall exceptions or administrator
privileges during normal development workflows.

Temporary build overlays may be used to test shortened
session timeouts without changing production source code.

See foundation-v0.1.md for recorded validation results
and outstanding limitations.
