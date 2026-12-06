# Identity and account security

## Overview

The identity module manages registration, authentication, sessions, account profiles, password management, email verification, authenticator-based two-factor authentication (TOTP), and recovery codes. All paths below are relative to `/api/v1`. Authenticated endpoints require `Authorization: Bearer <accessToken>`.

Successful JSON responses use a `data` envelope; errors use `error.code` and `error.message`. HTTP 204 responses have no body. Codes and tokens must be treated as credentials.

## API reference

| Method | Path | Authentication | JSON request | Success |
|---|---|---|---|---|
| POST | /auth/register | Public | username, email, password, optional phoneNumber | 201 |
| POST | /auth/login | Public | identifier, password | 200 or 202 |
| POST | /auth/login/2fa | Challenge | challengeToken, code or recoveryCode | 200 |
| POST | /auth/refresh | Refresh token | refreshToken | 200 |
| POST | /auth/logout | Bearer | None | 204 |
| POST | /auth/logout-all | Bearer | None | 204 |
| GET | /users/me | Bearer | None | 200 |
| PATCH | /users/me | Bearer | email and/or phoneNumber; currentPassword and totpCode when required | 200 |
| DELETE | /users/me | Bearer | currentPassword, totpCode when enabled | 204 |
| GET | /users/me/sessions | Bearer | None | 200 |
| DELETE | /users/me/sessions/{id} | Bearer | None | 204 |
| PUT | /users/me/password | Bearer | currentPassword, newPassword, totpCode when enabled | 204 |
| POST | /auth/forgot-password | Public | email | 202 |
| POST | /auth/reset-password | Public | email, code, newPassword | 204 |
| POST | /auth/request-email-verification | Bearer | None | 202 |
| POST | /auth/verify-email | Bearer | code | 204 |
| POST | /users/me/2fa/setup | Bearer | currentPassword | 200 |
| POST | /users/me/2fa/enable | Bearer | currentPassword, code | 200 |
| POST | /users/me/2fa/disable | Bearer | currentPassword, code or recoveryCode | 204 |
| GET | /users/me/2fa/recovery-codes | Bearer | None | 200 |
| POST | /users/me/2fa/recovery-codes/regenerate | Bearer | currentPassword, totpCode | 200 |

## Registration and sessions

Usernames are immutable. Passwords must contain 15–128 characters. Passwords are hashed with Argon2id. Login accepts username or email. Successful authentication returns accessToken, refreshToken, tokenType, expiresIn and user. Access tokens are short-lived JWTs; refresh tokens rotate and are stored as hashes. Session families support revocation and refresh replay detection. Password changes, password resets, TOTP activation and disabling revoke existing sessions. Clients must authenticate again after those operations.

## Profile management

PATCH supports partial updates. Omit unchanged fields; send phoneNumber: null to remove a phone number. Email changes require the current password and, when TOTP is enabled, a fresh authenticator code. Changing email clears email verification. Account deletion requires password confirmation and TOTP when enabled. Deletion is soft deletion; permanent data purge is a production-hardening concern.

## Email verification and password recovery

Request email verification while authenticated, then submit the six-digit code as a string (preserve leading zeros). Verification codes expire after ten minutes. Issuance is subject to cooldown and hourly limits; verification attempts are limited. Unverified users may use the application, but password recovery requires a verified email address.

Forgot-password returns a generic accepted response to avoid exposing account existence. Submit email, code and newPassword to reset-password. Successful reset consumes the code, revokes sessions and preserves TOTP enrollment. Password confirmation fields belong in the frontend, not the API.

## Two-factor authentication

1. Call setup with currentPassword. The response contains secret, otpAuthUrl and qrCode (PNG data URL).
2. Scan the QR code or enter the secret manually. Pending enrollment expires after 15 minutes; repeat setup if expired.
3. Submit currentPassword and the authenticator code to enable. The response contains recoveryCodes, a list of ten plaintext codes. Save them securely before leaving the screen. Existing sessions are revoked.
4. Login with password. If TOTP is enabled, HTTP 202 returns twoFactorRequired, challengeToken and expiresIn instead of session tokens.
5. Submit the challengeToken and exactly one of code or recoveryCode to login/2fa. A successful response returns normal session tokens.

TOTP uses six digits, SHA-1, a 30-second period and a one-step clock tolerance. Confirmed secrets are encrypted with AES-GCM. Previously accepted steps cannot be reused. Login challenges expire after five minutes and are single-use. Failed verification and challenge issuance are limited. Do not confuse enrollment expiration with the lifetime of a confirmed authenticator.

## Recovery codes

Recovery codes are generated on activation, stored as hashes and consumed once. The count endpoint returns `{"data":{"remaining":9}}`. Regeneration requires currentPassword and a fresh totpCode; it replaces all old codes, including unused ones. Regeneration does not revoke existing sessions.

A recovery code can complete a login challenge or authorize disabling TOTP, but cannot directly authorize password changes, email changes, account deletion or regeneration. A lost-authenticator recovery currently requires two unused codes: one for login and another for disabling. Disabling removes recovery codes and revokes sessions. Users can then enroll a replacement authenticator.

## Common errors

| HTTP | Code | Meaning |
|---|---|---|
| 400 | INVALID_REQUEST | Invalid JSON or unsupported fields |
| 400 | INVALID_PROFILE_UPDATE | Invalid profile fields |
| 400 | INVALID_NEW_PASSWORD | Password outside allowed length |
| 400 | INVALID_RESET_CODE | Invalid or expired reset code |
| 400 | INVALID_TOTP_CODE | Invalid or reused authenticator code |
| 400 | INVALID_RECOVERY_CODE | Invalid or consumed recovery code |
| 400 | INVALID_SECOND_FACTOR | Both factor types supplied |
| 401 | INVALID_LOGIN_CHALLENGE | Invalid, expired or consumed challenge |
| 400 | CURRENT_PASSWORD_REQUIRED | Password confirmation required |
| 403 | INCORRECT_CURRENT_PASSWORD | Incorrect password |
| 403 | TOTP_REQUIRED | Authenticator code required |
| 409 | EMAIL_ALREADY_EXISTS | Email already registered |
| 409 | TOTP_SETUP_EXPIRED | Restart enrollment |
| 409 | TOTP_NOT_ENABLED | Operation requires enabled TOTP |
| 429 | TOTP_RATE_LIMITED | Too many verification attempts |

## Frontend requirements

- Keep access tokens in memory; plan secure browser refresh-cookie transport and mobile secure storage during hardening. Current refresh API uses JSON.
- Handle 202 login as a pending challenge, not an authenticated session.
- Provide an alternative recovery-code login screen and preserve codes as strings.
- Show newly issued recovery codes once, with secure copy/save options. Never store codes or enrollment secrets in localStorage or logs.
- Provide password confirmation in registration, password change and password reset forms.
- Prompt for fresh TOTP on protected account operations and handle replay, expiration and rate limiting.
- On session revocation, clear credentials and return to login.

## Development configuration

Local Mailpit provides SMTP on port 1025 and inbox UI on port 8025. Verification-code and TOTP encryption secrets must be configured separately. Never commit production secrets. SMTP TLS/authentication, reliable asynchronous delivery, request-level rate limits, bounded password hashing concurrency, account-wide second-factor limits, transactional session revalidation and exhausted-recovery-code handling remain Phase 8 work. See `technical-debt.md`.

## Testing

Run the Phase 7.6 business tests with `go test -tags=integration -count=1 -v -timeout=10m ./tests/integration/... -run '^TestPhase76'`. They use isolated MySQL databases, an in-memory email sender and generated authenticator codes. Some successful TOTP operations simulate elapsed time by clearing the test database replay marker; replay rejection is tested without clearing it. Run the full regression suite before release.
