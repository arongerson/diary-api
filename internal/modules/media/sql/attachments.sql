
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

-- name: GetAttachmentByID :one
SELECT *
FROM entry_attachments
WHERE id = ?
  AND deleted_at IS NULL;

-- name: ListEntryAttachments :many
SELECT *
FROM entry_attachments
WHERE entry_id = ?
  AND deleted_at IS NULL
ORDER BY sort_order ASC, id ASC;

-- name: GetEntryAttachmentByID :one
SELECT *
FROM entry_attachments
WHERE entry_id = ?
  AND id = ?
  AND deleted_at IS NULL;

-- name: GetEntryAttachmentForUpdate :one
SELECT *
FROM entry_attachments
WHERE entry_id = ?
  AND id = ?
  AND deleted_at IS NULL
FOR UPDATE;

-- name: SoftDeleteAttachment :execrows
UPDATE entry_attachments
SET deleted_at = CURRENT_TIMESTAMP(6)
WHERE entry_id = ?
  AND id = ?
  AND deleted_at IS NULL;
