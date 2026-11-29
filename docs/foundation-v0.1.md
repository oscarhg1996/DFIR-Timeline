# DFIR-Timeline - v0.1 Foundation Implementation Record

## 1. Milestone Status

- Milestone: v0.1.0
- Status: Development foundation implemented
- Production approval: Not approved
- Application implementation commit: 2f744a8
- Primary development platform: Windows AMD64

This milestone establishes the application infrastructure
required for subsequent incident management functionality.

It does not represent a validated public release.

## 2. Implemented Functionality

### Application Infrastructure

- Standalone compiled Go executable.
- Embedded HTML, CSS and JavaScript resources.
- Automatic default browser launch.
- Platform-specific browser launch implementations.
- IPv4 loopback-only HTTP server.
- Dynamically assigned local TCP port.
- Controlled application startup and shutdown.
- No third-party application runtime dependencies.

### HTTP Security

- Exact Host header validation.
- Origin validation.
- Explicit same-origin requirements for applicable mutations.
- Bearer token authorization.
- Restrictive Content Security Policy.
- Browser framing restrictions.
- MIME sniffing protection.
- Referrer restrictions.
- Response cache restrictions.
- HTTP request size limits.
- HTTP server timeouts.
- JSON validation and duplicate property rejection.
- No unrestricted cross-origin access.

### Session Management

- Cryptographically generated 256-bit credentials.
- Single-use launch credential.
- Two-minute launch credential lifetime.
- Separate authenticated session credential.
- Sixty-minute inactivity expiration.
- Twenty-four-hour absolute session expiration.
- Passive session verification.
- Investigator activity tracking.
- Browser session monitoring.
- In-memory backend session state.
- Browser sessionStorage credential restoration.
- Session revocation during application shutdown.
- PIN-based recovery following session expiration.

Browser monitoring normally occurs every 30 seconds.
Investigator activity notifications are throttled to once
per 60 seconds per browser page.

Backend expiration enforcement is independent of browser
timer scheduling.

### Investigator Profile

- Local single-investigator configuration.
- Required first and last name.
- Application PIN containing 4 to 12 ASCII digits.
- Leading-zero PIN support.
- Graphical initial profile configuration.
- Automatic startup authentication after configuration.
- Graphical PIN recovery.
- Investigator name modification.
- Current PIN verification before PIN modification.
- Separate name and PIN modification operations.
- No intentional failed-PIN lockout period.
- Concurrent recovery requests are restricted.
- Active authenticated session retained after PIN change.

### PIN Storage

- PBKDF2-HMAC-SHA256.
- 600,000 iterations.
- Random 32-byte salt.
- 32-byte derived hash.
- Constant-time hash comparison.
- New random salt generated during PIN changes.
- Plaintext PIN is not intentionally persisted.
- Authentication records excluded from profile API responses.

The PIN is a local workspace privacy mechanism, not an
enterprise identity system or disk encryption mechanism.

## 3. Implemented Application Structure

    DFIR-Timeline/
        main.go
        go.mod
        internal/
            browser/
            profile/
            server/
                web/
                    index.html
                    style.css
                    app.js
            strictjson/
        tests/
            frontend/
                authentication.test.cjs
        docs/

The application uses Go standard library functionality
for its runtime implementation.

Node.js is used for development-time frontend testing,
not normal application execution.

## 4. Local Profile Storage

Windows:

    %LOCALAPPDATA%/DFIR-Timeline/profile.json

Other platforms use the Go operating-system configuration
directory mechanism.

The profile contains:

- Schema version.
- Investigator first and last name.
- PIN hashing algorithm.
- PIN salt.
- Derived PIN hash.
- Hashing iteration count.

Profile operations use serialized access within the
individual Store instance.

Profile replacement uses a temporary file, file synchronization,
and rename operations.

Full crash durability, Windows replacement semantics,
filesystem containment and platform-specific permissions
require additional validation.

## 5. Implemented HTTP Endpoints

| Method | Endpoint | Authorization |
|---|---|---|
| GET | / | Embedded application interface |
| GET | /assets/app.js | Embedded resource |
| GET | /assets/style.css | Embedded resource |
| GET | /health | Health response |
| POST | /api/session/exchange | Single-use launch credential |
| GET | /api/session/status | Bearer credential |
| POST | /api/session/activity | Bearer credential |
| POST | /api/session/unlock | Application PIN and recovery eligibility |
| GET | /api/profile | Bearer credential |
| POST | /api/profile/setup | Bearer credential |
| PUT | /api/profile/name | Bearer credential |
| PUT | /api/profile/pin | Bearer credential and current PIN |

Applicable Host, Origin, content-type and request validation
requirements remain enforced.

## 6. Validation Baseline

Reported development validation:

- Frontend automated tests: 135 passed, 0 failed.
- JavaScript line coverage: 95.71 percent.
- JavaScript branch coverage: 92.54 percent.
- JavaScript function coverage: 100 percent.
- Go server statement coverage: 91.9 percent.
- Go regression suite: Passed across all five packages.
- Go vet: Passed.
- Go race detector: Passed across all five packages.
- JavaScript syntax validation: Passed.
- Git whitespace validation: Passed.

Coverage measurements originate from development test runs
associated with the implemented foundation.

Coverage does not establish the absence of vulnerabilities.

### Manual Windows Validation

Confirmed development observations include:

- Application browser launch.
- Initial investigator profile configuration.
- Investigator profile persistence across restart.
- Browser workspace authentication.
- Browser workspace locking after inactivity.
- Successful PIN-based workspace recovery.
- Investigator name changes persisted to disk.
- PIN change generated a different salt and hash.
- PIN hashing algorithm and iteration count retained.
- Profile schema unchanged following settings updates.
- Production session timeout remained unchanged.

A temporary Go build overlay was used to shorten the
inactivity timeout to 90 seconds for browser recovery testing.

The production inactivity timeout remains 60 minutes.

The complete manual settings checklist has not been
independently recorded as passed.

## 7. Security Boundaries and Limitations

### Local Authentication

The application PIN protects access to the browser workspace.

It does not:

- Encrypt investigation files.
- Provide operating-system authentication.
- Establish verified investigator identity.
- Prevent an authorized operating-system user from reading
  accessible local files.
- Prevent access through restarting the application.
- Provide strong resistance to PIN guessing.

The approved short PIN format and absence of intentional
failed-attempt lockout are usability tradeoffs.

### Browser Credentials

Launch credentials are removed from the application URL
during frontend authentication.

Launch credentials may nevertheless be observable through
operating-system process arguments, browser launch handlers,
extensions or endpoint security instrumentation.

Session credentials are held in browser sessionStorage
and application memory.

Browser storage behavior, privileged extensions and memory
inspection remain outside complete application control.

Clearing credential references does not guarantee secure
memory erasure.

### Filesystem Security

The following remain open:

- Windows ACL validation and enforcement.
- Symbolic link, junction and reparse point protection.
- Filesystem time-of-check/time-of-use races.
- Cross-process application data locking.
- Platform-specific replacement durability.

### Session Concurrency

The following require additional review:

- Session expiration during an authorized mutation.
- Concurrent PIN modification and recovery operations.
- Stale asynchronous frontend operations.
- Cross-window credential synchronization.
- Recovery following refresh of an already locked page.

### Platform Validation

Windows is the primary tested development platform.

Cross-compilation does not establish successful operation
on macOS or Linux.

Complete cross-platform runtime testing remains pending.

### Security Assessment

The following remain pending:

- Independent human source-code review.
- Comprehensive static security scanning.
- Go vulnerability scanning.
- Fuzz testing expansion.
- OWASP ZAP assessment.
- Dynamic process and filesystem analysis.
- Network traffic validation.
- Build and release signing.
- Production constructor automated coverage improvement.

## 8. Development Safety Rules

- Use synthetic investigation data only.
- Do not commit operational investigation data.
- Do not commit profile authentication records.
- Do not commit generated executables or coverage artifacts.
- Do not bind application or test listeners to wildcard addresses.
- Do not open non-loopback listeners without explicit approval.
- Do not modify firewall configuration as a testing prerequisite.
- Do not require administrator privileges for ordinary operation.
- Review staged changes before committing.
- Preserve production security settings during development testing.

## 9. Deferred Application Functionality

The following features have not been implemented:

- Incident creation and management.
- Incident storage and automatic saving.
- Incident revision management and recovery.
- Event creation and modification.
- Timestamp normalization.
- Timeline visualization.
- Evidence import and verification.
- MITRE ATT&CK mapping.
- Quick Input View.
- Presenter View.
- PDF reporting.

## 10. Next Milestone

v0.2.0 - Incident Storage and Automatic Saving

The next milestone will introduce independently stored
incident records, metadata validation, serialized persistence,
revision control, recovery and graphical incident management.

Existing application security boundaries shall be preserved.

