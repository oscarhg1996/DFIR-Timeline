# DFIR-Timeline v0.10 Security Validation

## Scope

Internal development validation of application functionality,
local storage security, diagnostic privacy, browser compatibility,
credential exposure and release candidate integrity.

This record is not an independent penetration test, security
certification or guarantee of vulnerability-free software.

## Automated Validation

| Check | Observed result |
| --- | --- |
| Frontend regression | 389 passed, zero failures |
| Backend regression | 13 packages passed |
| Windows race detector | 13 packages passed |
| Go vet | Passed |
| Go mod verify | All modules verified |
| Govulncheck | No vulnerabilities reported |
| Git diff validation | Passed |
| Application test after final logging correction | Passed |

The full race detector run preceded the final generic terminal
logging correction. The application package was retested after
that correction.

## Native macOS Storage Validation

Executed on Apple Silicon macOS as an ordinary user.

- Valid local storage directory accepted.
- Invalid paths rejected.
- Missing directories rejected.
- Regular files rejected as storage directories.
- Symbolic link paths rejected.
- Individual investigation directories rejected.
- Read-only storage rejected.

Result: seven tests passed.

## Safari Acceptance

The corrected Safari attachment implementation passed:

- PDF attachment from Input Window.
- PNG attachment from Input Window.
- JPEG attachment from Input Window.
- Multiple attachments.
- Five consecutive events with attachments.
- Event submission without attachments.
- Evidence persistence on disk.
- Custom storage selection.
- Custom storage persistence after restart.
- Restoration of default storage and previous investigations.

Result: ten acceptance checks passed.

The acceptance run does not establish reliable operation
at every supported attachment size or browser version.

## Diagnostic Security

The implemented diagnostic system includes:

- Approved structured event codes.
- Restricted record fields and version formatting.
- Local bounded log rotation.
- Operating-system writer locking.
- Explicit export confirmation.
- Authenticated export endpoint.
- Origin validation.
- Session revalidation before archive delivery.
- Concurrent export restrictions.
- Validation of exported record structure.
- Fixed download filename and no-store response handling.

Frontend tests cover consent, authorization state, duplicate
requests, response type and size restrictions, and rejection
of late responses after session expiry or settings closure.

Backend tests cover authentication, request validation,
record structure, rotation, export and crash-lock recovery.

Operational logging covers selected failure classes rather
than every possible failure.

## Credential and Privacy Review

Gitleaks 8.30.1 reported no detected leaks in the working
directory and reachable Git history.

The historical scan covered 90 commits at the time of execution.

Additional targeted review included:

- A remembered credential fragment.
- Historical filenames.
- Git author and committer email metadata.
- Historical investigation fixtures.
- Embedded resource declarations.
- Tracked and untracked repository file inventory.
- Common debugging and unsafe-code patterns.

Targeted credential-fragment matches were classified as
ordinary HTML accessibility attributes and reference label
validation code.

Historical investigation fixtures contained synthetic data.
Git author and committer addresses used GitHub no-reply
attribution.

No confirmed credential exposure was identified.

## Candidate Binary Inspection

Windows x64, macOS ARM64 and macOS x64 development-tree
release candidates were inspected using Sysinternals Strings.

The targeted checks included:

- Remembered credential fragment.
- Gmail addresses.
- Developer filesystem paths.
- Private key headers.
- GitHub token patterns.
- AWS access-key patterns.
- OpenAI API-key patterns.
- Development directory references.

All 30 targeted checks passed following review of the
identified false positives.

These candidates were built with trimpath enabled and
CGO disabled. Their Go build metadata identified a modified
development tree.

They are not the final distribution artifacts.

Final distribution builds must originate from a clean tagged
source revision and undergo artifact integrity and targeted
privacy inspection before publication.

## Branding and Embedded Resources

Embedded resource declarations explicitly enumerate the
application web interface, icon, ATT&CK catalog, reporting
fonts and applicable resource licenses.

Branding PNG and ICO metadata was inspected with ExifTool.
The macOS icon was extracted into eight PNG images and
inspected using macOS image property utilities.

No sensitive metadata was reported.

The icon inspection was limited to properties exposed by
the selected utilities and was not exhaustive.

## Residual Risks

- No independent security assessment has been completed.
- Pattern-based credential scanning cannot detect every secret.
- Intel macOS binaries have not undergone runtime testing.
- Safari does not provide native always-on-top Input Window behavior.
- Unexpected disconnection can discard unsaved drafts.
- Buffered Safari evidence may increase browser memory usage.
- Local storage is not encrypted or immutable.
- Privileged local processes can bypass workspace privacy controls.
- Filesystem validation does not eliminate every possible race.
- Abnormal termination may leave temporary files.
- Diagnostic coverage is incomplete.
- Malformed diagnostic records may prevent diagnostic export.
- External URL and evidence opening can invoke other applications.
- Dependency scans are limited by available vulnerability data.
- Distribution checksums are not publisher authentication.

## Release Gate

Before distribution:

- Complete release documentation.
- Commit and tag the reviewed source.
- Build from a clean tagged checkout.
- Inspect final executable metadata and targeted strings.
- Inspect explicitly allowlisted distribution archive contents.
- Perform final packaged application smoke testing.
- Generate and publish SHA-256 checksums.
- Document distribution signing status and platform limitations.
