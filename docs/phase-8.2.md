# Phase 8.2 — Authentication hardening

Apply this consolidated overlay to the project root. It supersedes archives a–e, merged in that order. Back up or commit local changes first.

Add RECOVERY_CODE_SECRET (openssl rand -hex 32), SMTP_TLS_MODE=none, SMTP_USERNAME= and SMTP_PASSWORD= to development .env. Keep the recovery secret stable. Non-development SMTP requires TLS and credentials. Migration 9 deletes old recovery codes; TOTP enrollment remains. Regenerate codes with a fresh authenticator code.

Run make migrate-up, make generate, make migrate-version (expect 9), make check, make test-race, make test-integration, make test-integration-race, make build. Existing legacy recovery-code unit tests must be updated to the 35-character format and set a test secret with t.Setenv. Do not remove unrelated tests.

Verify recovery code generation, single use, rejection of legacy codes, shared failure limit across enrollment/login/sensitive operations, session revocation, password queue overload, notifications and cleanup. The new recovery-code test covers format, normalization, key separation and missing key. Existing identity integration tests are included with test secret configuration.

Outstanding: full repository compilation and MySQL integration tests, concurrent revocation tests, live TLS tests. Fixed queue and cleanup settings; best-effort synchronous notifications, no durable outbox; running Argon2 cannot be interrupted. Track these in technical debt. Do not treat this overlay as production certification.
