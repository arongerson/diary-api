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

-- name: GetAccessibleDiaryForEntries :one
SELECT d.*
FROM diaries d
WHERE d.id = sqlc.arg(diary_id)
  AND d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND EXISTS (
              SELECT 1
              FROM diary_access da
              WHERE da.diary_id = d.id
                AND da.user_id = sqlc.arg(user_id)
                AND da.permission IN (
                    'READ',
                    'READ_WRITE'
                )
          )
      )
  )
LIMIT 1;

-- name: GetAccessibleDiaryEntry :one
SELECT e.*
FROM diary_entries e
JOIN diaries d ON d.id = e.diary_id
WHERE e.id = sqlc.arg(entry_id)
  AND e.diary_id = sqlc.arg(diary_id)
  AND e.deleted_at IS NULL
  AND d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND EXISTS (
              SELECT 1
              FROM diary_access da
              WHERE da.diary_id = d.id
                AND da.user_id = sqlc.arg(user_id)
                AND da.permission IN (
                    'READ',
                    'READ_WRITE'
                )
          )
      )
  )
  AND (
      e.is_private = FALSE
      OR e.owner_id = sqlc.arg(user_id)
  )
LIMIT 1;

-- name: ListAccessibleDiaryEntries :many
SELECT e.*
FROM diary_entries e
JOIN diaries d ON d.id = e.diary_id
WHERE e.diary_id = sqlc.arg(diary_id)
  AND e.deleted_at IS NULL
  AND d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND EXISTS (
              SELECT 1
              FROM diary_access da
              WHERE da.diary_id = d.id
                AND da.user_id = sqlc.arg(user_id)
                AND da.permission IN (
                    'READ',
                    'READ_WRITE'
                )
          )
      )
  )
  AND (
      e.is_private = FALSE
      OR e.owner_id = sqlc.arg(user_id)
  )
  AND e.occurred_at >= sqlc.arg(from_date)
  AND e.occurred_at <= sqlc.arg(to_date)
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT ?
OFFSET ?;

-- name: CountAccessibleDiaryEntries :one
SELECT COUNT(*)
FROM diary_entries e
JOIN diaries d ON d.id = e.diary_id
WHERE e.diary_id = sqlc.arg(diary_id)
  AND e.deleted_at IS NULL
  AND d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND EXISTS (
              SELECT 1
              FROM diary_access da
              WHERE da.diary_id = d.id
                AND da.user_id = sqlc.arg(user_id)
                AND da.permission IN (
                    'READ',
                    'READ_WRITE'
                )
          )
      )
  )
  AND (
      e.is_private = FALSE
      OR e.owner_id = sqlc.arg(user_id)
  )
  AND e.occurred_at >= sqlc.arg(from_date)
  AND e.occurred_at <= sqlc.arg(to_date);

-- name: LockDiaryForEntryUpdate :one
SELECT *
FROM diaries
WHERE id = ?
  AND deleted_at IS NULL
FOR UPDATE;

-- name: LockDiaryAccessForEntryUpdate :one
SELECT *
FROM diary_access
WHERE diary_id = sqlc.arg(diary_id)
  AND user_id = sqlc.arg(user_id)
FOR UPDATE;

-- name: LockEntryForUpdate :one
SELECT *
FROM diary_entries
WHERE id = sqlc.arg(entry_id)
  AND diary_id = sqlc.arg(diary_id)
  AND deleted_at IS NULL
FOR UPDATE;

-- name: UpdateDiaryEntry :execrows
UPDATE diary_entries
SET
    title = sqlc.arg(title),
    description = sqlc.arg(description),
    occurred_at = sqlc.arg(occurred_at),
    latitude = sqlc.narg(latitude),
    longitude = sqlc.narg(longitude),
    key_values = sqlc.arg(key_values),
    is_private = sqlc.arg(is_private),
    updated_by = sqlc.arg(updated_by),
    version = version + 1,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE id = sqlc.arg(entry_id)
  AND diary_id = sqlc.arg(diary_id)
  AND version = sqlc.arg(expected_version)
  AND deleted_at IS NULL;

-- name: SoftDeleteDiaryEntry :execrows
UPDATE diary_entries
SET
    deleted_at = CURRENT_TIMESTAMP(6),
    updated_at = CURRENT_TIMESTAMP(6),
    updated_by = sqlc.arg(updated_by),
    version = version + 1
WHERE id = sqlc.arg(entry_id)
  AND diary_id = sqlc.arg(diary_id)
  AND version = sqlc.arg(expected_version)
  AND deleted_at IS NULL;