# DFIR-Timeline — Threat Model

**Document version:** 0.1.0
**Status:** Draft
**Methodology:** STRIDE

## 1. Purpose

This document identifies potential security threats affecting DFIR-Timeline and establishes security requirements, proposed mitigations and validation criteria.

Threat modeling shall continue throughout the application development lifecycle.

Documented mitigations shall not be considered effective until implemented and tested.

## 2. Scope

The threat model covers:

- Compiled Go executable.
- Local HTTP server.
- Quick Input View.
- Analyst View.
- Presenter View.
- Browser-to-backend communication.
- Incident storage.
- Automatic saving and recovery.
- Evidence imports and previews.
- Timestamp normalization.
- Presentation and report generation.
- Build and distribution processes.

## 3. Protected Assets

The application shall protect:

- Incident metadata.
- Investigation event records.
- Original and normalized timestamps.
- Evidence attachments.
- Evidence integrity hashes.
- Investigation findings.
- Custom fields and annotations.
- Source references.
- Generated reports.
- Application configuration.
- Session authorization material.
- Source code and release artifacts.
- Code-signing credentials.

## 4. Security Assumptions

- The application operates on a local workstation.
- The workstation operating system and browser are maintained and supported.
- The application operates without administrator privileges.
- Imported files and incident records may contain malicious content.
- Local HTTP requests cannot automatically be trusted.
- Other browser tabs may contain malicious websites.
- Multiple application windows may submit concurrent requests.
- Operational investigation data shall not enter the source-code repository.

A fully compromised operating system or privileged malicious process is outside the application's primary defensive boundary.

The application shall not claim to provide protection against an attacker who already has unrestricted control of the workstation.

## 5. Trust Boundaries

### TB-001 — Browser to HTTP Server

All requests originating from the browser shall be treated as untrusted until appropriate validation and authorization are completed.

### TB-002 — Application to Filesystem

Filesystem access shall be restricted to explicitly authorized application data and user-approved evidence operations.

### TB-003 — Evidence Import

Imported evidence shall be treated as untrusted regardless of its filename, extension or source.

### TB-004 — Incident Data to Presentation

Event descriptions, annotations, metadata and custom fields shall not be interpreted as executable content.

### TB-005 — Concurrent Application Views

Requests originating from different application windows shall not be allowed to silently overwrite newer investigation data.

### TB-006 — Build and Distribution

Source code, dependencies, build environments and distributed executables shall be protected against unauthorized modification.

## 6. STRIDE Threat Register

### TM-001 — Unauthorized Local HTTP Access

**Category:** Spoofing
**Initial priority:** High

Threat:

An unauthorized website or local process attempts to interact with the application HTTP server.

Proposed mitigations:

- Bind exclusively to 127.0.0.1.
- Use cryptographically generated session authorization material.
- Validate authorization for protected requests.
- Reject unexpected Host headers.
- Validate Origin headers where appropriate.
- Avoid unrestricted cross-origin access.

Validation:

- Submit unauthorized requests.
- Attempt access through unexpected Host headers.
- Attempt access from another network interface.
- Verify rejection of unauthorized operations.

### TM-002 — Cross-Site Request Forgery

**Category:** Tampering
**Initial priority:** High

Threat:

A malicious website attempts to create, modify or delete incident records through the local HTTP service.

Proposed mitigations:

- Require session-specific authorization.
- Protect state-changing requests against CSRF.
- Enforce appropriate HTTP methods and content types.
- Prevent state-changing operations through GET requests.

Validation:

- Submit cross-origin state-changing requests.
- Submit requests without required authorization.
- Verify that rejected requests do not modify incident data.

### TM-003 — DNS Rebinding

**Category:** Spoofing, Information Disclosure
**Initial priority:** High

Threat:

A malicious website attempts to bypass browser origin restrictions by resolving its hostname to the local HTTP service.

Proposed mitigations:

- Enforce an explicit Host allowlist.
- Validate applicable Origin headers.
- Require authorization independently of network location.

Validation:

- Submit requests containing attacker-controlled Host values.
- Verify rejection of unexpected hosts and origins.

### TM-004 — Cross-Site Scripting

**Category:** Tampering, Information Disclosure
**Initial priority:** High

Threat:

Malicious event descriptions, tags, custom fields or imported incident records are interpreted as executable browser content.

Proposed mitigations:

- Render untrusted content using safe text operations.
- Avoid inserting untrusted content through innerHTML.
- Apply a restrictive Content Security Policy.
- Prohibit dynamic execution of untrusted JavaScript.
- Validate imported incident structures.

Validation:

- Test malicious HTML and JavaScript strings across all input fields.
- Verify safe rendering in all three views.
- Test report generation using malicious input.

### TM-005 — Path Traversal and Arbitrary File Access

**Category:** Information Disclosure, Elevation of Privilege
**Initial priority:** High

Threat:

An attacker manipulates file references or identifiers to access files outside authorized application directories.

Proposed mitigations:

- Use application-generated storage identifiers.
- Reject unsafe paths.
- Enforce filesystem containment.
- Address symbolic links, junctions and reparse points.
- Avoid exposing arbitrary filesystem read or write operations.

Validation:

- Test relative and absolute path traversal.
- Test symbolic link and junction abuse.
- Test Windows and macOS path-handling differences.
- Verify unauthorized files cannot be read or modified.

### TM-006 — Malicious Evidence Attachments

**Category:** Tampering, Elevation of Privilege
**Initial priority:** High

Threat:

An imported evidence file contains executable or otherwise malicious content.

Proposed mitigations:

- Never automatically execute evidence files.
- Restrict inline previews to explicitly supported image formats.
- Validate preview formats using file contents.
- Treat unsupported files as opaque attachments.
- Reject active HTML and SVG previews.
- Apply attachment size and image dimension limits.
- Prevent automatic external resource retrieval.

Validation:

- Import files with misleading extensions.
- Test malformed images.
- Test HTML and SVG attachments.
- Test oversized files and images.
- Verify that imported content does not execute automatically.

### TM-007 — Concurrent Modification and Data Loss

**Category:** Tampering, Denial of Service
**Initial priority:** High

Threat:

The Quick Input and Analyst views submit concurrent changes, causing investigation records to be overwritten or lost.

Proposed mitigations:

- Maintain authoritative backend state.
- Serialize persistent storage operations.
- Use revision information to identify stale modifications.
- Reject conflicting updates or require explicit resolution.
- Confirm successful persistence before clearing submitted input.

Validation:

- Submit simultaneous event creation requests.
- Submit conflicting edits from separate windows.
- Test duplicate submissions and retries.
- Verify no silent data loss.

### TM-008 — Storage Corruption

**Category:** Tampering, Denial of Service
**Initial priority:** High

Threat:

Unexpected application termination, disk exhaustion or failed filesystem operations corrupt incident data.

Proposed mitigations:

- Validate incident data before saving.
- Use controlled temporary file and replacement operations.
- Preserve previous valid incident versions.
- Report persistence failures.
- Implement recovery procedures.

Validation:

- Terminate the application during saving.
- Simulate storage permission failures.
- Simulate disk exhaustion.
- Test malformed incident files.
- Verify recovery on supported operating systems.

### TM-009 — Evidence Tampering

**Category:** Tampering
**Initial priority:** High

Threat:

An evidence file is modified after being attached to an incident.

Proposed mitigations:

- Calculate SHA-256 during evidence import.
- Preserve evidence metadata.
- Provide integrity verification.
- Report mismatches clearly.
- Never overwrite original source files.

Validation:

- Modify a stored evidence file.
- Verify that the application detects the hash mismatch.
- Verify that original source files remain unchanged.

Limitations:

Evidence hashes do not independently establish chain of custody or protect against an attacker capable of modifying both the evidence and its stored hash.

### TM-010 — Investigation Data Disclosure

**Category:** Information Disclosure
**Initial priority:** High

Threat:

Sensitive investigation data is unintentionally transmitted, published or exposed.

Proposed mitigations:

- Prohibit application-controlled external runtime requests.
- Store operational data outside the source-code repository.
- Restrict application data permissions.
- Avoid logging sensitive request contents.
- Prevent external resources from loading automatically.
- Minimize browser caching of sensitive records.
- Use synthetic data in development and testing.

Validation:

- Conduct network traffic analysis.
- Review filesystem and logging behavior.
- Review generated reports for unintended information disclosure.
- Scan repository contents for sensitive material.

### TM-011 — Resource Exhaustion

**Category:** Denial of Service
**Initial priority:** Medium

Threat:

Oversized requests, attachments or imported records exhaust memory, storage or processing resources.

Proposed mitigations:

- Apply HTTP request size limits.
- Apply attachment and image limits.
- Limit imported record sizes.
- Configure appropriate HTTP server timeouts.
- Handle resource exhaustion without silent data corruption.

Validation:

- Submit oversized HTTP requests.
- Import oversized files.
- Test large synthetic incidents.
- Observe memory and CPU utilization.

### TM-012 — Unauthorized or Unrecorded Changes

**Category:** Repudiation
**Initial priority:** Medium

Threat:

Changes to investigation records cannot be adequately reconstructed.

Proposed mitigations:

- Preserve event creation and modification timestamps.
- Maintain revision information.
- Evaluate an event modification history.
- Clearly distinguish original and corrected timestamps.

Validation:

- Create and modify events.
- Verify recorded modification information.
- Test timestamp correction behavior.

Limitations:

Local modification history is not inherently immutable or independently verifiable.

### TM-013 — Timestamp Integrity Failures

**Category:** Tampering
**Initial priority:** High

Threat:

Incorrect time-zone conversions, ambiguous timestamps or precision loss produce misleading forensic timelines.

Proposed mitigations:

- Preserve original source timestamps.
- Normalize timestamps to UTC.
- Use a maintained time-zone database.
- Explicitly resolve ambiguous and nonexistent local times.
- Preserve supported timestamp precision.
- Maintain deterministic event ordering.

Validation:

- Test multiple time zones.
- Test daylight saving transitions.
- Test midnight and date boundaries.
- Test identical and subsecond timestamps.
- Compare expected and actual chronological ordering.

### TM-014 — Presenter View Data Modification

**Category:** Tampering
**Initial priority:** Medium

Threat:

A presentation-specific interface or session performs unauthorized incident modifications.

Proposed mitigations:

- Define permitted operations for each application view.
- Enforce read-only presentation authorization in the backend.
- Prevent presentation navigation from modifying investigation records.

Validation:

- Attempt write operations using presentation-specific authorization.
- Navigate through events and verify incident records remain unchanged.

### TM-015 — Supply-Chain Compromise

**Category:** Tampering, Elevation of Privilege
**Initial priority:** High

Threat:

Compromised dependencies, build tools or release artifacts introduce malicious code into the application.

Proposed mitigations:

- Minimize runtime dependencies.
- Review and pin approved external dependencies.
- Maintain a supported Go toolchain.
- Conduct static security analysis.
- Protect source-code repository access.
- Document build procedures.
- Generate release checksums.
- Implement platform-specific code signing.

Validation:

- Review dependency inventory.
- Run vulnerability and static analysis tools.
- Verify release checksums and signatures.
- Conduct dynamic analysis of compiled executables.

### TM-016 — Unsafe External References

**Category:** Information Disclosure, Elevation of Privilege
**Initial priority:** High

Threat:

Evidence references cause unintended external connections or invoke unsafe URL handlers.

Proposed mitigations:

- Treat external references as passive data.
- Never automatically retrieve external content.
- Restrict permitted clickable URL schemes.
- Require explicit user interaction before opening external references.
- Prevent automatic navigation through untrusted links.

Validation:

- Test malicious URL schemes.
- Test external image and resource references.
- Verify that storing and displaying references causes no external network requests.

## 7. Security Testing Requirements

Security validation shall include:

- Manual source-code review.
- Go unit and integration tests.
- Go race detection where supported.
- Go fuzz testing.
- Static application security testing.
- Vulnerability scanning.
- Local HTTP application security testing.
- Network traffic analysis.
- Process and filesystem monitoring.
- Cross-platform validation.
- Failure and recovery testing.

## 8. Release Criteria

A validated public release shall require:

- No unresolved critical or high-severity security findings.
- Documented review of remaining security findings.
- Successful testing of implemented security controls.
- Verified offline operation.
- Verified data recovery behavior.
- Verified evidence integrity behavior.
- Verified cross-platform functionality.
- Documented known limitations.

## 9. Residual Risks

The following risks cannot be eliminated entirely by the application:

- Compromised operating systems or browsers.
- Privileged local attackers.
- Unauthorized access by users with equivalent filesystem permissions.
- Malicious activity occurring outside monitored test scenarios.
- Unknown vulnerabilities in the Go runtime or browser.
- Loss of unencrypted data on an inadequately protected workstation.

Operating system security controls, appropriate workstation encryption and organizational data-handling policies remain necessary.

## 10. Threat Model Maintenance

The threat model shall be reviewed when:

- New functionality is introduced.
- Dependencies are added.
- Storage formats change.
- New evidence formats are supported.
- Application authorization changes.
- New security findings are identified.
- Public releases are prepared.

All threats documented here remain open until their mitigations have been implemented and validated.
## 11. Foundation-Specific Threat Additions

### TM-017 - Session Credential Exposure

Category: Spoofing, Information Disclosure

Initial priority: High

Threat:

Launch or session credentials are exposed through browser
storage, browser extensions, operating-system process
instrumentation or unauthorized local observation.

Implemented mitigations:

- Cryptographically generated credentials.
- Single-use launch credentials.
- Short launch credential lifetime.
- Separate session credentials.
- Launch fragment removal.
- Restricted session lifetime.
- Session revocation during shutdown.
- Restrictive browser resource and caching policies.

Residual risks:

Privileged local processes, browser extensions and
operating-system instrumentation may observe credentials.

Complete dynamic validation remains pending.

### TM-018 - Local PIN Guessing and Profile Tampering

Category: Spoofing, Tampering

Initial priority: Medium

Threat:

An unauthorized party guesses an application PIN or
modifies accessible local authentication records.

Implemented mitigations:

- Salted PBKDF2-HMAC-SHA256 hashing.
- Constant-time hash comparison.
- Current PIN verification before PIN modification.
- Fresh salt generation following PIN modification.
- Profile schema and authentication record validation.
- Restricted profile API responses.

Residual risks:

The approved short PIN format and absence of intentional
failed-attempt lockout do not provide strong resistance
to guessing.

Application restart intentionally permits automatic
startup authentication.

Operating-system permissions and filesystem protection
remain necessary.

Additional filesystem hardening remains pending.

### TM-019 - Session and Profile Mutation Concurrency

Category: Tampering, Spoofing

Initial priority: Medium

Threat:

Concurrent recovery, profile mutation, session expiration
or shutdown produces inconsistent authorization state.

Implemented mitigations:

- Mutex-protected session state.
- Serialized profile Store operations.
- Restricted concurrent session recovery.
- Recovery eligibility revalidation.
- Shutdown revocation.
- Frontend credential comparison for applicable delayed
  responses.

Residual risks:

The authorization check and completion of persistent
mutations may occur at different times.

Cross-process locking and additional concurrency
validation remain pending.

Threat register priorities remain preliminary and subject
to further security assessment.
