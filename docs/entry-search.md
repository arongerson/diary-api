# Diary Entry Search

## Overview

The entry search API allows authenticated users to search
entries across all diaries they are authorized to access.

Search supports:

- Full-text and partial-word matching.
- Diary-specific filtering.
- Date range filtering.
- JSON metadata filtering.
- Combined search criteria.
- Relevance and chronological sorting.
- Offset-based pagination.

## Endpoint

GET /api/v1/entries/search

Authentication is required using a Bearer access token.

## Query Parameters

| Parameter | Required | Description |
|---|---|---|
| q | No | Search text, 3-200 characters, maximum 10 terms |
| diaryId | No | Positive diary ID |
| fromDate | No | Inclusive RFC3339 start date |
| toDate | No | Exclusive RFC3339 end date |
| metadataKey | No | Exact metadata key, 1-100 characters |
| metadataValue | No | Exact metadata value, 0-1000 characters |
| sort | No | relevance, newest, oldest |
| limit | No | Page size, 1-100, default 20 |
| offset | No | Non-negative offset, default 0 |

At least one of the following is required:

- q
- diaryId
- fromDate
- toDate
- metadataKey

All supplied search criteria are combined using AND.

Duplicate recognized parameters are rejected.

Unknown parameters are ignored.

Empty recognized parameters are rejected, except
metadataValue, which may contain an empty string.

## Text Search

Search text is trimmed and split into whitespace-separated
terms.

Every term must occur in the title or description.

Terms may occur in different fields of the same entry.

Partial-word matching is supported.

For example, searching for "Florid" matches "Florida".

Text matching is case-insensitive and accent-insensitive.

SQL wildcard characters are treated as literal characters.

MySQL FULLTEXT natural-language and Boolean prefix matching
contribute to relevance ranking.

Substring matching determines text-search eligibility.

Typo tolerance and fuzzy matching are not supported.

## Date Filtering

Date filters apply to occurredAt, not createdAt.

Dates must use RFC3339 format.

Dates are normalized to UTC.

The lower boundary is inclusive.

The upper boundary is exclusive.

When both boundaries are supplied, fromDate must be
earlier than toDate.

For calendar-day searches, clients should convert local
day boundaries into RFC3339 timestamps.

Fractional seconds are accepted subject to database
storage precision.

## Metadata Filtering

Metadata is stored as a JSON object containing string
keys and string values.

Providing metadataKey alone searches for entries containing
that key.

Providing metadataKey and metadataValue searches for an
exact key-value match.

Metadata keys and values are case-sensitive.

An empty metadata value is valid.

metadataValue cannot be supplied without metadataKey.

Metadata keys containing dots are treated as literal keys,
not nested JSON paths.

## Sorting

Supported sorting modes:

- relevance: highest relevance first.
- newest: most recent occurredAt first.
- oldest: earliest occurredAt first.

When q is supplied, the default is relevance.

Otherwise, the default is newest.

Relevance sorting requires search text.

Relevance ties are resolved using occurredAt descending
and entry ID descending.

Chronological sorting uses entry ID as a deterministic
tie-breaker.

## Pagination

The default page size is 20.

The maximum page size is 100.

The default offset is 0.

The service requests limit + 1 results from the repository
to determine whether another page exists.

The additional result is not returned to the client.

The response includes:

- limit
- offset
- hasMore

The API does not calculate a total result count.

## Authorization

Search uses the same visibility rules as direct entry reads.

- Diary owners can access their own diaries.
- Collaborators require an active diary access grant.
- Private diaries are accessible only to their owners.
- Private entries are accessible only to their creators,
  provided they still have access to the parent diary.
- Diary owners cannot read another user's private entry.
- Deleted diaries and deleted entries are excluded.
- Revoked access is enforced on subsequent requests.

Authorization is applied in SQL before sorting and pagination.

An inaccessible or nonexistent diary filter returns an
empty successful result rather than revealing its existence.

## Example Requests

Search by text:

GET /api/v1/entries/search?q=Florida

Search by partial word:

GET /api/v1/entries/search?q=Florid

Search within a diary:

GET /api/v1/entries/search?diaryId=3

Search by date range:

GET /api/v1/entries/search?fromDate=2026-07-01T00:00:00Z&toDate=2026-08-01T00:00:00Z

Search by metadata key:

GET /api/v1/entries/search?metadataKey=country

Search by exact metadata value:

GET /api/v1/entries/search?metadataKey=country&metadataValue=USA

Combined search:

GET /api/v1/entries/search?q=Florida&metadataKey=weather&metadataValue=Sunny

Paginated search:

GET /api/v1/entries/search?q=Florida&limit=10&offset=20

## Successful Response

HTTP 200 OK

```json
{
  "data": {
    "items": [
      {
        "id": 15,
        "diaryId": 3,
        "diaryName": "Travel Journal",
        "ownerId": 1,
        "title": "Florida vacation",
        "description": "We visited Miami.",
        "occurredAt": "2026-07-01T12:00:00Z",
        "isPrivate": false,
        "version": 1,
        "keyValues": {
          "country": "USA",
          "weather": "Sunny"
        },
        "effectivePermission": "OWNER"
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

Effective permissions:

- OWNER
- READ_WRITE
- READ

## Empty Results

An empty search result is not an error.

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

## Error Responses

| HTTP Status | Error Code |
|---|---|
| 400 | INVALID_SEARCH_CRITERIA |
| 400 | INVALID_SEARCH_QUERY |
| 400 | INVALID_DIARY_ID |
| 400 | INVALID_DATE_RANGE |
| 400 | INVALID_METADATA_FILTER |
| 400 | INVALID_SEARCH_SORT |
| 400 | INVALID_PAGINATION |
| 400 | INVALID_QUERY |
| 401 | UNAUTHORIZED |
| 500 | INTERNAL_ERROR |

## Implementation

The search request flows through:

1. Authentication middleware.
2. EntrySearchHandler.
3. EntrySearchService.
4. EntrySearchRepository.
5. MySQL.

Search SQL is embedded using Go's embed package.

The search repository uses database/sql because the
required MySQL search expressions are not fully supported
by the current sqlc parser.

All user-supplied query values are parameterized.

The search response uses Cache-Control: no-store.

Search terms and metadata values are not logged.

## Testing

Search is covered by:

- Domain validation tests.
- Search pattern and query preparation tests.
- Repository parameter and mapping tests.
- MySQL integration tests.
- Authorization and privacy tests.
- Service unit tests.
- HTTP API integration tests.
- Pagination tests.
- Immediate access revocation tests.

## Known Limitations

- No fuzzy matching or typo correction.
- No advanced search expression language.
- No total result count.
- Offset-based pagination.
- No dedicated indexes for arbitrary JSON metadata keys.
- Substring searches may become expensive at large scale.

These limitations are acceptable for the current application.

Performance improvements should be driven by measured
application requirements.