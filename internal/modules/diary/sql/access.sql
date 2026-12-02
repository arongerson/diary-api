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

-- name: ListDiaryCollaborators :many
SELECT
    da.diary_id,
    da.user_id,
    da.permission,
    da.granted_by,
    da.created_at,
    da.updated_at,
    u.username
FROM diary_access da
INNER JOIN users u
    ON u.id = da.user_id
WHERE da.diary_id = ?
  AND u.deleted_at IS NULL
ORDER BY
    da.created_at DESC,
    da.user_id DESC
LIMIT ? OFFSET ?;

-- name: GetAccessGrantForPermissionUpdate :one
SELECT *
FROM diary_access
WHERE diary_id = ?
  AND user_id = ?
FOR UPDATE;


-- name: GetActiveAccessTargetForUpdate :one
SELECT id
FROM users
WHERE id = ?
  AND deleted_at IS NULL
FOR UPDATE;


-- name: UpdateDiaryAccessPermission :exec
UPDATE diary_access
SET
    permission = ?,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE diary_id = ?
  AND user_id = ?;

-- name: DeleteDiaryAccess :execrows
DELETE FROM diary_access
WHERE diary_id = ?
  AND user_id = ?;