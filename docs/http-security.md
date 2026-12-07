# HTTP Security

## Security headers

All API responses receive restrictive security
headers and a no-store caching policy.

## CORS

Allowed origins are configured through
HTTP_ALLOWED_ORIGINS.

Wildcard origins and credentialed cross-origin
requests are not enabled.

## Trusted proxies

HTTP_TRUSTED_PROXIES contains trusted proxy CIDRs.

Forwarded client addresses are ignored unless
the immediate network peer is trusted.

## Rate limiting

The application uses bounded, in-memory token
buckets for global and endpoint-specific limits.

Sensitive account operations and media uploads
use authenticated user identifiers.

IPv6 addresses are grouped by /64 networks.

Rate-limit violations return HTTP 429 with
a Retry-After header.

Counters are local to the application process
and reset on restart.

## Password hashing

Argon2id operations share a process-wide
semaphore permitting two concurrent operations.

Existing password hashing parameters and
stored password formats remain unchanged.

## Request limits

General request bodies are limited to 128 KiB.
Existing handler-specific limits still apply.

Multipart attachment uploads retain their
existing media-specific limits.

Ordinary HTTP requests have 30-second deadlines.
Media transfers have 10-minute deadlines.

## Production requirements

Deploy behind an HTTPS reverse proxy.

Configure explicit production origins and
trusted proxy addresses.

Review resource limits against available RAM
and expected application traffic.

## Automated security tests

Essential middleware tests are maintained in:

internal/platform/middleware/http_security_test.go

Coverage includes:

- Security response headers.
- CORS allowlist and preflight behavior.
- Trusted proxy resolution.
- Forwarded IP spoofing protection.
- IP and user-level rate limiting.
- IPv6 network grouping.
- Token replenishment and bucket cleanup.
- Request body size restrictions.
- Media upload exemptions.

Run the tests using:

    go test -v ./internal/platform/middleware/...
    go test -race ./internal/platform/middleware/...

Tests do not require MySQL, Docker or SMTP.