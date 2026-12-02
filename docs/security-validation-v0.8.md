# v0.8.0 Security Validation

## Automated testing

- Backend tests: 12 of 12 packages passed.
- Frontend tests: 352 passed, zero failures.
- Race detector: 12 of 12 packages passed.
- Go vet: passed.
- Go module integrity: passed.
- govulncheck: no vulnerabilities reported.
- Git diff validation: passed.
- Windows AMD64 build: passed.

## Race detector environment

- MSYS2 UCRT64
- GCC 16.2.0
- CGO_ENABLED=1
- CC=gcc
- Compiler directory: C:\msys64\ucrt64\bin
- Test command: go test -race ./... -count=1

## Dynamic validation

- TCPView and Wireshark testing performed.
- Loopback-only application listener observed.
- Process Explorer memory snapshot collected.
- Investigation PDF export tested.
- ProcMon excluded from release requirements.

## Known limitations

- Automated testing cannot guarantee absence of vulnerabilities.
- Windows controls evidence viewer foreground activation.
- Large Presenter content may require scrolling.
- Packet inspection cannot rule out encrypted data transmission.

## Pre-release build SHA-256

8318B68EC6A42B6F0A05E6DC0AECD584D9BB126E350547B460FA1F330A3731BC

The final release binary requires a new hash after versioning.
