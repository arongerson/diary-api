## Search Authorization

The entry search API applies the same visibility rules
as direct diary entry reads.

Authorization is enforced within the search SQL before
sorting and pagination.

Search results must not expose:

- Entries belonging to inaccessible diaries.
- Private entries belonging to other users.
- Deleted entries or deleted diaries.
- Entries whose diary access has been revoked.

Search authorization uses the current database state
rather than relying solely on access token claims.

A collaborator with a valid access token loses search
access immediately after their diary grant is revoked.

Inaccessible diary filters return empty results.