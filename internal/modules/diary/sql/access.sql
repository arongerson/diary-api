-- name: LockAccessTargetUser :one
SELECT id
FROM users
WHERE id = ?
  AND deleted_at IS NULL
FOR UPDATE;

-- name: CreateDiaryAccess :exec
INSERT INTO diary_access (
    diary_id,
    user_id,
    permission,
    granted_by
) VALUES (
    ?,
    ?,
    ?,
    ?
);

-- name: GetDiaryAccess :one
SELECT *
FROM diary_access
WHERE diary_id = ?
  AND user_id = ?
LIMIT 1;