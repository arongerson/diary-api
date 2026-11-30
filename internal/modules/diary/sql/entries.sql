-- name: GetDiaryForEntryCreation :one
SELECT *
FROM diaries
WHERE id = ?
  AND deleted_at IS NULL
FOR UPDATE;


-- name: GetDiaryAccessForEntryCreation :one
SELECT *
FROM diary_access
WHERE diary_id = ?
  AND user_id = ?
FOR UPDATE;


-- name: CreateDiaryEntry :execlastid
INSERT INTO diary_entries (
    diary_id,
    owner_id,
    title,
    description,
    occurred_at,
    latitude,
    longitude,
    key_values,
    is_private,
    updated_by
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);


-- name: GetCreatedDiaryEntry :one
SELECT *
FROM diary_entries
WHERE id = ?
  AND deleted_at IS NULL
LIMIT 1;