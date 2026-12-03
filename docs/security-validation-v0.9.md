# Security Validation - v0.9.0

Validation date: December 2, 2026

## Scope

Always-on-top Input Window, browser compatibility,
autocomplete, authenticated API communication,
session expiration and window lifecycle.

## Automated validation

- Frontend: 361/361 passed.
- Backend: 12/12 packages passed.
- Go vet: passed.
- govulncheck: no vulnerabilities reported.
- Go module verification: passed.
- Git diff validation: passed.
- Go race detector: all 12 packages passed on an
  earlier v0.9 development build.

## Manual browser acceptance

| Browser | Result |
|---------|--------|
| Chrome  | 30/30  |
| Edge    | 30/30  |
| Firefox | 30/30  |

## Session validation

Seven additional checks passed in Chrome using a
temporary two-minute inactivity timeout.

The production source was restored after building
the test executable. The test executable was removed.

Production security configuration:

- Launch credential lifetime: 2 minutes.
- Session inactivity timeout: 60 minutes.
- Maximum session lifetime: 24 hours.

## Security design

- Loopback-only application communication.
- Strict Host and Origin validation.
- Bearer session authentication.
- Random Quick Input channel capability.
- Same-origin API request mode and referrer policy.
- Restricted pinned-document Content Security Policy.
- No new application dependencies.

## Known limitations

- The pinned document is same-origin with its opener.
  CSP does not provide complete opener isolation.
- Browser support determines always-on-top availability.
- Normal popup fallback does not guarantee always-on-top.
- Automated browser simulations do not independently
  establish native browser CSP enforcement.
- Tag autocomplete was manually validated in three browsers.
- Session expiration was manually validated in Chrome.

## Conclusion

The tested v0.9 functionality passed the recorded
automated and manual acceptance checks.

These results are not a guarantee that the application
is free from security vulnerabilities.
