# Diary Authorization Contract

## 1. Effective diary permissions

The supported effective permissions are OWNER, READ_WRITE, READ and NONE.

Only READ and READ_WRITE are persisted in diary_access.

Diary ownership implies OWNER permission.

Private diaries suppress all collaborator grants. Existing grants remain dormant until the diary becomes shareable again.

Soft-deleted diaries are inaccessible.

## 2. Entry visibility

An actor must have effective access to the parent diary before accessing an entry.

Shared entries are visible to all authorized diary users.

Private entries are visible exclusively to their creators, provided those creators retain effective diary access.

Diary ownership does not override another user's entry privacy.

Soft-deleted entries are inaccessible.

## 3. Mutation authorization

Diary and collaborator mutations must enforce ownership restrictions.

Entry creation requires OWNER or READ_WRITE permission.

Entry updates require OWNER or READ_WRITE permission and entry visibility.

Only an entry creator may change that entry's privacy.

Entry deletion requires write permission and entry visibility.

Diary owners may delete visible shared entries created by other users.

READ_WRITE collaborators may delete only their own entries.

## 4. Transaction safety

Protected entry mutations must evaluate authorization inside the mutation transaction.

The locking order is:

1. Parent diary.
2. Relevant collaborator grant, when required.
3. Target entry, when required.

Collaborator grant changes and diary privacy changes must serialize with protected entry mutations through the parent diary lock.

Authorization must be evaluated before optimistic version validation.

## 5. SQL retrieval authorization

Queries that return user-visible diaries must enforce diary ownership, privacy, collaborator permissions and soft-deletion restrictions.

Queries that return user-visible entries must additionally enforce entry ownership, entry privacy and entry soft-deletion restrictions.

List and count queries must apply equivalent authorization predicates.

Authorization filtering must occur before pagination.

Count queries must not reveal inaccessible records.

Multi-query entry retrieval uses a consistent read-only transaction.

## 6. HTTP error semantics

401: Authentication is missing or invalid.

404: The requested resource does not exist or is inaccessible.

403: The resource is accessible, but the requested operation is prohibited.

Owner-only diary update and deletion retain their established 404 response for nonowners.

409: An authorized mutation encounters an optimistic version conflict.

## 7. Permission changes

Permissions are retrieved from the database rather than embedded in access tokens.

New requests observe committed permission changes without requiring a new login.

An already-running consistent read transaction may complete using its existing snapshot.

Revoking collaborator access does not delete entries created by that collaborator.

## 8. Future search and media operations

Search results, result counts, snippets and pagination must exclude inaccessible records.

Attachment access must enforce the visibility of both the parent diary and the parent entry.

Storage object identifiers must not independently grant access.

New authorization rules must be accompanied by policy unit tests and database integration tests.

## 9. Authorization consistency testing

The Go authorization policy is tested independently using permission matrices.

SQL retrieval authorization is verified against the Go policy using TestReadAuthorizationConsistency.

Both policy tests and SQL integration tests must pass before authorization changes are accepted.

## 10. Authorization implementation strategy

Authorization is enforced using two complementary mechanisms:

- Transaction-bound Go authorization for entry mutations and collaborator management.
- SQL authorization predicates for diary retrieval, entry retrieval and owner-only diary mutations.

Simple owner-only database mutations do not require additional policy queries when ownership and resource state are enforced atomically in SQL.

Authorization rules must remain consistent across both mechanisms.

## 11. Fail-closed behavior

Unknown authorization operations must be denied.

Invalid identities, invalid collaborator permissions and missing effective diary access must never grant authorization.

Deleted diaries and entries must remain inaccessible.

Diary ownership must not override another user's entry privacy.

Authorization must precede optimistic version validation for protected entry mutations.

## 12. Authorization testing requirements

Authorization verification consists of:

1. Permission resolution unit tests.
2. Diary and entry authorization matrices.
3. Authorization invariant fuzz testing.
4. SQL and Go authorization consistency tests.
5. HTTP endpoint integration tests.
6. Immediate permission change and revocation tests.
7. Concurrent mutation and permission management tests.
8. Race detector regression tests.

All relevant tests must pass before changes to authorization are accepted.

Fuzz testing complements deterministic tests and must not replace them.

## 13. Generated database code

SQL queries are maintained in the module's sql directory.

Generated sqlc files must not be edited manually.

Obsolete queries must be checked for application references before removal.

The shared diary and collaborator locking queries must be retained for protected mutations.

## 14. Frontend authorization

The frontend may use effective permissions to determine which actions to display.

Frontend permission checks are usability features and are not security boundaries.

Every protected backend operation must independently enforce authorization.

Permission changes must not require the user to obtain a new access token.

The frontend must handle HTTP 403, 404 and 409 responses even when an operation was previously displayed as available.


---

## Diary Discovery Authorization

Diary discovery is an authorization-sensitive operation.

The authenticated actor's identity determines which
diaries may appear in discovery results.

### Effective Permission Resolution

Effective permissions are resolved in this order:

1. Deleted diary: NONE
2. Authenticated actor is the owner: OWNER
3. Private diary: NONE
4. Explicit READ_WRITE grant: READ_WRITE
5. Explicit READ grant: READ
6. Otherwise: NONE

A discovery response must never include a diary with
effective permission NONE.

### Discovery Filter Invariants

The following invariants must always hold:

- Filtering cannot expand the accessible diary set.
- Pagination cannot expand the accessible diary set.
- Owned results contain only actor-owned diaries.
- Shared results contain only non-owned accessible diaries.
- Permission filters match effective permissions exactly.
- Private diaries cannot be discovered by non-owners.
- Deleted diaries cannot be discovered by any actor.
- Revoked access grants cannot authorize discovery.
- Dormant grants cannot authorize access to private diaries.

### Authorization State Changes

Diary permissions are not authoritative JWT claims.

Every discovery request evaluates the current database
authorization state.

Permission changes become visible to subsequent discovery
requests after the database transaction commits.

An already executing request may observe the authorization
state available to its database statement.

### SQL Authorization

The discovery query independently enforces authorization.

Filtering and pagination are performed only after the
authorization predicates have been applied.

The SQL authorization predicate must remain consistent
with the centralized diary authorization policy.

The application must not retrieve unauthorized diaries
and rely on client-side filtering to remove them.

### Database Compatibility

Discovery uses positional SQL parameters for compatibility
with sqlc code generation.

The permission comparison explicitly uses the schema's
utf8mb4_0900_ai_ci collation to prevent connection-dependent
collation conflicts.

Generated SQL must not contain unresolved sqlc.arg()
expressions.

### Client Responsibilities

The effectivePermission response property is informational.

It allows clients to display appropriate user interface
controls but does not grant authorization.

All protected operations must independently enforce
server-side authorization.

See diary-discovery.md for the complete discovery API
contract.
