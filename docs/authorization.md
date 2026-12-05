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

## Attachment Authorization

Attachments inherit parent diary and entry visibility.

Listing and retrieving attachments require ViewEntry
authorization.

Uploading attachments requires UpdateEntry authorization.

Deleting attachments requires UpdateEntry authorization
and one of the following:

- The actor owns the parent diary.
- The actor uploaded the attachment.

READ-only collaborators cannot upload or delete
attachments.

Private entry restrictions apply to every attachment
operation, including operations performed by diary owners.

Attachment IDs must belong to the specified parent entry.

Permission changes and parent soft deletion are enforced
on subsequent attachment requests.