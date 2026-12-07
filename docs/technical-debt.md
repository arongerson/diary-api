
# Technical Debt Register

This document tracks intentional implementation
trade-offs and future improvements.

## TD-001: Consolidate Diary Listing Implementations

Priority: Medium
Status: Open
Target: Production hardening

The original diary listing implementation remains
alongside the filtered discovery implementation.

The discovery handler is the active HTTP listing path.

Consolidation must preserve:

- Existing authorization guarantees
- Service interface correctness
- Effective permission resolution
- Pagination behavior
- Authorization consistency tests

## TD-002: Improve Discovery Parameter Naming

Priority: Low
Status: Open
Target: Production hardening

The filtered discovery query uses positional parameters
because named parameters and collation expressions
introduced sqlc compatibility problems.

Generated fields include Column1, Column2 and Column3.

Revisit when a verified sqlc-compatible alternative
is available.

Do not manually modify generated code.

## TD-003: Cursor-Based Pagination

Priority: Medium
Status: Open
Target: Production hardening

Offset-based pagination may become inefficient at large
offsets and may shift when records change.

Evaluate cursor-based pagination using:

    created_at DESC, id DESC

Preserve the existing API contract or introduce a
backward-compatible extension.

## TD-004: Database Query Performance

Priority: Medium
Status: Open
Target: Production hardening

Evaluate discovery and search queries against realistic
production data volumes.

Use EXPLAIN ANALYZE to identify inefficient execution
plans and determine whether additional indexes are needed.

Avoid adding indexes without measured justification.

## TD-005: JavaScript Identifier Precision

Priority: Medium
Status: Open
Target: Before frontend production deployment

Backend identifiers use signed 64-bit integers.

JavaScript numbers cannot exactly represent every
possible signed 64-bit integer.

Evaluate string-based identifier serialization before
finalizing the production frontend API contract.

## TD-006: OpenAPI Specification

Priority: Medium
Status: Open
Target: Production hardening

Maintain human-readable API documentation during
incremental development.

Create or reconcile a complete machine-readable OpenAPI
specification before production deployment.

Validate the specification against implemented routes,
request schemas, response schemas and error contracts.


## TD-007: Search Typo Tolerance

Priority: Medium
Status: Open
Target: Post-search enhancement

MySQL FULLTEXT does not provide fuzzy matching or
automatic spelling correction.

For example, searching for Florda will not match Florida.

Evaluate:

- Authorization-aware spelling suggestions
- Levenshtein distance over a bounded vocabulary
- Meilisearch
- Typesense
- Elasticsearch

Do not load all diary entries into application memory
to perform fuzzy matching.

Any spelling suggestions must respect authorization
and must not expose vocabulary from inaccessible
diary entries.

## TD-008: Advanced Search Capabilities

Priority: Low
Status: Open
Target: Future enhancement

Evaluate:

- Geographic radius search
- Semantic search
- Multiple metadata predicates
- Search highlighting
- Attachment content indexing
- Language-specific tokenization

Additional search infrastructure must preserve the
existing authorization and privacy guarantees.

## TD-009: Search Relevance Isolation

Priority: Medium
Status: Open
Target: Production hardening

MySQL FULLTEXT relevance statistics may include entries
outside the authenticated actor's accessible collection.

Do not expose raw relevance scores.

Evaluate residual information leakage through ranking
and whether stronger search isolation is necessary.


## TD-010 — Native Search SQL Maintenance

Status: Accepted trade-off

Hybrid search uses embedded native SQL because
the current sqlc MySQL parser does not support
the required query syntax.

Unlike generated queries, parameter binding
and result scanning must be maintained manually.

Risks:

- Incorrect parameter order.
- Incorrect result column order.
- SQL and Go type mismatches.
- Schema changes affecting result mapping.

Mitigation:

- Embedded SQL structural tests.
- Repository mapping unit tests.
- MySQL repository integration tests.
- Authorization regression tests.

Reevaluate sqlc compatibility when upgrading
the code generation tool.

Do not replace the native query unless the
replacement preserves search functionality,
authorization and performance.


## Consolidate Native Search Queries

Status: Open

The original search.sql and the new
search_filtered.sql temporarily duplicate
hybrid text-search relevance calculations,
authorization conditions and substring matching.

This duplication allows the general-purpose
search repository to be introduced without
breaking the existing SearchText interface.

After the filtered repository passes all
functional, authorization, ranking, pagination,
mapping and error-handling regression tests,
consolidate both operations around a single
native SQL implementation.

The consolidation must preserve the existing
SearchText behavior and repository contract.

## TD-011 — Further integration test parallelization

Status: Deferred
Priority: Low

Completed:
- Shared MySQL container per integration test process.
- Independent database per test.
- Automatic migration discovery and execution.
- Concurrent database provisioning and cleanup verification.
- Full regression and race detection verification.

Remaining:
- Enable parallel execution for independent application tests.
- Benchmark different concurrency limits.
- Optimize Makefile testing targets.
- Measure final integration suite performance.

Reason for deferral:
Current integration test execution time is acceptable.
Application feature development takes priority.

Revisit when integration test execution time becomes
a significant development bottleneck.

## TD-012 — Search Performance Optimization

Priority: Low
Status: Deferred

The current hybrid search uses FULLTEXT ranking and
substring matching.

Substring matching may require scanning a large number
of accessible entries.

Revisit when realistic production workloads demonstrate
unacceptable search latency.

Potential improvements:

- Query execution plan analysis.
- Search-specific indexing.
- Alternative text indexing strategies.

## TD-013 — Metadata Search Indexing

Priority: Low
Status: Deferred

Metadata filtering currently uses MySQL JSON functions.

Frequently searched metadata keys may benefit from
generated columns or functional indexes.

Introduce indexes only when actual usage patterns
justify them.

## TD-014 — Consolidate Search Repository Methods

Priority: Low
Status: Deferred

The original SearchText method and the general Search
method coexist.

The REST API uses the general Search method.

Consolidate the implementations when convenient,
preserving existing search behavior and test coverage.

## TD-015 — Attachment Storage Reconciliation

Priority: Medium
Status: Deferred to Phase 8

Database and filesystem operations cannot participate
in a single atomic transaction.

Orphan files may remain following:

- Failed physical attachment deletion.
- Uncertain database commit outcomes.
- Application crashes during uploads.
- Soft deletion of parent diary entries.
- Soft deletion of parent diaries.

Implement a safe reconciliation and cleanup mechanism
before production deployment.

Cleanup must never remove files referenced by active
and accessible attachment records or interfere with
in-progress uploads.

## TD-016 — Account Security Hardening

Priority: High
Status: Deferred to Phase 8

Implement rate limiting for password-confirmation
operations, including email changes and account deletion.

Coordinate account deletion with concurrent diary
and attachment mutations.

Implement permanent account-data purging and
attachment storage reconciliation according to
the application's data retention policy.

Review notification and session-revocation policies
for security-sensitive profile changes.

## TD-017 — Password Reset and Email Delivery Hardening

Priority: High
Status: Deferred to Phase 8

Implement request-level rate limiting for login,
password confirmation, password reset issuance and
password reset verification.

Bound concurrent Argon2id password hashing operations
to prevent CPU and memory exhaustion.

Replace development SMTP delivery with a production
email provider supporting authenticated, encrypted
transport.

Introduce reliable asynchronous email delivery with
retry handling and minimize account enumeration
through response timing and error differences.

Implement verification-code retention and cleanup
without undermining issuance rate limits.

Review concurrent session creation and password
changes to prevent stale credentials from creating
new valid sessions.

Send security notifications following successful
password changes and resets.

## TD-018 — Verification Code Infrastructure Consolidation

Priority: Low
Status: Deferred

Password reset and email verification share similar
code issuance, expiration, rate limiting and
consumption logic.

Consider consolidating common repository operations
when additional verification purposes are introduced.

Rename validResetCode to validVerificationCode.

Review email delivery failure recovery and account-wide
verification rate limiting as part of TD-017.

## TD-019: TOTP security hardening

Priority: High
Target: Phase 8

- Introduce account-wide TOTP rate limiting across
  login, enrollment and sensitive operations.
- Revalidate authenticated session families inside
  sensitive account mutation transactions.
- Add security notifications for TOTP activation,
  disabling and sensitive account changes.
- Establish TOTP encryption key rotation procedures.
- Clean up expired login challenges and abandoned
  enrollments.

  ## TD-020: Recovery code hardening

Priority: High
Target: Phase 8

- Evaluate increasing recovery code entropy
  or using keyed hashes for additional
  database-compromise protection.
- Notify users when a recovery code is used.
- Notify users when recovery codes are regenerated.
- Include recovery code verification in the
  account-wide second-factor rate limiter.
- Revalidate authenticated sessions inside
  recovery code regeneration and disabling
  transactions.
- Define a secure recovery process for users
  who lose their authenticator and exhaust
  their recovery codes.

  ## TD-021: Advanced identity security test coverage

Priority: Medium
Target: Phase 8

Phase 7.6 covers essential identity business
workflows through HTTP integration tests.

Additional coverage to consider:

- Concurrent recovery code consumption.
- Concurrent password reset requests.
- Session revocation during sensitive operations.
- Verification code expiration and rate limits.
- Transaction rollback during security operations.
- Email delivery failure scenarios.
- Password reset with TOTP enabled.
- Injectable clock for deterministic security tests.

Avoid unnecessary duplication of existing
unit tests and integration tests.

## TD-022: HTTP security infrastructure improvements

Priority: Medium
Status: Partially deferred

Completed in Phase 8.1:

- Security response headers.
- Explicit CORS allowlist.
- Trusted proxy handling.
- Global and endpoint-specific rate limiting.
- Request body restrictions.
- Media transfer deadlines.
- Shared Argon2id concurrency restriction.
- Essential middleware security tests.

Remaining for Phase 8.2:

- Bounded password hashing wait queue.
- Cancellation-aware password operations.
- Account-wide second-factor rate limiting.

Remaining for Phase 8.4:

- HTTPS and HSTS.
- Production reverse proxy configuration.
- Deployment-specific resource limits.

Future scaling improvements:

- Distributed rate limiting.
- Configurable password hashing concurrency.
- More precise Retry-After calculation.
- Consistent oversized chunked-request responses.