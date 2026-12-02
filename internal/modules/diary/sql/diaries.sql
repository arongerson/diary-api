-- name: CreateDiary :execlastid
INSERT INTO diaries (
    name,
    description,
    owner_id,
    is_private
)
VALUES (?, ?, ?, ?);


-- name: GetOwnedDiaryByID :one
SELECT *
FROM diaries
WHERE id = ?
  AND owner_id = ?
  AND deleted_at IS NULL
LIMIT 1;

-- name: GetAccessibleDiaryByID :one
SELECT
    d.*,
    CAST(
        CASE
            WHEN d.owner_id = sqlc.arg(user_id)
                THEN 'OWNER'
            ELSE da.permission
        END AS CHAR(10)
    ) AS effective_permission
FROM diaries d
LEFT JOIN diary_access da
    ON da.diary_id = d.id
    AND da.user_id = sqlc.arg(user_id)
WHERE d.id = sqlc.arg(diary_id)
  AND d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND da.permission IN (
              'READ',
              'READ_WRITE'
          )
      )
  )
LIMIT 1;


-- name: ListAccessibleDiaries :many
SELECT
    d.*,
    CAST(
        CASE
            WHEN d.owner_id = sqlc.arg(user_id)
                THEN 'OWNER'
            ELSE da.permission
        END AS CHAR(10)
    ) AS effective_permission
FROM diaries d
LEFT JOIN diary_access da
    ON da.diary_id = d.id
    AND da.user_id = sqlc.arg(user_id)
WHERE d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND da.permission IN (
              'READ',
              'READ_WRITE'
          )
      )
  )
ORDER BY d.created_at DESC, d.id DESC
LIMIT ? OFFSET ?;

-- name: GetOwnedDiaryForUpdate :one
SELECT *
FROM diaries
WHERE id = ?
  AND owner_id = ?
  AND deleted_at IS NULL
FOR UPDATE;


-- name: UpdateOwnedDiary :exec
UPDATE diaries
SET name = ?,
    description = ?,
    is_private = ?
WHERE id = ?
  AND owner_id = ?
  AND deleted_at IS NULL;


-- name: SoftDeleteOwnedDiary :execrows
UPDATE diaries
SET deleted_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
  AND owner_id = ?
  AND deleted_at IS NULL;