# Email Verification

Email verification confirms ownership of the email
address associated with an authenticated account.

## Endpoints

POST /api/v1/auth/request-email-verification
POST /api/v1/auth/verify-email

Both endpoints require authentication.

## Verification Policy

- Six-digit cryptographically secure code.
- HMAC-SHA256 code storage.
- Ten-minute expiration.
- Five attempts per code.
- Sixty-second resend cooldown.
- Maximum five issued codes per hour.
- Single-use verification codes.
- Email changes invalidate outstanding codes.
- Successful verification preserves existing sessions.
- Unverified accounts can log in and use diaries.
- Password reset requires a verified email address.

## Development Email Delivery

Mailpit SMTP: localhost:1025
Mailpit Inbox: http://localhost:8025

## Production Considerations

See TD-017 in technical-debt.md.