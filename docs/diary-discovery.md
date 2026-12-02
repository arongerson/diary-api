
# Diary Discovery API

## 1. Overview

The Diary Discovery API allows authenticated users to
discover diaries they own or have been explicitly granted
access to.

Discovery supports:

- Owned diaries
- Shared diaries
- Effective permission filtering
- Combined scope and permission filtering
- Offset-based pagination
- Deterministic ordering

Discovery never exposes publicly accessible diaries.
A non-private diary is shareable, not public.

## 2. Endpoint

GET /api/v1/diaries

Authentication is required.

Request headers:

    Authorization: Bearer <access_token>

Response headers:

    Content-Type: application/json
    Cache-Control: no-store

## 3. Query Parameters

| Parameter | Type | Default | Allowed values |
|---|---|---|---|
| scope | string | all | all, owned, shared |
| permission | string | omitted | OWNER, READ, READ_WRITE |
| limit | integer | 20 | 1 through 100 |
| offset | integer | 0 | 0 through 2147483647 |

### 3.1 Scope

- all: All accessible owned and shared diaries.
- owned: Diaries owned by the authenticated user.
- shared: Diaries owned by other users for which the
  authenticated user has an active access grant.

### 3.2 Permission

- OWNER: Diaries owned by the authenticated user.
- READ: Diaries with an effective read-only grant.
- READ_WRITE: Diaries with an effective read-write grant.

Permission filtering uses exact permission matching.

For example, permission=READ does not include diaries
with READ_WRITE or OWNER permissions.

Omitting permission disables permission filtering.

### 3.3 Validation

Scope values are lowercase and case-sensitive.

Permission values are uppercase and case-sensitive.

Explicit empty values for supported parameters are invalid.

Duplicate supported parameters are invalid.

Malformed query strings are rejected.

Unknown query parameters are ignored for backward
compatibility.

Valid but incompatible filter combinations return an
empty result with HTTP status 200.

Examples:

- scope=owned&permission=READ
- scope=shared&permission=OWNER

## 4. Example Requests

List all accessible diaries:

    GET /api/v1/diaries

List owned diaries:

    GET /api/v1/diaries?scope=owned

List shared diaries:

    GET /api/v1/diaries?scope=shared

List read-only shared diaries:

    GET /api/v1/diaries?permission=READ

List editable shared diaries:

    GET /api/v1/diaries?scope=shared&permission=READ_WRITE

List the second page of shared diaries:

    GET /api/v1/diaries?scope=shared&limit=20&offset=20

## 5. Successful Response

HTTP 200 OK

```json
{
  "data": {
    "items": [
      {
        "id": 15,
        "name": "Family Diary",
        "description": "Family memories",
        "ownerId": 7,
        "isPrivate": false,
        "effectivePermission": "READ_WRITE",
        "createdAt": "2026-12-01T12:00:00Z",
        "updatedAt": "2026-12-01T12:00:00Z"
      }
    ],
    "pagination": {
      "limit": 20,
      "offset": 0,
      "hasMore": false
    }
  }
}
```

## 6. Empty Response

An empty result is not an error.

HTTP 200 OK

```json
{
  "data": {
    "items": [],
    "pagination": {
      "limit": 20,
      "offset": 0,
      "hasMore": false
    }
  }
}
```

The items property is always a JSON array.

## 7. Effective Permission

Every returned diary includes effectivePermission.

Allowed response values:

- OWNER
- READ
- READ_WRITE

NONE is an internal authorization state and is never
returned for an accessible diary.

Effective permission is evaluated relative to the
authenticated user.

The same diary may return different effective permissions
to different users.

Effective permission is also included in successful diary
creation, retrieval and update responses.

## 8. Authorization Rules

A diary is discoverable only when:

1. The diary has not been soft-deleted.
2. The authenticated user owns the diary, or:
   - The diary is not private.
   - The authenticated user has an explicit READ or
     READ_WRITE access grant.

Ownership takes precedence over access grants.

Private diaries are visible only to their owners.

Changing a diary to private suppresses existing access
grants without deleting them.

Changing the diary back to shareable restores access
through existing grants.

Revoked grants no longer provide access.

Soft-deleted diaries are excluded for every user,
including the owner.

Permissions are evaluated against current database state.

Access tokens do not contain authoritative diary
permission information.

## 9. Ordering and Pagination

Results are ordered by:

    created_at DESC, id DESC

Authorization and discovery filters are applied before
pagination.

The service retrieves one additional matching record to
determine whether more results exist.

The additional record is not included in the response.

hasMore indicates whether another matching record existed
when the query executed.

To request the next page:

    nextOffset = offset + limit

The API does not return a total record count.

Offset-based pagination does not guarantee a stable
snapshot across multiple requests when diaries or
permissions change concurrently.

## 10. Error Responses

| HTTP status | Error code | Description |
|---|---|---|
| 400 | INVALID_DIARY_SCOPE | Invalid scope parameter |
| 400 | INVALID_DIARY_PERMISSION | Invalid permission parameter |
| 400 | INVALID_PAGINATION | Invalid limit or offset |
| 400 | INVALID_QUERY | Malformed query string |
| 401 | UNAUTHORIZED | Missing or invalid authentication |
| 500 | INTERNAL_ERROR | Unexpected server failure |

Example:

```json
{
  "error": {
    "code": "INVALID_DIARY_SCOPE",
    "message": "Scope must be all, owned, or shared."
  }
}
```

Internal database errors are logged on the server and
are not exposed to clients.

## 11. Client Integration

Clients should use effectivePermission to determine
which user interface actions to display.

Client-side permission checks are for usability only.

The server remains the authoritative authorization
boundary for every operation.

Clients should reload discovery results after:

- Creating or deleting a diary
- Changing diary privacy
- Granting or revoking access
- Changing collaborator permissions
- Receiving an authorization failure

Clients must not assume that previously returned
permissions remain valid indefinitely.

## 12. Implementation

The discovery request follows this execution path:

    Authentication middleware
        -> DiaryDiscoveryHandler
        -> DiaryDiscoveryService
        -> DiaryRepository
        -> sqlc generated query
        -> MySQL

Relevant source files:

- internal/modules/diary/domain/discovery.go
- internal/modules/diary/handler/diary_discovery.go
- internal/modules/diary/service/diary_discovery.go
- internal/modules/diary/repository/diary_discovery.go
- internal/modules/diary/sql/discovery.sql

## 13. Testing

Discovery is covered by:

- Domain validation tests
- Service unit tests
- Query parser tests
- HTTP handler unit tests
- MySQL integration tests
- Authorization consistency tests
- Regression tests
- Go race detector tests

Dedicated integration coverage includes:

- All 12 scope and permission combinations
- Default discovery behavior
- Pagination after authorization and filtering
- Deterministic ordering
- Actor isolation
- Permission upgrades and downgrades
- Access revocation
- Privacy transitions
- Soft deletion

Run the dedicated integration suite:

    go test -tags=integration -count=1 -v \
      -timeout=10m ./tests/integration/... \
      -run '^TestDiaryDiscoveryIntegration$'

## 14. Known Limitations

- Offset pagination may shift as records change.
- Discovery does not support diary name searching.
- Discovery does not return a total count.
- Discovery does not support custom sorting.
- Discovery does not return collaborator details.
- Discovery does not guarantee a multi-request snapshot.

These limitations are intentional for the current
API version.
