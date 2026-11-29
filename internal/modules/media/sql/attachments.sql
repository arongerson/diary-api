
-- name: CreateAttachment :execlastid
INSERT INTO entry_attachments (
    entry_id,
    media_type,
    storage_key,
    original_filename,
    content_type,
    size_bytes,
    sort_order,
    uploaded_by
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?
);


-- name: ListAttachmentsByEntryID :many
SELECT *
FROM entry_attachments
WHERE entry_id = ?
  AND deleted_at IS NULL
ORDER BY sort_order, id;
