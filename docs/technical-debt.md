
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
